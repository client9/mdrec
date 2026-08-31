package mdrec

import (
	"errors"
	"fmt"
	"strings"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/extension"
	extast "github.com/yuin/goldmark/v2/extension/ast"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/text"
)

// mdParser is the shared goldmark parser used by Parse and GetSubSection.
// goldmark v2 parsers are stateless and safe for concurrent use, so it is
// built once rather than per call.
var mdParser = parser.New(parser.WithExtensions(extension.FootnoteParser))

// Pair holds one list entry.
//
// Name is the entry's key as plain text: markdown escapes and character
// references are resolved when parsing, and re-escaped when serializing. An
// empty Name means the entry has no key -- a plain bullet, a numbered step, or
// a tag -- and all of its content is in Value.
//
// Value is raw markdown, kept verbatim from the source. It is never escaped on
// output, so inline markup, links and code spans survive a round trip. It may
// span multiple lines.
type Pair struct {
	Name  string
	Value string
}

// ListType identifies the kind of list that begins a section or document preamble.
type ListType int

const (
	ListTypeKeyValue   ListType = 0 // unordered list with **bold** keys (default)
	ListTypeUnordered  ListType = 1 // plain unordered list
	ListTypeOrdered    ListType = 2 // plain ordered list
	ListTypeSubsection ListType = 3 // H3 headings as keys (GetSubSection)
)

// Section represents a parsed H2 section from a structured markdown document.
type Section struct {
	Name     string   // plain text of the H2 heading
	ListType ListType // how List was encoded in the source
	List     []Pair   // entries; only set when a list is the first element
	Body     string   // raw markdown: after the list (structured), or full content (free-form)
}

// Doc represents a parsed markdown document.
type Doc struct {
	Name      string    // plain text of the H1 heading, empty if none
	ListType  ListType  // how the preamble List was encoded in the source
	List      []Pair    // entries from the preamble (H1 section, structured mode)
	Body      string    // raw markdown: free-form content from the preamble (H1 section)
	Sections  []Section // H2 sections in document order
	Footnotes []Pair    // footnote definitions: Name=label, Value=raw markdown content
}

// Parse parses an entire markdown document into a Doc. If the first non-empty
// block is an H1, its text becomes Doc.Name and its content is parsed into
// Doc.List and Doc.Body using the same rule as H2 sections. Each H2 becomes a
// Section in Doc.Sections.
func Parse(src []byte) Doc {
	astDoc := mdParser.Parse(src)

	var result Doc
	n := astDoc.FirstChild()

	// Optional H1 at the document start becomes the document name.
	if n != nil {
		if h, ok := n.(*ast.Heading); ok && h.Level == 1 {
			result.Name = strings.TrimSpace(nodeInlineText(h, src))
			n = h.NextSibling()
		}
	}

	// Collect preamble nodes (between H1 and first H2).
	var preamble []ast.Node
	for ; n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && h.Level <= 2 {
			break
		}
		if fn, ok := n.(*extast.FootnoteDefinition); ok {
			result.Footnotes = append(result.Footnotes, footnotePair(fn, src))
			continue
		}
		preamble = append(preamble, n)
	}
	result.ListType, result.List, result.Body = parseNodes(preamble, src)

	// Parse each H2 section. In goldmark v2 footnote definitions are left in
	// place rather than hoisted into a trailing list, so they may appear
	// anywhere and are collected and skipped wherever they occur.
	for n != nil {
		if fn, ok := n.(*extast.FootnoteDefinition); ok {
			result.Footnotes = append(result.Footnotes, footnotePair(fn, src))
			n = n.NextSibling()
			continue
		}
		h, ok := n.(*ast.Heading)
		if !ok || h.Level != 2 {
			n = n.NextSibling()
			continue
		}
		s := Section{
			Name: strings.TrimSpace(nodeInlineText(h, src)),
		}
		var content []ast.Node
		for n = h.NextSibling(); n != nil; n = n.NextSibling() {
			if hh, ok := n.(*ast.Heading); ok && hh.Level <= 2 {
				break
			}
			if fn, ok := n.(*extast.FootnoteDefinition); ok {
				result.Footnotes = append(result.Footnotes, footnotePair(fn, src))
				continue
			}
			content = append(content, n)
		}
		s.ListType, s.List, s.Body = parseNodes(content, src)
		result.Sections = append(result.Sections, s)
	}

	return result
}

