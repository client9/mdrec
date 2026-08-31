package mdrec

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// ── GetSubSection ────────────────────────────────────────────────────────────

func TestGetSubSection_basic(t *testing.T) {
	s := GetSubSection([]byte(subsectionTestDoc), "notes")
	if s.Name != "notes" {
		t.Errorf("Name: got %q, want %q", s.Name, "notes")
	}
	if len(s.List) != 2 {
		t.Fatalf("List len: got %d, want 2", len(s.List))
	}
	if s.List[0].Name != "source" || s.List[0].Value != "Parish register of Neville, Ohio." {
		t.Errorf("List[0]: got {%q %q}", s.List[0].Name, s.List[0].Value)
	}
	if s.List[1].Name != "commentary" {
		t.Errorf("List[1].Name: got %q", s.List[1].Name)
	}
	if !strings.Contains(s.List[1].Value, "eldest son") {
		t.Errorf("List[1].Value: got %q", s.List[1].Value)
	}
}

func TestGetSubSection_notFound(t *testing.T) {
	s := GetSubSection([]byte(subsectionTestDoc), "missing")
	if s.Name != "" || s.List != nil {
		t.Errorf("expected zero Section, got %+v", s)
	}
}

func TestGetSubSection_listType(t *testing.T) {
	s := GetSubSection([]byte(subsectionTestDoc), "notes")
	if s.ListType != ListTypeSubsection {
		t.Errorf("ListType: got %d, want ListTypeSubsection (%d)", s.ListType, ListTypeSubsection)
	}
}

