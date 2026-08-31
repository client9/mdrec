# mdrec

`mdrec` is a Go package for parsing structured markdown records. It maps between a specific markdown convention and Go types, and can serialize back to the same markdown format.

## Format

A document is an optional H1 section followed by H2 sections. Each section contains either a list followed by free-form text, or just free-form text. Footnote definitions are collected into `Doc.Footnotes`.

```markdown
# Document Title

- **author** Jane Smith
- **date** 1847-05-15

Optional preamble text.

## birth

- **date** 15-may-1847
- **place** Neville, Clermont, Ohio, USA

Free-form body text after the list.[^1]

## steps

1. first
2. second
3. third

## tags

- alpha
- beta

## notes

Free-form body only — no list.

[^1]: Parish register of Neville, Ohio.
```

### Section parsing rule

The first non-empty element after a heading determines the mode:

- **List first** → the list is parsed into `[]Pair`; everything after is the body.
- **Anything else first** → everything is the body; no pairs are extracted.

The list type is recorded in `Section.ListType` (and `Doc.ListType` for the preamble):

| Source | `ListType` | `Pair.Name` | `Pair.Value` |
|---|---|---|---|
| Unordered list, first item starts with `**bold**` | `ListTypeKeyValue` | bold text | remainder |
| Unordered list, no leading bold | `ListTypeUnordered` | empty | full item |
| Ordered list | `ListTypeOrdered` | empty | full item |

An item with no `**bold**` key is *keyless*: `Name` is empty and the whole item
is the `Value`. This holds in every list type, so a tag-style entry in a
key-value list is a value too.

### Names are text, values are markdown

`Pair.Name`, `Doc.Name` and `Section.Name` are **plain text**. Backslash
escapes and character references are resolved when parsing, and re-escaped when
serializing, so a key written `**a\*b**` is the Go string `a*b` and comes back
out as `**a\*b**`.

`Pair.Value`, `Body` and footnote values are **raw markdown**, kept verbatim
from the source and written back unchanged. Emphasis, links and code spans
survive a round trip:

```go
doc := mdrec.Parse([]byte("## s\n\n- **source** see [docs](http://x.com)\n"))
doc.Sections[0].List[0].Value // "see [docs](http://x.com)"
```

Because values are raw, a keyless value that begins with bold text is
indistinguishable from a key when reparsed: `Pair{Value: "**bold** start"}`
serializes to `- **bold** start` and reads back as `{Name: "bold", Value:
"start"}`. That ambiguity is inherent to the format.

### Key-value pairs

Key-value pairs use an unordered list where each item begins with `**bold**`:

```markdown
- **name** single line value
- **note**
    continuation on the next line
- tag-only-no-key
```

### Content restrictions

A few shapes of content cannot survive a round trip, because the markdown they
serialize to means something else when read back. `Validate` reports them:

```go
if err := doc.Validate(); err != nil {
    log.Fatal(err) // Sections[1] "death": Body: body contains a top-level H1 or H2 heading
}
```

| Field | Rule | Otherwise |
|---|---|---|
| any name, and footnote labels | no newlines | folded to a space (`ErrNameNewline`) |
| keyless `Value` | must not start with bold text | reparses as that entry's key (`ErrKeylessBold`) |
| `ListTypeKeyValue` | first entry must have a key | list reparses as `ListTypeUnordered` (`ErrMissingKey`) |
| `ListTypeUnordered` | first entry must not have a key | list reparses as `ListTypeKeyValue` (`ErrUnexpectedKey`) |
| `Body` | must not start with a list | reparses as the entry list (`ErrBodyList`) |
| `Body` | no top-level H1 or H2 | H2 starts a new section, H1 drops the rest (`ErrBodyHeading`) |
| `ListTypeSubsection` `Value` | no top-level H1, H2 or H3 | H3 splits off a subsection, H1/H2 end the section (`ErrSubsectionHeading`) |

Leading and trailing whitespace in a name is not an error: it is trimmed when
parsing and when serializing. Multi-line values are fine in every list type,
including ordered and unordered ones — continuation lines are indented on the
way out and dedented on the way in. Headings nested inside a list item or block
quote are fine too; only top-level ones change the document's structure.

`String` never fails and never returns an error: it folds newlines in names and
trims surrounding whitespace, and writes everything else as given. `Validate`
is how you find out first. Its errors wrap the sentinels above, so
`errors.Is(err, mdrec.ErrBodyList)` works, and they are joined — one error per
problem, each naming its field.

`MustString` combines the two: it validates, panics with that error when the
content is invalid, and otherwise returns `String`. Use it where invalid
content means a bug in the calling code; use `Validate` plus `String` where the
content comes from somewhere you do not control.

### Footnotes

Footnote definitions (`[^label]: content`) are extracted into `Doc.Footnotes` and never appear in any section body. Inline references (`[^label]`) remain in body text as-is.

## Installation

```
go get github.com/client9/mdrec
```

## Usage

```go
import "github.com/client9/mdrec"

src, _ := os.ReadFile("record.md")
doc := mdrec.Parse(src)

fmt.Println(doc.Name)       // H1 text
fmt.Println(doc.Body)       // preamble body
for _, p := range doc.List {
    fmt.Printf("%s: %s\n", p.Name, p.Value)
}

for _, s := range doc.Sections {
    fmt.Println(s.Name)     // H2 text
    for _, p := range s.List {
        fmt.Printf("  %s: %s\n", p.Name, p.Value)
    }
    fmt.Println(s.Body)
}

for _, fn := range doc.Footnotes {
    fmt.Printf("[^%s]: %s\n", fn.Name, fn.Value)
}

// Serialize back to markdown
fmt.Println(doc.String())

// Report content that would not survive a round trip
if err := doc.Validate(); err != nil {
    log.Print(err)
}

// Or serialize and panic on such content, where it is a programming error
fmt.Println(doc.MustString())
```

### H3 subsections

`GetSubSection` parses a single named H2 section using H3 headings as keys. Each H3 becomes a `Pair` whose `Value` is the raw markdown between that H3 and the next heading.

```markdown
## notes

### source

Parish register of Neville, Ohio.

### commentary

He was the eldest son, born in Ireland, emigrated circa 1820.
```

```go
s := mdrec.GetSubSection(src, "notes")
for _, p := range s.List {
    fmt.Printf("%s:\n%s\n", p.Name, p.Value)
}
```

## Types

```go
type ListType int

const (
    ListTypeKeyValue   ListType = 0 // unordered list with **bold** keys (default)
    ListTypeUnordered  ListType = 1 // plain unordered list
    ListTypeOrdered    ListType = 2 // plain ordered list
    ListTypeSubsection ListType = 3 // H3 headings as keys (GetSubSection)
)

type Doc struct {
    Name      string    // H1 heading text (plain text)
    ListType  ListType  // how the preamble list was encoded
    List      []Pair    // pairs from preamble list
    Body      string    // free-form preamble content (raw markdown)
    Sections  []Section // H2 sections in document order
    Footnotes []Pair    // footnote definitions: Name=label, Value=raw markdown
}

type Section struct {
    Name     string   // H2 heading text (plain text)
    ListType ListType // how the section list was encoded
    List     []Pair
    Body     string // raw markdown
}

type Pair struct {
    Name  string // key, plain text; empty when the entry has no key
    Value string // content, raw markdown
}
```

## License

MIT
