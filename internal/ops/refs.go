package ops

import (
	"fmt"
	"path/filepath"

	"github.com/darley-raffael/agentrec/internal/rec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

// refTarget is the record type a reference points to.
type refTarget struct {
	set  *rec.RecordSet
	sc   *schema.Schema
	file string // "" for the same file
}

// byKey indexes every record of the target (hidden ones too) by normalized key.
func (r *refTarget) byKey() map[string]*rec.Block {
	out := map[string]*rec.Block{}
	for _, b := range r.set.Records {
		if v, ok := b.Get(r.sc.Key); ok {
			out[r.sc.KeyNorm(v)] = b
		}
	}
	return out
}

// loader resolves %agentrec_ref targets relative to env.Path; cur is the
// document being processed (a reference to the same file uses it, not the
// copy on disk). Loaded files are read once per operation.
type loader struct {
	env   Env
	cur   *rec.Document
	cache map[string]*rec.Document
}

func (env Env) loader(cur *rec.Document) *loader {
	return &loader{env: env, cur: cur, cache: map[string]*rec.Document{}}
}

func (l *loader) path(file string) string {
	if filepath.IsAbs(file) || l.env.Path == "" {
		return filepath.Clean(file)
	}
	return filepath.Join(filepath.Dir(l.env.Path), file)
}

func (l *loader) target(ref schema.ExtRef) (*refTarget, error) {
	path := l.path(ref.File)
	file := ref.File
	var d *rec.Document
	switch {
	case l.env.Path != "" && samePath(path, l.env.Path):
		d, file = l.cur, "" // same file: like %type FIELD rec TYPE
	case l.cache[path] != nil:
		d = l.cache[path]
	case l.env.Load == nil:
		return nil, fmt.Errorf("no file context")
	default:
		var err error
		if d, err = l.env.Load(path); err != nil {
			return nil, err
		}
		l.cache[path] = d
	}
	sets := d.Sets()
	var set *rec.RecordSet
	if ref.Type == "" {
		if len(sets) != 1 {
			return nil, fmt.Errorf("%s has %d record types; name one in %%agentrec_ref", ref.File, len(sets))
		}
		set = sets[0]
	} else {
		for _, s := range sets {
			if s.Name == ref.Type {
				set = s
			}
		}
		if set == nil {
			return nil, fmt.Errorf("type %s does not exist in %s", ref.Type, ref.File)
		}
	}
	sc := schema.Compile(set)
	if sc.Key == "" {
		return nil, fmt.Errorf("type %s in %s has no %%key", set.Name, ref.File)
	}
	return &refTarget{set: set, sc: sc, file: file}, nil
}

func samePath(a, b string) bool {
	return canonical(a) == canonical(b)
}

func canonical(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

// resolver adapts the loader to schema.ValidateWith.
func (env Env) resolver(cur *rec.Document) schema.Resolver {
	l := env.loader(cur)
	return func(ref schema.ExtRef) (*schema.Schema, map[string]bool, string, bool) {
		t, err := l.target(ref)
		if err != nil {
			return nil, nil, err.Error(), false
		}
		keys := map[string]bool{}
		for k := range t.byKey() {
			keys[k] = true
		}
		return t.sc, keys, "", true
	}
}
