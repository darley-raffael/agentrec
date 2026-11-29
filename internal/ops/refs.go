package ops

import (
	"fmt"
	"path/filepath"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/schema"
)

// refTarget is the file a record reference points to.
type refTarget struct {
	recs []*arec.Block
	sc   *schema.Schema
	file string // "" for the same file
}

// byKey indexes every record of the target (hidden ones too) by normalized key.
func (r *refTarget) byKey() map[string]*arec.Block {
	out := map[string]*arec.Block{}
	for _, b := range r.recs {
		if v, ok := b.Get(r.sc.Key); ok {
			out[r.sc.KeyNorm(v)] = b
		}
	}
	return out
}

// loader resolves record targets relative to env.Path; cur is the document
// being processed (a reference to the same file uses it, not the copy on
// disk). Loaded files are read once per operation.
type loader struct {
	env   Env
	cur   *arec.Document
	cache map[string]*arec.Document
}

func (env Env) loader(cur *arec.Document) *loader {
	return &loader{env: env, cur: cur, cache: map[string]*arec.Document{}}
}

func (l *loader) path(file string) string {
	if filepath.IsAbs(file) || l.env.Path == "" {
		return filepath.Clean(file)
	}
	return filepath.Join(filepath.Dir(l.env.Path), file)
}

// target loads the .arec file of a record target (record: FILE).
func (l *loader) target(file string) (*refTarget, error) {
	path := l.path(file)
	var d *arec.Document
	switch {
	case l.env.Path != "" && samePath(path, l.env.Path):
		d, file, path = l.cur, "", l.env.Path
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
	sc := schema.Compile(d, path)
	if sc.Key == "" {
		return nil, fmt.Errorf("%s has no %%key", filepath.Base(path))
	}
	return &refTarget{recs: d.Records(), sc: sc, file: file}, nil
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
func (env Env) resolver(cur *arec.Document) schema.Resolver {
	l := env.loader(cur)
	return func(file string) (*schema.Schema, map[string]bool, string, bool) {
		t, err := l.target(file)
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