func TestSection_String_subsection(t *testing.T) {
	s := Section{
		Name:     "notes",
		ListType: ListTypeSubsection,
		List: []Pair{
			{Name: "source", Value: "Parish register of Neville, Ohio."},
			{Name: "commentary", Value: "He was the eldest son."},
		},
	}
	want := "## notes\n\n### source\n\nParish register of Neville, Ohio.\n\n### commentary\n\nHe was the eldest son."
	if got := s.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSection_String_subsectionEmptyValue(t *testing.T) {
	s := Section{
		Name:     "notes",
		ListType: ListTypeSubsection,
		List:     []Pair{{Name: "empty"}},
	}
	want := "## notes\n\n### empty"
	if got := s.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestGetSubSection_roundtrip(t *testing.T) {
	orig := GetSubSection([]byte(subsectionTestDoc), "notes")
	out := orig.String()
	s := GetSubSection([]byte(out), "notes")
	if s.Name != orig.Name {
		t.Errorf("Name: got %q, want %q", s.Name, orig.Name)
	}
	if s.ListType != orig.ListType {
		t.Errorf("ListType: got %d, want %d", s.ListType, orig.ListType)
	}
	if len(s.List) != len(orig.List) {
		t.Fatalf("List len: got %d, want %d", len(s.List), len(orig.List))
	}
	for i := range orig.List {
		if s.List[i] != orig.List[i] {
			t.Errorf("List[%d]: got %+v, want %+v", i, s.List[i], orig.List[i])
		}
	}
}

// ── Section.String ───────────────────────────────────────────────────────────

func TestSection_String_full(t *testing.T) {
	s := Section{
		Name: "birth",
		List: []Pair{
			{Name: "date", Value: "15-may-1847"},
			{Name: "place", Value: "neville, clermont,ohio,usa"},
		},
		Body: "Free form commentary.",
	}
	want := "## birth\n\n- **date** 15-may-1847\n- **place** neville, clermont,ohio,usa\n\nFree form commentary."
	if got := s.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSection_String_listOnly(t *testing.T) {
	s := Section{
		List: []Pair{
			{Name: "key", Value: "value"},
		},
	}
	want := "- **key** value"
	if got := s.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSection_String_keylessPairs(t *testing.T) {
	s := Section{
		List: []Pair{
			{Value: "alpha"},
			{Value: "beta"},
		},
	}
	want := "- alpha\n- beta"
	if got := s.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSection_String_bodyOnly(t *testing.T) {
	s := Section{Body: "just some text"}
	if got := s.String(); got != "just some text" {
		t.Errorf("got %q", got)
	}
}

func TestSection_String_empty(t *testing.T) {
	if got := (Section{}).String(); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestSection_String_roundtrip(t *testing.T) {
	doc := Parse([]byte(parseTestDoc))
	birth := doc.Sections[0]
	out := birth.String()
	doc2 := Parse([]byte(out + "\n\n## next\n"))
	if len(doc2.Sections) == 0 {
		t.Fatal("roundtrip produced no sections")
	}
	birth2 := doc2.Sections[0]
	if birth2.Body != birth.Body || len(birth2.List) != len(birth.List) {
		t.Errorf("roundtrip mismatch:\norig  %+v\nafter %+v", birth, birth2)
	}
	for i := range birth.List {
		if birth2.List[i] != birth.List[i] {
			t.Errorf("List[%d]: got %+v, want %+v", i, birth2.List[i], birth.List[i])
		}
	}
}

// ── Parse ────────────────────────────────────────────────────────────────────

func TestParse_h1(t *testing.T) {
	doc := Parse([]byte(parseTestDoc))
	if doc.Name != "My Document" {
		t.Errorf("Name: got %q", doc.Name)
	}
	if len(doc.List) != 2 {
		t.Fatalf("List len: got %d, want 2", len(doc.List))
	}
	if doc.List[0].Name != "author" || doc.List[0].Value != "John Smith" {
		t.Errorf("List[0]: got {%q %q}", doc.List[0].Name, doc.List[0].Value)
	}
	if doc.List[1].Name != "date" || doc.List[1].Value != "2024" {
		t.Errorf("List[1]: got {%q %q}", doc.List[1].Name, doc.List[1].Value)
	}
	if doc.Body != "Introductory text." {
		t.Errorf("Body: got %q", doc.Body)
	}
}

func TestParse_sections(t *testing.T) {
	doc := Parse([]byte(parseTestDoc))
	want := []string{"birth", "death", "empty", "listonly", "nolist", "tags", "steps"}
	if len(doc.Sections) != len(want) {
		t.Fatalf("Sections len: got %d, want %d", len(doc.Sections), len(want))
	}
	for i, name := range want {
		if doc.Sections[i].Name != name {
			t.Errorf("Sections[%d].Name: got %q, want %q", i, doc.Sections[i].Name, name)
		}
	}
}

func TestParse_structured(t *testing.T) {
	doc := Parse([]byte(parseTestDoc))
	s := doc.Sections[0] // birth
	if len(s.List) != 2 {
		t.Fatalf("List len: got %d, want 2", len(s.List))
	}
	if s.List[0].Name != "date" || s.List[0].Value != "15-may-1847" {
		t.Errorf("List[0]: got {%q %q}", s.List[0].Name, s.List[0].Value)
	}
	if s.List[1].Name != "place" || s.List[1].Value != "neville, clermont,ohio,usa" {
		t.Errorf("List[1]: got {%q %q}", s.List[1].Name, s.List[1].Value)
	}
	if s.Body != "Free form commentary." {
		t.Errorf("Body: got %q", s.Body)
	}
}

func TestParse_multiLineValue(t *testing.T) {
	doc := Parse([]byte(parseTestDoc))
	s := doc.Sections[1] // death
	if len(s.List) != 3 {
		t.Fatalf("List len: got %d, want 3", len(s.List))
	}
	if s.List[1].Name != "note" {
		t.Errorf("List[1].Name: got %q", s.List[1].Name)
	}
	if !strings.Contains(s.List[1].Value, "multi line note") {
		t.Errorf("List[1].Value: got %q", s.List[1].Value)
	}
}

func TestParse_empty(t *testing.T) {
	doc := Parse([]byte(parseTestDoc))
	s := doc.Sections[2] // empty
	if s.List != nil || s.Body != "" {
		t.Errorf("expected empty section, got %+v", s)
	}
}

func TestParse_listOnly(t *testing.T) {
	doc := Parse([]byte(parseTestDoc))
	s := doc.Sections[3] // listonly
	if len(s.List) != 1 || s.List[0].Name != "key" || s.List[0].Value != "value" {
		t.Errorf("List: got %+v", s.List)
	}
	if s.Body != "" {
		t.Errorf("Body: got %q, want empty", s.Body)
	}
}

func TestParse_freeForm(t *testing.T) {
	doc := Parse([]byte(parseTestDoc))
	s := doc.Sections[4] // nolist
	if s.List != nil {
		t.Errorf("List: expected nil, got %+v", s.List)
	}
	if s.Body != "just some text" {
		t.Errorf("Body: got %q", s.Body)
	}
}

func TestParse_tags(t *testing.T) {
	doc := Parse([]byte(parseTestDoc))
	s := doc.Sections[5] // tags
	if len(s.List) != 3 {
		t.Fatalf("List len: got %d, want 3", len(s.List))
	}
	// Items with no bold key are keyless: the content is the value.
	for i, want := range []string{"alpha", "beta", "gamma"} {
		if s.List[i].Name != "" || s.List[i].Value != want {
			t.Errorf("List[%d]: got {%q %q}", i, s.List[i].Name, s.List[i].Value)
		}
	}
}

func TestParse_listTypes(t *testing.T) {
	doc := Parse([]byte(parseTestDoc))
	cases := []struct {
		idx  int
		name string
		want ListType
	}{
		{0, "birth", ListTypeKeyValue},
		{1, "death", ListTypeKeyValue},
		{2, "empty", ListTypeKeyValue}, // no list; zero value is fine
		{3, "listonly", ListTypeKeyValue},
		{4, "nolist", ListTypeKeyValue}, // no list; zero value is fine
		{5, "tags", ListTypeUnordered},
		{6, "steps", ListTypeOrdered},
	}
	for _, c := range cases {
		s := doc.Sections[c.idx]
		if s.Name != c.name {
			t.Errorf("Sections[%d].Name: got %q, want %q", c.idx, s.Name, c.name)
		}
		if s.ListType != c.want {
			t.Errorf("Sections[%d] (%s) ListType: got %d, want %d", c.idx, c.name, s.ListType, c.want)
		}
	}
	if doc.ListType != ListTypeKeyValue {
		t.Errorf("Doc.ListType: got %d, want ListTypeKeyValue", doc.ListType)
	}
}

func TestParse_orderedList(t *testing.T) {
	doc := Parse([]byte(parseTestDoc))
	s := doc.Sections[6] // steps
	if s.ListType != ListTypeOrdered {
		t.Fatalf("ListType: got %d, want ListTypeOrdered", s.ListType)
	}
	if len(s.List) != 3 {
		t.Fatalf("List len: got %d, want 3", len(s.List))
	}
	for i, want := range []string{"first", "second", "third"} {
		if s.List[i].Name != "" || s.List[i].Value != want {
			t.Errorf("List[%d]: got {%q %q}", i, s.List[i].Name, s.List[i].Value)
		}
	}
}

func TestSection_String_orderedList(t *testing.T) {
	s := Section{
		Name:     "steps",
		ListType: ListTypeOrdered,
		List:     []Pair{{Value: "first"}, {Value: "second"}, {Value: "third"}},
	}
	want := "## steps\n\n1. first\n2. second\n3. third"
	if got := s.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSection_String_unorderedList(t *testing.T) {
	s := Section{
		Name:     "tags",
		ListType: ListTypeUnordered,
		List:     []Pair{{Value: "alpha"}, {Value: "beta"}},
	}
	want := "## tags\n\n- alpha\n- beta"
	if got := s.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestParse_noH1(t *testing.T) {
	src := "## only\n\n- **k** v\n"
	doc := Parse([]byte(src))
	if doc.Name != "" {
		t.Errorf("Name: got %q, want empty", doc.Name)
	}
	if doc.List != nil || doc.Body != "" {
		t.Errorf("unexpected preamble: List=%v Body=%q", doc.List, doc.Body)
	}
	if len(doc.Sections) != 1 || doc.Sections[0].Name != "only" {
		t.Errorf("Sections: got %+v", doc.Sections)
	}
}

func TestParse_emptyDoc(t *testing.T) {
	doc := Parse([]byte(""))
	if doc.Name != "" || doc.List != nil || doc.Body != "" || doc.Sections != nil {
		t.Errorf("expected zero Doc, got %+v", doc)
	}
}

func TestParse_caseInsensitive(t *testing.T) {
	doc := Parse([]byte("## BIRTH\n\n- **k** v\n"))
	if len(doc.Sections) != 1 || doc.Sections[0].Name != "BIRTH" {
		t.Errorf("Sections: got %+v", doc.Sections)
	}
}

func TestParse_h3BetweenH2s(t *testing.T) {
	// H3 nodes at doc root (outside any H2) must be skipped, not panicked on.
	src := "## first\n\n### orphan\n\nsome text\n\n## second\n\n- **k** v\n"
	doc := Parse([]byte(src))
	if len(doc.Sections) != 2 {
		t.Fatalf("Sections len: got %d, want 2", len(doc.Sections))
	}
	if doc.Sections[0].Name != "first" || doc.Sections[1].Name != "second" {
		t.Errorf("Sections names: got %q %q", doc.Sections[0].Name, doc.Sections[1].Name)
	}
}

func TestParse_looseListMultiBlock(t *testing.T) {
	// Loose list items (blank-line separated) give ListItem multiple paragraph
	// blocks; the continuation block text must be appended to the value.
	src := "## s\n\n- **key**\n\n  continuation\n"
	doc := Parse([]byte(src))
	if len(doc.Sections) != 1 || len(doc.Sections[0].List) != 1 {
		t.Fatalf("unexpected parse result: %+v", doc)
	}
	p := doc.Sections[0].List[0]
	if p.Name != "key" {
		t.Errorf("Name: got %q", p.Name)
	}
	if !strings.Contains(p.Value, "continuation") {
		t.Errorf("Value: got %q, want continuation", p.Value)
	}
}

// ── Doc.String ───────────────────────────────────────────────────────────────

func TestDoc_String_empty(t *testing.T) {
	if got := (Doc{}).String(); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestDoc_String_nameOnly(t *testing.T) {
	d := Doc{Name: "My Document"}
	if got := d.String(); got != "# My Document" {
		t.Errorf("got %q", got)
	}
}

func TestDoc_String_full(t *testing.T) {
	d := Doc{
		Name: "My Document",
		List: []Pair{
			{Name: "author", Value: "John Smith"},
		},
		Body: "Intro.",
		Sections: []Section{
			{Name: "birth", List: []Pair{{Name: "date", Value: "1847"}}, Body: "Note."},
		},
	}
	want := "# My Document\n\n- **author** John Smith\n\nIntro.\n\n## birth\n\n- **date** 1847\n\nNote."
	if got := d.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestDoc_String_keylessPreamblePair(t *testing.T) {
	d := Doc{
		Name: "Tags",
		List: []Pair{{Value: "alpha"}, {Value: "beta"}},
	}
	want := "# Tags\n\n- alpha\n- beta"
	if got := d.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDoc_String_noH1(t *testing.T) {
	d := Doc{
		Sections: []Section{
			{Name: "only", List: []Pair{{Name: "k", Value: "v"}}},
		},
	}
	want := "## only\n\n- **k** v"
	if got := d.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDoc_String_roundtrip(t *testing.T) {
	orig := Parse([]byte(parseTestDoc))
	out := orig.String()
	got := Parse([]byte(out))

	if got.Name != orig.Name {
		t.Errorf("Name: got %q, want %q", got.Name, orig.Name)
	}
	if got.Body != orig.Body {
		t.Errorf("Body: got %q, want %q", got.Body, orig.Body)
	}
	if len(got.List) != len(orig.List) {
		t.Fatalf("List len: got %d, want %d", len(got.List), len(orig.List))
	}
	for i := range orig.List {
		if got.List[i] != orig.List[i] {
			t.Errorf("List[%d]: got %+v, want %+v", i, got.List[i], orig.List[i])
		}
	}
	if len(got.Sections) != len(orig.Sections) {
		t.Fatalf("Sections len: got %d, want %d", len(got.Sections), len(orig.Sections))
	}
	for i := range orig.Sections {
		g, o := got.Sections[i], orig.Sections[i]
		if g.Name != o.Name || g.Body != o.Body || len(g.List) != len(o.List) {
			t.Errorf("Sections[%d]: got %+v, want %+v", i, g, o)
			continue
		}
		for j := range o.List {
			if g.List[j] != o.List[j] {
				t.Errorf("Sections[%d].List[%d]: got %+v, want %+v", i, j, g.List[j], o.List[j])
			}
		}
	}
}

// ── Footnotes ────────────────────────────────────────────────────────────────

func TestParse_footnotes(t *testing.T) {
	doc := Parse([]byte(footnoteTestDoc))
	if len(doc.Footnotes) != 2 {
		t.Fatalf("Footnotes len: got %d, want 2", len(doc.Footnotes))
	}
	if doc.Footnotes[0].Name != "1" || doc.Footnotes[0].Value != "First footnote." {
		t.Errorf("Footnotes[0]: got {%q %q}", doc.Footnotes[0].Name, doc.Footnotes[0].Value)
	}
	if doc.Footnotes[1].Name != "src" || doc.Footnotes[1].Value != "Parish register, 1847." {
		t.Errorf("Footnotes[1]: got {%q %q}", doc.Footnotes[1].Name, doc.Footnotes[1].Value)
	}
}

func TestParse_footnotes_notInSectionBody(t *testing.T) {
	doc := Parse([]byte(footnoteTestDoc))
	if len(doc.Sections) != 1 {
		t.Fatalf("Sections len: got %d, want 1", len(doc.Sections))
	}
	s := doc.Sections[0]
	if strings.Contains(s.Body, "[^1]:") || strings.Contains(s.Body, "First footnote") {
		t.Errorf("Section body contains footnote definition: %q", s.Body)
	}
}

func TestParse_footnotes_referenceInBody(t *testing.T) {
	doc := Parse([]byte(footnoteTestDoc))
	s := doc.Sections[0]
	if !strings.Contains(s.Body, "[^1]") {
		t.Errorf("Section body should contain footnote reference [^1], got: %q", s.Body)
	}
}

func TestDoc_String_footnotes(t *testing.T) {
	d := Doc{
		Name: "Test",
		Footnotes: []Pair{
			{Name: "1", Value: "First footnote."},
			{Name: "src", Value: "Parish register, 1847."},
		},
	}
	want := "# Test\n\n[^1]:\n    First footnote.\n\n[^src]:\n    Parish register, 1847."
	if got := d.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestDoc_String_footnotes_roundtrip(t *testing.T) {
	orig := Parse([]byte(footnoteTestDoc))
	out := orig.String()
	got := Parse([]byte(out))

	if len(got.Footnotes) != len(orig.Footnotes) {
		t.Fatalf("Footnotes len: got %d, want %d", len(got.Footnotes), len(orig.Footnotes))
	}
	for i := range orig.Footnotes {
		if got.Footnotes[i] != orig.Footnotes[i] {
			t.Errorf("Footnotes[%d]: got %+v, want %+v", i, got.Footnotes[i], orig.Footnotes[i])
		}
	}
}

// ── test documents ───────────────────────────────────────────────────────────

const footnoteTestDoc = `# Birth Record

## birth

- **date** 15-may-1847
- **place** neville, ohio

Born in Ireland.[^1] See also the parish record.[^src]

[^1]: First footnote.
[^src]: Parish register, 1847.
`

const subsectionTestDoc = `## notes

### source

Parish register of Neville, Ohio.

### commentary

He was the eldest son.
Born in Ireland, emigrated circa 1820.

## other

### key

value
`

const parseTestDoc = `# My Document

- **author** John Smith
- **date** 2024

Introductory text.

## birth

- **date** 15-may-1847
- **place** neville, clermont,ohio,usa

Free form commentary.

## death

- **date** 19-may-1929
- **note**
    this is a
    multi line note
- **next** abc

## empty

## listonly

- **key** value

## nolist

just some text

## tags

- alpha
- beta
- gamma

## steps

1. first
2. second
3. third
`

// ── code / HTML blocks in body ───────────────────────────────────────────────

// codeBlockTestDoc exercises block types whose content is NOT stored in
// BlockNode.Source(): fenced code, indented code, and HTML blocks.
const codeBlockTestDoc = "## code\n" +
	"\n" +
	"- **lang** go\n" +
	"\n" +
	"Example:\n" +
	"\n" +
	"```go\n" +
	"x := 1\n" +
	"```\n" +
	"\n" +
	"Indented:\n" +
	"\n" +
	"    y := 2\n" +
	"\n" +
	"<div class=\"note\">raw html</div>\n" +
	"\n" +
	"Done.\n"

func TestParse_fencedCodeBlockInBody(t *testing.T) {
	doc := Parse([]byte(codeBlockTestDoc))
	if len(doc.Sections) != 1 {
		t.Fatalf("Sections len: got %d, want 1", len(doc.Sections))
	}
	body := doc.Sections[0].Body
	if !strings.Contains(body, "x := 1") {
		t.Errorf("fenced code block content missing from Body: %q", body)
	}
}

func TestParse_indentedCodeBlockInBody(t *testing.T) {
	doc := Parse([]byte(codeBlockTestDoc))
	body := doc.Sections[0].Body
	if !strings.Contains(body, "y := 2") {
		t.Errorf("indented code block content missing from Body: %q", body)
	}
}

func TestParse_htmlBlockInBody(t *testing.T) {
	doc := Parse([]byte(codeBlockTestDoc))
	body := doc.Sections[0].Body
	if !strings.Contains(body, "raw html") {
		t.Errorf("html block content missing from Body: %q", body)
	}
}

func TestParse_codeBlockBodySurroundingText(t *testing.T) {
	doc := Parse([]byte(codeBlockTestDoc))
	body := doc.Sections[0].Body
	for _, want := range []string{"Example:", "Indented:", "Done."} {
		if !strings.Contains(body, want) {
			t.Errorf("Body missing %q: %q", want, body)
		}
	}
}

// ── goldmark v2 footnote placement / decoding ────────────────────────────────

// In goldmark v2 footnote definitions are left where they appear in the source
// rather than being hoisted into a trailing list, so section scanning must
// collect and skip them wherever they occur instead of stopping at them.
func TestParse_footnoteMidDocument(t *testing.T) {
	src := "# T\n\n## one\n\nText one.[^a]\n\n[^a]: Mid-document note.\n\n" +
		"## two\n\nText two.[^b]\n\n[^b]: Trailing note.\n"
	doc := Parse([]byte(src))

	// A definition between two H2s must not terminate section scanning.
	if len(doc.Sections) != 2 {
		t.Fatalf("Sections len: got %d, want 2", len(doc.Sections))
	}
	if doc.Sections[0].Name != "one" || doc.Sections[1].Name != "two" {
		t.Errorf("Sections: got %q, %q", doc.Sections[0].Name, doc.Sections[1].Name)
	}
	// Definitions are collected in document order.
	if len(doc.Footnotes) != 2 {
		t.Fatalf("Footnotes len: got %d, want 2", len(doc.Footnotes))
	}
	if doc.Footnotes[0].Name != "a" || doc.Footnotes[0].Value != "Mid-document note." {
		t.Errorf("Footnotes[0]: got {%q %q}", doc.Footnotes[0].Name, doc.Footnotes[0].Value)
	}
	if doc.Footnotes[1].Name != "b" || doc.Footnotes[1].Value != "Trailing note." {
		t.Errorf("Footnotes[1]: got {%q %q}", doc.Footnotes[1].Name, doc.Footnotes[1].Value)
	}
	// No definition text leaks into a body; inline references stay put.
	for i, s := range doc.Sections {
		if strings.Contains(s.Body, "note.") {
			t.Errorf("Sections[%d].Body contains definition text: %q", i, s.Body)
		}
	}
	if doc.Sections[0].Body != "Text one.[^a]" {
		t.Errorf("Sections[0].Body: got %q", doc.Sections[0].Body)
	}
}

func TestGetSubSection_footnoteNotInValue(t *testing.T) {
	src := "## notes\n\n### one\n\nBody one.[^z]\n\n[^z]: note z.\n\n### two\n\nBody two.\n"
	s := GetSubSection([]byte(src), "notes")
	if len(s.List) != 2 {
		t.Fatalf("List len: got %d, want 2", len(s.List))
	}
	if s.List[0].Value != "Body one.[^z]" {
		t.Errorf("List[0].Value: got %q, want %q", s.List[0].Value, "Body one.[^z]")
	}
}

// Names are plain text: goldmark v2 resolves backslash escapes and entity
// references at parse time, so a name arrives decoded. Values are raw
// markdown and keep their source bytes.
func TestParse_escapedKey(t *testing.T) {
	doc := Parse([]byte("## s\n\n- **a\\*b** v1\n- **plain** x\\*y\n"))
	list := doc.Sections[0].List
	if len(list) != 2 {
		t.Fatalf("List len: got %d, want 2", len(list))
	}
	if list[0].Name != "a*b" {
		t.Errorf("List[0].Name: got %q, want %q", list[0].Name, "a*b")
	}
	if list[1].Value != `x\*y` {
		t.Errorf("List[1].Value: got %q, want %q", list[1].Value, `x\*y`)
	}
}

// ── plain-text names, raw markdown values ────────────────────────────────────

func TestParse_valueKeepsRawMarkdown(t *testing.T) {
	src := "## s\n\n- **k** some *emph*, `code`, and [docs](http://x.com)\n"
	doc := Parse([]byte(src))
	p := doc.Sections[0].List[0]
	if p.Name != "k" {
		t.Errorf("Name: got %q, want %q", p.Name, "k")
	}
	want := "some *emph*, `code`, and [docs](http://x.com)"
	if p.Value != want {
		t.Errorf("Value: got %q, want %q", p.Value, want)
	}
}

func TestParse_keylessItemKeepsRawMarkdown(t *testing.T) {
	doc := Parse([]byte("## s\n\n- alpha\n- see [docs](http://x.com)\n"))
	list := doc.Sections[0].List
	if len(list) != 2 {
		t.Fatalf("List len: got %d, want 2", len(list))
	}
	for i, want := range []string{"alpha", "see [docs](http://x.com)"} {
		if list[i].Name != "" || list[i].Value != want {
			t.Errorf("List[%d]: got {%q %q}, want {%q %q}", i, list[i].Name, list[i].Value, "", want)
		}
	}
}

func TestString_valueNotEscaped(t *testing.T) {
	s := Section{Name: "s", List: []Pair{{Name: "k", Value: "*emph* and [docs](http://x.com)"}}}
	want := "## s\n\n- **k** *emph* and [docs](http://x.com)"
	if got := s.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A bullet whose raw value opens with bold text is indistinguishable from a
// keyed entry: the format's first-element rule reads it back as a key.
func TestString_keylessValueLeadingBoldIsAmbiguous(t *testing.T) {
	s := Section{Name: "s", ListType: ListTypeUnordered, List: []Pair{{Value: "**bold** start"}}}
	back := Parse([]byte(s.String())).Sections[0].List[0]
	if back.Name != "bold" || back.Value != "start" {
		t.Errorf("got {%q %q}, want {%q %q}", back.Name, back.Value, "bold", "start")
	}
}

func TestString_escapesNames(t *testing.T) {
	names := []string{
		"a*b", "C & D_e", "x [1]", "under_score", `back\slash`,
		"code`tick", "trailing #", "#", "<html>", "&amp;", "1 < 2",
	}
	for _, name := range names {
		d := Doc{
			Name:     name,
			Sections: []Section{{Name: name, List: []Pair{{Name: name, Value: "v"}}}},
		}
		got := Parse([]byte(d.String()))
		if got.Name != name {
			t.Errorf("Doc.Name: got %q, want %q (rendered %q)", got.Name, name, d.String())
		}
		if len(got.Sections) != 1 {
			t.Fatalf("Sections len: got %d, want 1 (rendered %q)", len(got.Sections), d.String())
		}
		if got.Sections[0].Name != name {
			t.Errorf("Section.Name: got %q, want %q (rendered %q)", got.Sections[0].Name, name, d.String())
		}
		if len(got.Sections[0].List) != 1 || got.Sections[0].List[0].Name != name {
			t.Errorf("Pair.Name: got %+v, want %q (rendered %q)", got.Sections[0].List, name, d.String())
		}
	}
}

func TestString_escapesFootnoteLabel(t *testing.T) {
	d := Doc{Footnotes: []Pair{{Name: "a]b", Value: "note."}}}
	got := Parse([]byte(d.String()))
	if len(got.Footnotes) != 1 || got.Footnotes[0].Name != "a]b" {
		t.Errorf("Footnotes: got %+v, want label %q (rendered %q)", got.Footnotes, "a]b", d.String())
	}
}

func TestParse_multiLineValueRoundtrip(t *testing.T) {
	doc := Parse([]byte("## s\n\n- **note** first line\n  second line\n"))
	p := doc.Sections[0].List[0]
	if p.Value != "first line\nsecond line" {
		t.Fatalf("Value: got %q", p.Value)
	}
	back := Parse([]byte(doc.String())).Sections[0].List[0]
	if back != p {
		t.Errorf("roundtrip: got %+v, want %+v (rendered %q)", back, p, doc.String())
	}
}

func TestParse_nestedListInValueRoundtrip(t *testing.T) {
	doc := Parse([]byte("## s\n\n- **k** v\n\n  - nested one\n  - nested two\n"))
	p := doc.Sections[0].List[0]
	if p.Value != "v\n\n- nested one\n- nested two" {
		t.Fatalf("Value: got %q", p.Value)
	}
	back := Parse([]byte(doc.String())).Sections[0].List[0]
	if back != p {
		t.Errorf("roundtrip: got %+v, want %+v (rendered %q)", back, p, doc.String())
	}
}

// ── Body is raw markdown ─────────────────────────────────────────────────────

func TestParse_bodyKeepsListsAndBlankLines(t *testing.T) {
	doc := Parse([]byte("## s\n\n- **k** v\n\ntext\n\n- a\n- b\n\nend\n"))
	want := "text\n\n- a\n- b\n\nend"
	if got := doc.Sections[0].Body; got != want {
		t.Errorf("Body: got %q, want %q", got, want)
	}
}

func TestParse_bodyKeepsCodeFences(t *testing.T) {
	doc := Parse([]byte("## s\n\n```go\nx := 1\n```\n\ndone\n"))
	want := "```go\nx := 1\n```\n\ndone"
	if got := doc.Sections[0].Body; got != want {
		t.Errorf("Body: got %q, want %q", got, want)
	}
}

func TestParse_bodyKeepsIndentAndQuoteMarkers(t *testing.T) {
	doc := Parse([]byte("## s\n\ntext\n\n    y := 2\n\n> quoted\n> more\n"))
	want := "text\n\n    y := 2\n\n> quoted\n> more"
	if got := doc.Sections[0].Body; got != want {
		t.Errorf("Body: got %q, want %q", got, want)
	}
}

func TestParse_bodyRoundtrip(t *testing.T) {
	src := "## s\n\n- **k** v\n\ntext\n\n- a\n- b\n\n```go\nx := 1\n```\n\n> quoted\n"
	doc := Parse([]byte(src))
	back := Parse([]byte(doc.String()))
	if back.Sections[0].Body != doc.Sections[0].Body {
		t.Errorf("Body roundtrip: got %q, want %q", back.Sections[0].Body, doc.Sections[0].Body)
	}
}

func TestParse_bodyKeepsH3Markers(t *testing.T) {
	doc := Parse([]byte("## s\n\ntext\n\n### sub\n\nmore\n"))
	want := "text\n\n### sub\n\nmore"
	if got := doc.Sections[0].Body; got != want {
		t.Errorf("Body: got %q, want %q", got, want)
	}
}

func TestParse_fencedCodeInValueRoundtrip(t *testing.T) {
	src := "## s\n\n- **k** v\n\n  ```go\n  x := 1\n  ```\n\n- **k2** w\n"
	doc := Parse([]byte(src))
	p := doc.Sections[0].List[0]
	if p.Value != "v\n\n```go\nx := 1\n```" {
		t.Fatalf("Value: got %q", p.Value)
	}
	back := Parse([]byte(doc.String())).Sections[0].List
	if len(back) != 2 || back[0] != p || back[1].Value != "w" {
		t.Errorf("roundtrip: got %+v, want %+v (rendered %q)", back, doc.Sections[0].List, doc.String())
	}
}

func TestParse_footnoteMultiBlockRoundtrip(t *testing.T) {
	// A definition's continuation indent belongs to the format, not the value,
	// so it must be stripped or it compounds on every round trip.
	for _, want := range []string{"one\n\ntwo", "- x\n- y"} {
		d := Doc{Footnotes: []Pair{{Name: "a", Value: want}}}
		got := Parse([]byte(d.String()))
		if len(got.Footnotes) != 1 || got.Footnotes[0].Value != want {
			t.Errorf("Footnotes: got %+v, want value %q (rendered %q)", got.Footnotes, want, d.String())
		}
	}
}

func TestGetSubSection_deepHeadingStaysInValue(t *testing.T) {
	// H1/H2 end the section and H3 starts the next subsection, but an H4 is
	// part of the value it appears in.
	src := "## notes\n\n### a\n\ntext\n\n#### deeper\n\nmore\n"
	s := GetSubSection([]byte(src), "notes")
	if len(s.List) != 1 {
		t.Fatalf("List len: got %d, want 1", len(s.List))
	}
	want := "text\n\n#### deeper\n\nmore"
	if s.List[0].Value != want {
		t.Errorf("Value: got %q, want %q", s.List[0].Value, want)
	}
}

// ── Validate ─────────────────────────────────────────────────────────────────

func TestValidate_clean(t *testing.T) {
	for _, src := range []string{parseTestDoc, footnoteTestDoc, subsectionTestDoc, codeBlockTestDoc} {
		if err := Parse([]byte(src)).Validate(); err != nil {
			t.Errorf("Parse(%.20q...).Validate(): got %v, want nil", src, err)
		}
	}
	if err := GetSubSection([]byte(subsectionTestDoc), "notes").Validate(); err != nil {
		t.Errorf("GetSubSection.Validate(): got %v, want nil", err)
	}
}

func TestValidate_rules(t *testing.T) {
	cases := []struct {
		name string
		doc  Doc
		want error
	}{
		{"doc name newline", Doc{Name: "a\nb"}, ErrNameNewline},
		{"section name newline", Doc{Sections: []Section{{Name: "a\nb"}}}, ErrNameNewline},
		{"pair name newline", Doc{List: []Pair{{Name: "a\nb", Value: "v"}}}, ErrNameNewline},
		{"footnote label newline", Doc{Footnotes: []Pair{{Name: "a\nb", Value: "x"}}}, ErrNameNewline},
		{"keyless bold", Doc{ListType: ListTypeUnordered, List: []Pair{{Value: "**bold** start"}}}, ErrKeylessBold},
		{"keyless bold, ordered", Doc{ListType: ListTypeOrdered, List: []Pair{{Value: "**bold** start"}}}, ErrKeylessBold},
		{"key-value without key", Doc{List: []Pair{{Value: "plain"}}}, ErrMissingKey},
		{"unordered with key", Doc{ListType: ListTypeUnordered, List: []Pair{{Name: "k", Value: "v"}}}, ErrUnexpectedKey},
		{"body starts with list", Doc{Body: "- a\n- b"}, ErrBodyList},
		{"body after list starts with list", Doc{List: []Pair{{Name: "k", Value: "v"}}, Body: "- a"}, ErrBodyList},
		{"body h2", Doc{Body: "text\n\n## other"}, ErrBodyHeading},
		{"body h1", Doc{Body: "text\n\n# top"}, ErrBodyHeading},
		{"section body h2", Doc{Sections: []Section{{Name: "s", Body: "text\n\n## other"}}}, ErrBodyHeading},
		{"subsection h3", Doc{Sections: []Section{{Name: "s", ListType: ListTypeSubsection, List: []Pair{{Name: "a", Value: "### x"}}}}}, ErrSubsectionHeading},
		{"subsection h2", Doc{Sections: []Section{{Name: "s", ListType: ListTypeSubsection, List: []Pair{{Name: "a", Value: "## x"}}}}}, ErrSubsectionHeading},
	}
	for _, c := range cases {
		err := c.doc.Validate()
		if err == nil {
			t.Errorf("%s: got nil, want %v", c.name, c.want)
			continue
		}
		if !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
}

// Content that is legal even though it looks risky.
func TestValidate_allowed(t *testing.T) {
	cases := []struct {
		name string
		doc  Doc
	}{
		{"trimmed name", Doc{Name: "  spaced  ", Sections: []Section{{Name: " s "}}}},
		{"multi-line value", Doc{List: []Pair{{Name: "k", Value: "a\nb"}}}},
		{"keyless multi-line value", Doc{ListType: ListTypeUnordered, List: []Pair{{Value: "a\n- b"}}}},
		{"keyless entry after a keyed one", Doc{List: []Pair{{Name: "k", Value: "v"}, {Value: "tag"}}}},
		{"body h3", Doc{Body: "text\n\n### sub"}},
		{"body list not first", Doc{Body: "text\n\n- a\n- b"}},
		{"subsection h4", Doc{Sections: []Section{{Name: "s", ListType: ListTypeSubsection, List: []Pair{{Name: "a", Value: "#### x"}}}}}},
		{"heading inside a list item", Doc{Body: "text\n\n- item\n\n  ## nested"}},
		{"ordered list with keys", Doc{ListType: ListTypeOrdered, List: []Pair{{Name: "k", Value: "v"}}}},
	}
	for _, c := range cases {
		if err := c.doc.Validate(); err != nil {
			t.Errorf("%s: got %v, want nil", c.name, err)
		}
	}
}

// Every rule Validate reports must correspond to a real round-trip failure,
// and everything it passes must round-trip.
func TestValidate_agreesWithRoundtrip(t *testing.T) {
	docs := []Doc{
		Parse([]byte(parseTestDoc)),
		Parse([]byte(footnoteTestDoc)),
		{Name: "n", List: []Pair{{Name: "k", Value: "a\nb"}}, Body: "text\n\n### sub"},
		{ListType: ListTypeUnordered, List: []Pair{{Value: "a\n- b"}, {Value: "plain"}}},
		{ListType: ListTypeOrdered, List: []Pair{{Value: "first"}, {Value: "second"}}},
		{Sections: []Section{{Name: "s", List: []Pair{{Name: "k", Value: "```go\nx := 1\n```"}}}}},
	}
	for _, d := range docs {
		if err := d.Validate(); err != nil {
			t.Errorf("Validate: got %v, want nil for %+v", err, d)
			continue
		}
		if got := Parse([]byte(d.String())); !reflect.DeepEqual(got, d) {
			t.Errorf("roundtrip of valid doc:\n got  %+v\n want %+v\n from %q", got, d, d.String())
		}
	}
}

func TestValidate_errorNamesField(t *testing.T) {
	d := Doc{Sections: []Section{{Name: "birth"}, {Name: "death", Body: "text\n\n## other"}}}
	err := d.Validate()
	if err == nil {
		t.Fatal("got nil error")
	}
	want := `Sections[1] "death": Body: ` + ErrBodyHeading.Error()
	if err.Error() != want {
		t.Errorf("got %q, want %q", err.Error(), want)
	}
}

func TestMustString_valid(t *testing.T) {
	d := Parse([]byte(parseTestDoc))
	if got := d.MustString(); got != d.String() {
		t.Errorf("Doc.MustString differs from Doc.String")
	}
	s := d.Sections[0]
	if got := s.MustString(); got != s.String() {
		t.Errorf("Section.MustString differs from Section.String")
	}
}

func TestMustString_panics(t *testing.T) {
	cases := []struct {
		name string
		call func() string
		want error
	}{
		{"doc", Doc{Body: "- a\n- b"}.MustString, ErrBodyList},
		{"section", Section{Name: "s", Body: "text\n\n## other"}.MustString, ErrBodyHeading},
	}
	for _, c := range cases {
		func() {
			defer func() {
				r := recover()
				if r == nil {
					t.Errorf("%s: did not panic", c.name)
					return
				}
				err, ok := r.(error)
				if !ok {
					t.Errorf("%s: panic value %v is not an error", c.name, r)
					return
				}
				if !errors.Is(err, c.want) {
					t.Errorf("%s: panicked with %v, want %v", c.name, err, c.want)
				}
			}()
			c.call()
		}()
	}
}