// parseNodes applies the first-element rule to a slice of block nodes:
// if the first node is a list, parse it as pairs and collect the rest as Body;
// otherwise collect everything as Body.
func parseNodes(nodes []ast.Node, src []byte) (listType ListType, list []Pair, body string) {
	if len(nodes) == 0 {
		return
	}
	start := 0
	if l, ok := nodes[0].(*ast.List); ok {
		listType = detectListType(l)
		for item := l.FirstChild(); item != nil; item = item.NextSibling() {
			if li, ok := item.(*ast.ListItem); ok {
				list = append(list, parsePair(li, src))
			}
		}
		start = 1
	}
	body = joinBlocks(nodes[start:], src)
	return
}

// detectListType determines whether a list node is ordered, a plain unordered
// list, or a key-value unordered list (first item has a leading **bold** key).
func detectListType(l *ast.List) ListType {
	if l.Marker == '.' || l.Marker == ')' {
		return ListTypeOrdered
	}
	if li, ok := l.FirstChild().(*ast.ListItem); ok && leadingStrong(li) != nil {
		return ListTypeKeyValue
	}
	return ListTypeUnordered
}

// footnotePair builds a Pair from a single footnote definition node.
func footnotePair(fn *extast.FootnoteDefinition, src []byte) Pair {
	var blocks []ast.Node
	for child := fn.FirstChild(); child != nil; child = child.NextSibling() {
		blocks = append(blocks, child)
	}
	lines := strings.Split(joinBlocks(blocks, src), "\n")
	if strings.HasPrefix(lines[0], " ") {
		// Content begins on the line after the label, so every line carries
		// the definition's indent.
		dedent(lines)
	} else {
		// Content begins on the label line, which the indent does not cover.
		dedent(lines[1:])
	}
	return Pair{
		Name:  fn.Label.Value(src),
		Value: strings.TrimSpace(strings.Join(lines, "\n")),
	}
}

// formatList renders a list of pairs as markdown lines according to the ListType.
func formatList(lt ListType, list []Pair) string {
	lines := make([]string, 0, len(list))
	switch lt {
	case ListTypeOrdered:
		for i, p := range list {
			marker := fmt.Sprintf("%d. ", i+1)
			lines = append(lines, marker+indentLines(formatItem(p), len(marker)))
		}
	case ListTypeSubsection:
		for _, p := range list {
			lines = append(lines, "### "+escapeHeading(p.Name))
			if v := strings.TrimSpace(p.Value); v != "" {
				lines = append(lines, v)
			}
		}
		return strings.Join(lines, "\n\n")
	default: // ListTypeKeyValue, ListTypeUnordered
		for _, p := range list {
			lines = append(lines, "- "+indentLines(formatItem(p), 2))
		}
	}
	return strings.Join(lines, "\n")
}

// formatItem renders the content of one list item: an escaped bold key when
// the pair has a name, followed by the pair's value as raw markdown. A pair
// with no name is written as its value alone.
func formatItem(p Pair) string {
	name, value := strings.TrimSpace(p.Name), strings.TrimSpace(p.Value)
	switch {
	case name == "":
		return value
	case value == "":
		return "**" + escapeText(name) + "**"
	default:
		return "**" + escapeText(name) + "** " + value
	}
}

