package arec

import "strings"

// Editing the header one directive at a time (esquema-por-comando D-2): a
// changed directive is re-emitted in canonical form; the other directives,
// the comments between them and the formatting stay byte for byte.

// DirRef points to a directive of the header: its block and its index in
// Block.Nodes. A DirRef is valid until the next insertion or removal in the
// same block.
type DirRef struct {
	Block *Block
	Index int
}

// headerBlocks returns the header blocks before the first record.
func (d *Document) headerBlocks() []*Block {
	var out []*Block
	for _, b := range d.Blocks {
		if b.Kind == KindRecord {
			break
		}
		if b.Kind == KindHeader {
			out = append(out, b)
		}
	}
	return out
}

// Directives returns references to the directives of the header, in file
// order (the same order as Header).
func (d *Document) Directives() []DirRef {
	var out []DirRef
	for _, b := range d.headerBlocks() {
		for i := range b.Nodes {
			out = append(out, DirRef{Block: b, Index: i})
		}
	}
	return out
}

// Directive returns a deep copy of a directive, safe to change and pass to
// SetDirective.
func (d *Document) Directive(r DirRef) Node { return cloneNode(r.Block.Nodes[r.Index]) }

func cloneNode(n Node) Node {
	if n.Children != nil {
		ch := make([]Node, len(n.Children))
		for i, c := range n.Children {
			ch[i] = cloneNode(c)
		}
		n.Children = ch
	}
	return n
}

func (b *Block) partOf(index int) int {
	for i, p := range b.Parts {
		if p.Directive == index {
			return i
		}
	}
	return -1
}

// SetDirective replaces a directive; only its lines change when written.
func (d *Document) SetDirective(r DirRef, n Node) {
	b := r.Block
	b.Nodes[r.Index] = n
	if i := b.partOf(r.Index); i >= 0 {
		b.Parts[i].Dirty = true
	}
	b.Dirty = true
}

// InsertDirective adds a directive after another one, or at the end of the
// last header block when after is nil (a new header block after the first
// block when the file has none). It returns the reference to the new
// directive.
func (d *Document) InsertDirective(after *DirRef, n Node) DirRef {
	var b *Block
	pos := 0
	if after != nil {
		b, pos = after.Block, after.Index+1
	} else {
		hs := d.headerBlocks()
		if len(hs) == 0 {
			b = &Block{Kind: KindHeader, Dirty: true}
			d.Blocks = append([]*Block{b}, d.Blocks...)
		} else {
			b = hs[len(hs)-1]
		}
		pos = len(b.Nodes)
	}
	b.Nodes = append(b.Nodes[:pos:pos], append([]Node{n}, b.Nodes[pos:]...)...)
	if b.Parts != nil {
		at := len(b.Parts) // after the part of the previous directive, or at the end
		if pos > 0 {
			at = b.partOf(pos-1) + 1
		}
		for i := range b.Parts {
			if b.Parts[i].Directive >= pos {
				b.Parts[i].Directive++
			}
		}
		b.Parts = append(b.Parts[:at:at], append([]Part{{Directive: pos, Dirty: true}}, b.Parts[at:]...)...)
	}
	b.Dirty = true
	return DirRef{Block: b, Index: pos}
}

// InsertHeaderBlock adds a new header block after a block of the header,
// separated by a blank line, and returns it (used to keep the %field
// declarations apart from the other directives).
func (d *Document) InsertHeaderBlock(after *Block) *Block {
	nb := &Block{Kind: KindHeader, Dirty: true}
	i := d.index(after)
	rest := append([]*Block{{Kind: KindBlank, Raw: d.LE}, nb}, d.Blocks[i+1:]...)
	d.Blocks = append(d.Blocks[:i+1], rest...)
	return nb
}

// RemoveDirective deletes a directive; the loose lines around it stay. A
// header block left empty is removed with one adjacent blank separator.
func (d *Document) RemoveDirective(r DirRef) {
	b := r.Block
	b.Nodes = append(b.Nodes[:r.Index:r.Index], b.Nodes[r.Index+1:]...)
	if b.Parts != nil {
		var parts []Part
		for _, p := range b.Parts {
			switch {
			case p.Directive == r.Index:
				continue
			case p.Directive > r.Index:
				p.Directive--
			}
			parts = append(parts, p)
		}
		b.Parts = parts
	}
	b.Dirty = true
	if len(b.Nodes) == 0 && len(b.Parts) == 0 {
		d.Remove(b)
	}
}

// String renders a directive with its properties in canonical form, with
// "\n" line endings.
func (n Node) String() string {
	var sb strings.Builder
	writeNode(&sb, n, "", "\n", 0)
	return sb.String()
}

// Rename renames a field of the record, keeping its position and value.
func (b *Block) Rename(old, name string) bool {
	i := b.find(old)
	if i < 0 {
		return false
	}
	b.Entries[i].Field.Name = name
	b.Dirty = true
	return true
}
