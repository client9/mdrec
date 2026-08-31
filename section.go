package mdrec

import (
	"fmt"
	"strings"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/extension"
	extast "github.com/yuin/goldmark/v2/extension/ast"
	"github.com/yuin/goldmark/v2/parser"
)

// mdParser is the shared goldmark parser used by Parse and GetSubSection.
// goldmark v2 parsers are stateless and safe for concurrent use, so it is
// built once rather than per call.
var mdParser = parser.New(parser.WithExtensions(extension.FootnoteParser))

// Pair holds a key-value entry. Value may be multiline.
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
	Name     string   // text of the H2 heading
	ListType ListType // how List was encoded in the source
	List     []Pair   // entries; only set when a list is the first element
	Body     string   // raw source: after the list (structured), or full content (free-form)
}

// Doc represents a parsed markdown document.
type Doc struct {
	Name      string    // H1 heading text, empty if none
	ListType  ListType  // how the preamble List was encoded in the source
	List      []Pair    // entries from the preamble (H1 section, structured mode)
	Body      string    // free-form content from the preamble (H1 section)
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
	var parts []string
	for _, node := range nodes[start:] {
		parts = append(parts, blockSource(node, src))
	}
	body = strings.TrimSpace(strings.Join(parts, ""))
	return
}

// detectListType determines whether a list node is ordered, a plain unordered
// list, or a key-value unordered list (first item has a leading **bold** key).
func detectListType(l *ast.List) ListType {
	if l.Marker == '.' || l.Marker == ')' {
		return ListTypeOrdered
	}
	if li, ok := l.FirstChild().(*ast.ListItem); ok {
		if firstBlock := li.FirstChild(); firstBlock != nil {
			if _, ok := firstBlock.FirstChild().(*ast.Strong); ok {
				return ListTypeKeyValue
			}
		}
	}
	return ListTypeUnordered
}

// footnotePair builds a Pair from a single footnote definition node.
func footnotePair(fn *extast.FootnoteDefinition, src []byte) Pair {
	var parts []string
	for child := fn.FirstChild(); child != nil; child = child.NextSibling() {
		parts = append(parts, blockSource(child, src))
	}
	return Pair{
		Name:  fn.Label.Value(src),
		Value: strings.TrimSpace(strings.Join(parts, "")),
	}
}

// formatList renders a list of pairs as markdown lines according to the ListType.
func formatList(lt ListType, list []Pair) string {
	lines := make([]string, 0, len(list))
	switch lt {
	case ListTypeOrdered:
		for i, p := range list {
			lines = append(lines, fmt.Sprintf("%d. %s", i+1, p.Name))
		}
	case ListTypeUnordered:
		for _, p := range list {
			lines = append(lines, "- "+p.Name)
		}
	case ListTypeSubsection:
		for _, p := range list {
			lines = append(lines, "### "+p.Name)
			if p.Value != "" {
				lines = append(lines, p.Value)
			}
		}
		return strings.Join(lines, "\n\n")
	default: // ListTypeKeyValue
		for _, p := range list {
			if p.Value != "" {
				lines = append(lines, "- **"+p.Name+"** "+p.Value)
			} else {
				lines = append(lines, "- "+p.Name)
			}
		}
	}
	return strings.Join(lines, "\n")
}

// String renders the document as a full markdown document.
func (d Doc) String() string {
	var parts []string
	if d.Name != "" {
		parts = append(parts, "# "+d.Name)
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
		parts = append(parts, "[^"+p.Name+"]:\n"+strings.Join(lines, "\n"))
	}
	return strings.Join(parts, "\n\n")
}

// String renders the section back to markdown including the H2 heading.
func (s Section) String() string {
	var parts []string
	if s.Name != "" {
		parts = append(parts, "## "+s.Name)
	}
	if len(s.List) > 0 {
		parts = append(parts, formatList(s.ListType, s.List))
	}
	if s.Body != "" {
		parts = append(parts, s.Body)
	}
	return strings.Join(parts, "\n\n")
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
	var parts []string
	for n := h3.NextSibling(); n != end && n != nil; n = n.NextSibling() {
		if _, ok := n.(*ast.Heading); ok {
			break
		}
		if _, ok := n.(*extast.FootnoteDefinition); ok {
			continue
		}
		parts = append(parts, blockSource(n, src))
	}
	return Pair{Name: name, Value: strings.TrimSpace(strings.Join(parts, ""))}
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
	firstBlock := li.FirstChild()
	if firstBlock == nil {
		return Pair{}
	}
	firstInline := firstBlock.FirstChild()
	if firstInline == nil {
		return Pair{Name: strings.TrimSpace(nodeInlineText(firstBlock, src))}
	}
	strong, ok := firstInline.(*ast.Strong)
	if !ok {
		return Pair{Name: strings.TrimSpace(nodeInlineText(li, src))}
	}
	name := strings.TrimSpace(nodeInlineText(strong, src))
	var parts []string
	if rest := strings.TrimSpace(nodeInlineTextFrom(firstInline.NextSibling(), src)); rest != "" {
		parts = append(parts, rest)
	}
	for block := firstBlock.NextSibling(); block != nil; block = block.NextSibling() {
		if t := strings.TrimSpace(nodeInlineText(block, src)); t != "" {
			parts = append(parts, t)
		}
	}
	return Pair{Name: name, Value: strings.Join(parts, "\n")}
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

// nodeInlineTextFrom collects inline text from n and all its right siblings.
func nodeInlineTextFrom(n ast.Node, src []byte) string {
	var buf strings.Builder
	for ; n != nil; n = n.NextSibling() {
		buf.WriteString(nodeInlineText(n, src))
	}
	return buf.String()
}

// blockSource returns the raw source text for a block node.
//
// Most block nodes expose their raw source through BlockNode.Source(), which
// holds the segments that are fed to the inline parser. Nodes whose content is
// never parsed as inline elements -- code blocks and HTML blocks -- leave
// Source() empty and keep their content in a text.Lines Value instead, so they
// must be read explicitly or their content is silently dropped from Body.
func blockSource(n ast.Node, src []byte) string {
	switch b := n.(type) {
	case *ast.CodeBlock:
		return b.Value.Str(src)
	case *ast.HTMLBlock:
		return b.Value.Str(src)
	}
	b, ok := n.(ast.BlockNode)
	if !ok {
		return ""
	}
	var buf strings.Builder
	for _, seg := range b.Source() {
		buf.Write(seg.Bytes(src))
	}
	return buf.String()
}