// indentLines indents every line after the first by n spaces, so that a
// multi-line value stays inside its list item when reparsed.
func indentLines(s string, n int) string {
	if !strings.Contains(s, "\n") {
		return s
	}
	pad := strings.Repeat(" ", n)
	lines := strings.Split(s, "\n")
	for i := 1; i < len(lines); i++ {
		if lines[i] != "" {
			lines[i] = pad + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

// escapeText escapes the characters that would otherwise be read as markdown
// when a plain-text name is written back out, so that parsing the result
// yields the same string. Newlines become spaces: a name cannot span lines in
// a heading or a bold key.
func escapeText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\\', '`', '*', '_', '[', ']', '<', '&':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n', '\r':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// escapeHeading escapes a name for use as an ATX heading. A trailing run of
// '#' would be read as a closing sequence, so its first character is escaped.
func escapeHeading(s string) string {
	s = escapeText(strings.TrimSpace(s))
	if i := strings.LastIndexFunc(s, func(r rune) bool { return r != '#' }); i < len(s)-1 {
		s = s[:i+1] + `\` + s[i+1:]
	}
	return s
}

// escapeLabel escapes a footnote label. goldmark reads a label up to the
// closing bracket, honoring backslash escapes; newlines cannot appear at all.
func escapeLabel(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.TrimSpace(s) {
		switch r {
		case '\\', '[', ']':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n', '\r':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// String renders the document as a full markdown document.
func (d Doc) String() string {
	var parts []string
	if d.Name != "" {
		parts = append(parts, "# "+escapeHeading(d.Name))
	}
	if len(d.List) > 0 {
		parts = append(parts, formatList(d.ListType, d.List))
	}
	if d.Body != "" {
		parts = append(parts, d.Body)
	}
	for _, s := range d.Sections {
		parts = append(parts, s.String())
	}
	for _, p := range d.Footnotes {
		lines := strings.Split(strings.TrimSpace(p.Value), "\n")
		for i, line := range lines {
			if line != "" {
				lines[i] = "    " + line
			}
		}
		parts = append(parts, "[^"+escapeLabel(p.Name)+"]:\n"+strings.Join(lines, "\n"))
	}
	return strings.Join(parts, "\n\n")
}

// MustString is String, but panics when Validate finds content the output
// would not represent faithfully. The panic value is the error Validate
// returned, wrapped, so a recovering caller can still match it with errors.Is.
// Use it where invalid content is a programming error rather than input to
// handle; use Validate plus String where it is not.
func (d Doc) MustString() string {
	if err := d.Validate(); err != nil {
		panic(fmt.Errorf("mdrec: invalid Doc: %w", err))
	}
	return d.String()
}

// String renders the section back to markdown including the H2 heading.
func (s Section) String() string {
	var parts []string
	if s.Name != "" {
		parts = append(parts, "## "+escapeHeading(s.Name))
	}
	if len(s.List) > 0 {
		parts = append(parts, formatList(s.ListType, s.List))
	}
	if s.Body != "" {
		parts = append(parts, s.Body)
	}
	return strings.Join(parts, "\n\n")
}

// MustString is String, but panics when Validate finds content the output
// would not represent faithfully. The panic value is the error Validate
// returned, wrapped, so a recovering caller can still match it with errors.Is.
func (s Section) MustString() string {
	if err := s.Validate(); err != nil {
		panic(fmt.Errorf("mdrec: invalid Section: %w", err))
	}
	return s.String()
}

// GetSubSection finds the H2 section with the given name (case-insensitive) and
// parses it using H3 headings as keys. Each H3 becomes a Pair whose Value is
// the raw markdown source between that H3 and the next heading.
func GetSubSection(src []byte, name string) Section {
	doc := mdParser.Parse(src)

	h2 := findH2(doc, src, name)
	if h2 == nil {
		return Section{}
	}

	result := Section{
		Name:     strings.TrimSpace(nodeInlineText(h2, src)),
		ListType: ListTypeSubsection,
	}

	var h3 *ast.Heading
	for n := h2.NextSibling(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok {
			continue
		}
		if h.Level <= 2 {
			break
		}
		if h.Level == 3 {
			if h3 != nil {
				result.List = append(result.List, collectSubPair(h3, n, src))
			}
			h3 = h
		}
	}
	if h3 != nil {
		result.List = append(result.List, collectSubPair(h3, nil, src))
	}

	return result
}

// collectSubPair builds a Pair from an H3 node; end is the next heading (or nil for EOF).
func collectSubPair(h3 *ast.Heading, end ast.Node, src []byte) Pair {
	name := strings.TrimSpace(nodeInlineText(h3, src))
	var blocks []ast.Node
	for n := h3.NextSibling(); n != end && n != nil; n = n.NextSibling() {
		// H1/H2 end the enclosing section and H3 starts the next subsection;
		// deeper headings are part of this subsection's value.
		if h, ok := n.(*ast.Heading); ok && h.Level <= 3 {
			break
		}
		if _, ok := n.(*extast.FootnoteDefinition); ok {
			continue
		}
		blocks = append(blocks, n)
	}
	return Pair{Name: name, Value: joinBlocks(blocks, src)}
}

// findH2 returns the first H2 node whose text matches name (case-insensitive).
func findH2(doc ast.Node, src []byte, name string) *ast.Heading {
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok || h.Level != 2 {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(nodeInlineText(h, src)), name) {
			return h
		}
	}
	return nil
}

func parsePair(li *ast.ListItem, src []byte) Pair {
	raw := itemSource(li, src)
	strong := leadingStrong(li)
	if strong == nil {
		return Pair{Value: strings.TrimSpace(raw)}
	}
	return Pair{
		Name:  strings.TrimSpace(nodeInlineText(strong, src)),
		Value: strings.TrimSpace(stripKey(raw)),
	}
}

// leadingStrong returns the **bold** node a list item opens with, or nil when
// the item has no key.
func leadingStrong(li *ast.ListItem) *ast.Strong {
	first := li.FirstChild()
	if first == nil {
		return nil
	}
	strong, _ := first.FirstChild().(*ast.Strong)
	return strong
}

// itemSource returns the raw markdown of a list item: its own list marker
// removed, and continuation lines dedented to the item's content column so the
// value stands on its own.
func itemSource(li *ast.ListItem, src []byte) string {
	start, stop := nodeSpan(li, src)
	if start < 0 {
		return ""
	}
	if cb, ok := lastNode(li).(*ast.CodeBlock); ok && cb.CodeBlockKind == ast.CodeBlockKindFenced {
		stop = closingFence(src, stop) // the item ends inside a fenced block
	}
	lines := strings.Split(string(src[contentStart(src, start):stop]), "\n")
	lines[0] = stripMarker(lines[0])
	dedent(lines[1:])
	return strings.Join(lines, "\n")
}

// lastNode returns the deepest last descendant of n, or n itself when it has
// no children.
func lastNode(n ast.Node) ast.Node {
	for n.LastChild() != nil {
		n = n.LastChild()
	}
	return n
}

// stripMarker removes a leading list marker ("- ", "1. ", ...) from a line.
func stripMarker(line string) string {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i < len(line) && (line[i] == '-' || line[i] == '*' || line[i] == '+') {
		i++
	} else {
		j := i
		for j < len(line) && line[j] >= '0' && line[j] <= '9' {
			j++
		}
		if j == i || j >= len(line) || (line[j] != '.' && line[j] != ')') {
			return line
		}
		i = j + 1
	}
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return line[i:]
}

// stripKey removes a leading **key** (or __key__) from raw item source,
// leaving the value.
func stripKey(raw string) string {
	if len(raw) < 4 {
		return raw
	}
	delim := raw[:2]
	if delim != "**" && delim != "__" {
		return raw
	}
	i := strings.Index(raw[2:], delim)
	if i < 0 {
		return raw
	}
	return raw[i+4:]
}

// dedent removes the longest common run of leading spaces from lines, in
// place, preserving relative indentation.
func dedent(lines []string) {
	indent := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, " "))
		if indent < 0 || n < indent {
			indent = n
		}
	}
	if indent <= 0 {
		return
	}
	for i, l := range lines {
		if len(l) >= indent {
			lines[i] = l[indent:]
		} else {
			lines[i] = strings.TrimLeft(l, " ")
		}
	}
}

// nodeInlineText extracts plain text from a node by collecting all Text leaf nodes.
func nodeInlineText(n ast.Node, src []byte) string {
	var buf strings.Builder
	_ = ast.Walk(n, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if t, ok := node.(*ast.Text); ok {
				buf.WriteString(t.Value.Value(src))
			}
		}
		return ast.WalkContinue, nil
	})
	return buf.String()
}

// blockSource returns the raw markdown source of a block node.
//
// The span covered by the node's own segments is extended to the start of its
// first line, so line prefixes the segments exclude -- list markers,
// blockquote markers, indentation -- are kept, and for fenced code blocks to
// the fence lines on either side, which are not segments at all.
//
// Note that ast.BlockNode.Source() holds only the segments destined for the
// inline parser: *ast.CodeBlock (fenced and indented -- v2 merged
// FencedCodeBlock into it) and *ast.HTMLBlock keep their content in a
// text.Lines Value instead and must be read from there, or their content is
// silently dropped.
func blockSource(n ast.Node, src []byte) string {
	start, stop := nodeSpan(n, src)
	if start < 0 {
		return ""
	}
	start = contentStart(src, start)
	if cb, ok := n.(*ast.CodeBlock); ok && cb.CodeBlockKind == ast.CodeBlockKindFenced {
		if start > 0 {
			start = lineStart(src, start-1) // opening fence and info string
		}
		stop = closingFence(src, stop)
	}
	return string(src[start:stop])
}

// joinBlocks renders a run of block nodes as raw markdown, one blank line
// apart.
func joinBlocks(nodes []ast.Node, src []byte) string {
	parts := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if raw := strings.TrimRight(blockSource(n, src), " \t\n"); raw != "" {
			parts = append(parts, raw)
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n\n"))
}

// nodeSpan returns the source offsets [start, stop) covered by n and its
// descendants, or (-1, -1) when nothing in the subtree is backed by the
// source.
func nodeSpan(n ast.Node, src []byte) (int, int) {
	start, stop := -1, -1
	mark := func(s, e int) {
		if s < 0 {
			return
		}
		if start < 0 || s < start {
			start = s
		}
		if e > stop {
			stop = e
		}
	}
	markSegments := func(segs []text.Segment) {
		for _, seg := range segs {
			mark(seg.Start, seg.Stop)
		}
	}
	_ = ast.Walk(n, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch b := node.(type) {
		case *ast.CodeBlock:
			markSegments(b.Value.Segments())
		case *ast.HTMLBlock:
			markSegments(b.Value.Segments())
		case *ast.Text:
			if !b.Value.IsOwned() {
				for _, i := range b.Value.Indices() {
					mark(i.Start, i.Stop)
				}
			}
		}
		if b, ok := node.(ast.BlockNode); ok {
			markSegments(b.Source())
		}
		return ast.WalkContinue, nil
	})
	return start, stop
}

// contentStart extends pos back to the start of its line when everything
// before it there is block prefix -- indentation, list markers, blockquote
// markers, ATX heading marks -- and returns pos unchanged otherwise. A
// footnote definition's "[^label]: " is not such a prefix and must not be
// pulled into its value.
func contentStart(src []byte, pos int) int {
	ls := lineStart(src, pos)
	for i := ls; i < pos; i++ {
		switch c := src[i]; {
		case c == ' ', c == '\t', c == '>', c == '-', c == '*', c == '+', c == '.', c == ')', c == '#':
		case c >= '0' && c <= '9':
		default:
			return pos
		}
	}
	return ls
}

// lineStart returns the offset of the first byte of the line containing pos.
func lineStart(src []byte, pos int) int {
	for pos > 0 && src[pos-1] != '\n' {
		pos--
	}
	return pos
}

// closingFence extends stop past the closing fence line of a fenced code
// block, when one is present (an unclosed fence runs to end of input).
func closingFence(src []byte, stop int) int {
	start, end := nextLine(src, stop)
	line := strings.TrimSpace(string(src[start:end]))
	if len(line) >= 3 && (strings.Trim(line, "`") == "" || strings.Trim(line, "~") == "") {
		return end
	}
	return stop
}

// nextLine returns the bounds of the line beginning at or just after stop.
func nextLine(src []byte, stop int) (int, int) {
	start := stop
	if start < len(src) && src[start] == '\n' {
		start++ // a block's last segment may or may not include its newline
	}
	end := start
	for end < len(src) && src[end] != '\n' {
		end++
	}
	return start, end
}

// ── validation ───────────────────────────────────────────────────────────────

// Content that cannot survive a round trip through String and Parse. Each is
// returned wrapped in an error naming the field it was found in, so callers
// can match with errors.Is and decide for themselves which are fatal.
var (
	// ErrNameNewline is reported for a name spanning more than one line. Names
	// are plain text written into a heading or a bold key, neither of which can
	// hold a line break; String folds it to a space. Leading and trailing
	// whitespace is not an error: it is trimmed on the way in and on the way out.
	ErrNameNewline = errors.New("name contains a newline")

	// ErrKeylessBold is reported for a keyless entry whose value begins with
	// bold text, which reparses as that entry's key.
	ErrKeylessBold = errors.New("keyless value starts with bold text and would parse as a key")

	// ErrMissingKey is reported for a ListTypeKeyValue list whose first entry
	// has no key: the list reparses as ListTypeUnordered.
	ErrMissingKey = errors.New("key-value list starts with an entry that has no key")

	// ErrUnexpectedKey is reported for a ListTypeUnordered list whose first
	// entry has a key: the list reparses as ListTypeKeyValue.
	ErrUnexpectedKey = errors.New("unordered list starts with an entry that has a key")

	// ErrBodyList is reported for a body that opens with a list. The first
	// element after a heading decides the section's shape, so the list reparses
	// as the section's entries -- and merges into an existing list above it.
	ErrBodyList = errors.New("body starts with a list and would parse as the entry list")

	// ErrBodyHeading is reported for a body holding an H1 or H2 at its top
	// level: an H2 starts a new section, and an H1 drops the rest of the body.
	ErrBodyHeading = errors.New("body contains a top-level H1 or H2 heading")

	// ErrSubsectionHeading is reported for a subsection value holding an H1, H2
	// or H3 at its top level: an H3 splits off a new subsection, and an H1 or
	// H2 ends the section. Deeper headings are fine.
	ErrSubsectionHeading = errors.New("subsection value contains a top-level H1, H2 or H3 heading")
)

// Validate reports content that String cannot represent faithfully, so that
// Parse(d.String()) would not give back d. It returns nil when the document is
// clean, and otherwise the joined problems, each naming its field. String
// itself stays lenient: it never fails, and folds or trims what it cannot keep.
func (d Doc) Validate() error {
	var errs []error
	if hasNewline(d.Name) {
		errs = append(errs, fmt.Errorf("name: %w", ErrNameNewline))
	}
	errs = append(errs, validateList("", d.ListType, d.List)...)
	errs = append(errs, validateBody("", d.Body)...)
	for i, s := range d.Sections {
		errs = append(errs, s.validate(fmt.Sprintf("Sections[%d] %q: ", i, s.Name))...)
	}
	for i, p := range d.Footnotes {
		if hasNewline(p.Name) {
			errs = append(errs, fmt.Errorf("Footnotes[%d].Name: %w", i, ErrNameNewline))
		}
	}
	return errors.Join(errs...)
}

// Validate reports content that String cannot represent faithfully, so that
// reparsing s.String() would not give back s. It returns nil when the section
// is clean.
func (s Section) Validate() error {
	return errors.Join(s.validate("")...)
}

// validate collects a section's problems, each prefixed with its position in
// the enclosing document.
func (s Section) validate(prefix string) []error {
	var errs []error
	if hasNewline(s.Name) {
		errs = append(errs, fmt.Errorf("%sName: %w", prefix, ErrNameNewline))
	}
	errs = append(errs, validateList(prefix, s.ListType, s.List)...)
	errs = append(errs, validateBody(prefix, s.Body)...)
	return errs
}

// validateList checks the entries of one list, including whether the list
// would still be read back as the same ListType.
func validateList(prefix string, lt ListType, list []Pair) []error {
	var errs []error
	if len(list) > 0 {
		switch first := strings.TrimSpace(list[0].Name); {
		case lt == ListTypeKeyValue && first == "":
			errs = append(errs, fmt.Errorf("%sList[0]: %w", prefix, ErrMissingKey))
		case lt == ListTypeUnordered && first != "":
			errs = append(errs, fmt.Errorf("%sList[0]: %w", prefix, ErrUnexpectedKey))
		}
	}
	for i, p := range list {
		if hasNewline(p.Name) {
			errs = append(errs, fmt.Errorf("%sList[%d].Name: %w", prefix, i, ErrNameNewline))
		}
		switch {
		case lt == ListTypeSubsection:
			if l := topHeadingLevel(p.Value); l > 0 && l <= 3 {
				errs = append(errs, fmt.Errorf("%sList[%d].Value: %w", prefix, i, ErrSubsectionHeading))
			}
		case strings.TrimSpace(p.Name) == "" && startsWithBold(p.Value):
			errs = append(errs, fmt.Errorf("%sList[%d].Value: %w", prefix, i, ErrKeylessBold))
		}
	}
	return errs
}

// validateBody checks free-form content that is written back at the top level
// of the document, where a list or a shallow heading changes its structure.
func validateBody(prefix, body string) []error {
	if strings.TrimSpace(body) == "" {
		return nil
	}
	var errs []error
	if startsWithList(body) {
		errs = append(errs, fmt.Errorf("%sBody: %w", prefix, ErrBodyList))
	}
	if l := topHeadingLevel(body); l > 0 && l <= 2 {
		errs = append(errs, fmt.Errorf("%sBody: %w", prefix, ErrBodyHeading))
	}
	return errs
}

func hasNewline(s string) bool {
	return strings.ContainsAny(s, "\n\r")
}

// startsWithList reports whether md opens with a list.
func startsWithList(md string) bool {
	_, ok := mdParser.Parse([]byte(md)).FirstChild().(*ast.List)
	return ok
}

// startsWithBold reports whether md opens with a bold span, the shape that
// makes a list item a keyed entry.
func startsWithBold(md string) bool {
	first := mdParser.Parse([]byte(md)).FirstChild()
	if first == nil {
		return false
	}
	_, ok := first.FirstChild().(*ast.Strong)
	return ok
}

// topHeadingLevel returns the level of the shallowest heading at the top level
// of md, or 0 when it has none. Headings nested inside a list item or a block
// quote are not returned: they cannot break the document's structure.
func topHeadingLevel(md string) int {
	level := 0
	for n := mdParser.Parse([]byte(md)).FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && (level == 0 || h.Level < level) {
			level = h.Level
		}
	}
	return level
}
