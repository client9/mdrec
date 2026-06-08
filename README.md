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
| Unordered list, no leading bold | `ListTypeUnordered` | full item text | empty |
| Ordered list | `ListTypeOrdered` | full item text | empty |

### Key-value pairs

Key-value pairs use an unordered list where each item begins with `**bold**`:

```markdown
- **name** single line value
- **note**
    continuation on the next line
- tag-only-no-value
```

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
    ListTypeKeyValue  ListType = 0 // unordered list with **bold** keys (default)
    ListTypeUnordered ListType = 1 // plain unordered list
    ListTypeOrdered   ListType = 2 // plain ordered list
)

type Doc struct {
    Name      string    // H1 heading text
    ListType  ListType  // how the preamble list was encoded
    List      []Pair    // pairs from preamble list
    Body      string    // free-form preamble content
    Sections  []Section // H2 sections in document order
    Footnotes []Pair    // footnote definitions: Name=label, Value=content
}

type Section struct {
    Name     string
    ListType ListType // how the section list was encoded
    List     []Pair
    Body     string
}

type Pair struct {
    Name  string
    Value string
}
```

## License

MIT
