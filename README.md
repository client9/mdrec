# mdrec

`mdrec` is a Go package for parsing structured markdown records. It maps between a specific markdown convention and Go types, and can serialize back to the same markdown format.

## Format

A document is an optional H1 section followed by H2 sections. Each section contains either a bullet list of key-value pairs followed by free-form text, or just free-form text. Footnote definitions are collected into `Doc.Footnotes`.

```markdown
# Document Title

- **author** Jane Smith
- **date** 1847-05-15

Optional preamble text.

## birth

- **date** 15-may-1847
- **place** Neville, Clermont, Ohio, USA

Free-form body text after the list.[^1]

## notes

Free-form body only — no list.

[^1]: Parish register of Neville, Ohio.
```

### Section parsing rule

The first non-empty element after a heading determines the mode:

- **List first** → the list is parsed as key-value pairs; everything after is the body.
- **Anything else first** → everything is the body; no key-value pairs are extracted.

This means a preamble before a list is not supported in structured sections. If you want key-value pairs, the list must come first.

### Key-value pairs

List items are parsed as `**key** value`. The `**bold**` text is the key; the rest of the line (and any continuation lines) is the value.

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
type Doc struct {
    Name      string    // H1 heading text
    List      []Pair    // key-value pairs from preamble
    Body      string    // free-form preamble content
    Sections  []Section // H2 sections in document order
    Footnotes []Pair    // footnote definitions: Name=label, Value=content
}

type Section struct {
    Name string
    List []Pair
    Body string
}

type Pair struct {
    Name  string
    Value string
}
```

## License

MIT
