// Package mcp exposes the agentrec operations as MCP tools over stdio.
package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/ops"
	"github.com/darley-raffael/agentrec/internal/query"
	"github.com/darley-raffael/agentrec/internal/store"
)

const instructions = `agentrec gives you structured data stored in .arec files. Do not read or edit the file directly: use these tools.
Start with describe to learn the record types, fields and allowed values.
Use count for "how many" questions and query with conditions to find records; do not count or filter rows yourself.
Writes are validated against the schema; if a write is rejected nothing is changed and the error says how to fix it.
To create a file or change its schema (fields, types, docs, %sort, derived fields), use the schema tool; never edit the header by hand.`

// Inputs. Optional fields use omitempty so the inferred JSON schema does not
// mark them as required. Descriptions are short on purpose: tool schemas are
// sent to the model on every turn.

type describeIn struct {
	File string `json:"file,omitempty" jsonschema:"data file (when several)"`
}

type queryIn struct {
	File    string       `json:"file,omitempty" jsonschema:"data file (when several)"`
	Where   []query.Cond `json:"where,omitempty" jsonschema:"conditions, ANDed"`
	Fields  []string     `json:"fields,omitempty" jsonschema:"fields to return"`
	Sort    string       `json:"sort,omitempty" jsonschema:"sort field; -field for descending. Default: the %sort of the type, else file order (see describe)"`
	Limit   int          `json:"limit,omitempty" jsonschema:"max records (default 100)"`
	Include []string     `json:"include,omitempty"`
	Format  string       `json:"format,omitempty" jsonschema:"recview (default), rec, json, table or md (table and md are for people)"`
	Expand  []string     `json:"expand,omitempty" jsonschema:"reference fields whose records are included (json: objects in place)"`
	Nearest string       `json:"nearest,omitempty" jsonschema:"keep only the record whose field is closest to a value, written FIELD=VALUE, e.g. Idade=24 (number or date field)"`
	Per     []string     `json:"per,omitempty" jsonschema:"with nearest: one record per combination of these fields"`
}

type aggregateIn struct {
	File    string       `json:"file,omitempty" jsonschema:"data file (when several)"`
	Where   []query.Cond `json:"where,omitempty" jsonschema:"conditions, ANDed"`
	Include []string     `json:"include,omitempty"`
	GroupBy []string     `json:"group_by,omitempty" jsonschema:"fields to group by (a list field gives one group per item)"`
	Metrics []string     `json:"metrics,omitempty" jsonschema:"count | sum:FIELD | avg:FIELD | min:FIELD | max:FIELD (default count)"`
	Sort    string       `json:"sort,omitempty" jsonschema:"result column, e.g. -avg(Views); default: group values"`
	Limit   int          `json:"limit,omitempty" jsonschema:"max groups (default 100)"`
	Format  string       `json:"format,omitempty" jsonschema:"recview (default), rec, json, table or md (table and md are for people)"`
}

type countIn struct {
	File    string       `json:"file,omitempty" jsonschema:"data file (when several)"`
	Where   []query.Cond `json:"where,omitempty" jsonschema:"conditions, ANDed"`
	Include []string     `json:"include,omitempty"`
}

type insertIn struct {
	File   string         `json:"file,omitempty" jsonschema:"data file (when several)"`
	Record map[string]any `json:"record" jsonschema:"field: value; arrays for list fields"`
	Actor  string         `json:"actor,omitempty" jsonschema:"who changes (default: client name)"`
}

type upsertIn struct {
	File   string         `json:"file,omitempty" jsonschema:"data file (when several)"`
	Record map[string]any `json:"record" jsonschema:"key field plus the fields to write; null removes a field; arrays for list fields"`
	Actor  string         `json:"actor,omitempty" jsonschema:"who changes (default: client name)"`
}

type updateIn struct {
	File    string         `json:"file,omitempty" jsonschema:"data file (when several)"`
	Where   []query.Cond   `json:"where" jsonschema:"conditions, ANDed"`
	Set     map[string]any `json:"set,omitempty" jsonschema:"field: new value (null removes)"`
	Append  map[string]any `json:"append,omitempty" jsonschema:"field: values to add to a list"`
	Include []string       `json:"include,omitempty"`
	Actor   string         `json:"actor,omitempty" jsonschema:"who changes (default: client name)"`
	Expect  *int           `json:"expect,omitempty" jsonschema:"number of records that must change; otherwise nothing is written (conflict)"`
}

type deleteIn struct {
	File    string       `json:"file,omitempty" jsonschema:"data file (when several)"`
	Where   []query.Cond `json:"where" jsonschema:"conditions, ANDed"`
	Include []string     `json:"include,omitempty"`
	Expect  *int         `json:"expect,omitempty" jsonschema:"number of records that must be deleted; otherwise nothing is deleted (conflict)"`
}

type schemaIn struct {
	File     string            `json:"file,omitempty" jsonschema:"data file (when several)"`
	Op       string            `json:"op" jsonschema:"the schema operation"`
	Field    string            `json:"field,omitempty" jsonschema:"the field (add-field: or spec.name)"`
	To       string            `json:"to,omitempty" jsonschema:"rename-field: new name"`
	Type     string            `json:"type,omitempty" jsonschema:"set-type: new type; derive: type of a field not declared yet"`
	Spec     *ops.FieldSpec    `json:"spec,omitempty" jsonschema:"add-field: the field; set-type: values/record/file/broken/auto for the new type"`
	After    string            `json:"after,omitempty" jsonschema:"add-field: declare right after this field"`
	Default  any               `json:"default,omitempty" jsonschema:"add-field: value for the records without the field"`
	Docs     map[string]string `json:"docs,omitempty" jsonschema:"set-doc: target (field, field.value of an enum, or %type) to text; empty text removes"`
	Sort     []string          `json:"sort,omitempty" jsonschema:"set-sort, init: fields, -field for descending; empty removes %sort"`
	Source   string            `json:"source,omitempty" jsonschema:"derive: source field"`
	Regex    string            `json:"regex,omitempty" jsonschema:"derive: regex; the first group is the value"`
	TypeName string            `json:"type_name,omitempty" jsonschema:"init: record type name (default: file name)"`
	Doc      string            `json:"doc,omitempty" jsonschema:"init: documentation of the type"`
	Key      string            `json:"key,omitempty" jsonschema:"init: key field"`
	Fields   []ops.FieldSpec   `json:"fields,omitempty" jsonschema:"init: the fields"`
	DryRun   bool              `json:"dry_run,omitempty" jsonschema:"check and show the result without writing"`
}

const schemaDesc = `Create the file or change its schema; all or nothing, only the changed directives are rewritten, provenance is kept. Parameters per op:
init: type_name, doc, key, sort, fields (the file must not exist)
add-field: spec {name, type, required, unique, doc, values, record, file, broken, derive, role, auto}, after, default
drop-field: field (removed from the schema and every record)
rename-field: field, to
set-type: field, type, spec (properties the new type needs)
set-doc: docs
set-sort: sort
derive: field, source, regex, type (stored values must equal the computed ones; they are removed)`

// fieldSpecSchema lets values items be "value" or {value, doc}, and record
// and file be a text or an array (ops.EnumSpec, ops.StringList).
func fieldSpecSchema(sc *jsonschema.Schema) {
	if sc == nil {
		return
	}
	if v := sc.Properties["values"]; v != nil {
		v.Type, v.Types = "array", nil
		if v.Items != nil {
			v.Items.Type, v.Items.Types = "", []string{"string", "object"}
		}
	}
	for _, k := range []string{"record", "file"} {
		if p := sc.Properties[k]; p != nil {
			p.Type, p.Types = "", []string{"string", "array"}
			p.Items = &jsonschema.Schema{Type: "string"}
		}
	}
}

// inputSchema infers the schema of T, restricts condition operators to an
// enum and drops the file parameter when only one file is served.
func inputSchema[T any](single bool) *jsonschema.Schema {
	sc, err := jsonschema.For[T](nil)
	if err != nil {
		panic(err)
	}
	if single {
		delete(sc.Properties, "file")
	}
	for name, p := range sc.Properties {
		if slices.Contains(p.Types, "array") { // []T is inferred as ["null","array"]; models only need "array"
			p.Type, p.Types = "array", nil
		} // *int stays ["null","integer"]: models sometimes send null for optional parameters
		switch name {
		case "op":
			p.Enum = make([]any, len(ops.SchemaOps))
			for i, o := range ops.SchemaOps {
				p.Enum[i] = o
			}
		case "spec":
			fieldSpecSchema(p)
		case "fields":
			fieldSpecSchema(p.Items)
		}
		if name == "include" && p.Items != nil {
			p.Items.Enum = []any{"expired", "superseded"}
		}
		if name == "where" && p.Items != nil {
			p.Items.AdditionalProperties = nil
			scalar := []string{"string", "number", "boolean"}
			p.Items.Properties["value"] = &jsonschema.Schema{
				Types: append(scalar, "array"),
				Items: &jsonschema.Schema{Types: scalar},
			}
			if op := p.Items.Properties["op"]; op != nil {
				op.Enum = make([]any, len(query.Ops))
				for i, o := range query.Ops {
					op.Enum[i] = o
				}
			}
		}
	}
	return sc
}

func includes(list []string) (expired, superseded bool) {
	for _, x := range list {
		expired = expired || x == "expired"
		superseded = superseded || x == "superseded"
	}
	return
}

type server struct {
	files   []string
	version string
	bin     *binWatch
}

func (s *server) file(name string) (string, error) {
	if name == "" {
		if len(s.files) == 1 {
			return s.files[0], nil
		}
		return "", fmt.Errorf("pass file (one of: %s)", strings.Join(s.files, ", "))
	}
	var byBase []string
	for _, f := range s.files {
		if f == name {
			return f, nil
		}
		if filepath.Base(f) == name {
			byBase = append(byBase, f)
		}
	}
	switch len(byBase) {
	case 1:
		return byBase[0], nil
	case 0:
		return "", fmt.Errorf("unknown file %q; files: %s", name, strings.Join(s.files, ", "))
	}
	return "", fmt.Errorf("file name %q is ambiguous; use the full path: %s", name, strings.Join(byBase, ", "))
}

func actorOf(req *sdk.CallToolRequest, explicit string) string {
	if explicit != "" {
		return explicit
	}
	if a := os.Getenv("AGENTREC_ACTOR"); a != "" {
		return a
	}
	if req != nil && req.Session != nil {
		if p := req.Session.InitializeParams(); p != nil && p.ClientInfo != nil && p.ClientInfo.Name != "" {
			return "mcp:" + strings.Join(strings.Fields(p.ClientInfo.Name), "_") // actors have no spaces
		}
	}
	return ""
}

// result turns an operation's output into a tool result, with a note when
// the executable on disk is newer than this server (#17).
func (s *server) result(out string, err error) (*sdk.CallToolResult, any, error) {
	isErr := err != nil
	if isErr {
		out = "error: " + err.Error()
	}
	if n := s.bin.note(); n != "" {
		out = strings.TrimRight(out, "\n") + "\n" + n + "\n"
	}
	return &sdk.CallToolResult{IsError: isErr, Content: []sdk.Content{&sdk.TextContent{Text: out}}}, nil, nil
}

func (s *server) read(name string, fn func(*arec.Document, ops.Env) (string, error)) (string, error) {
	path, err := s.file(name)
	if err != nil {
		return "", err
	}
	d, err := store.Read(path) // re-read on every call (RN-27)
	if err != nil {
		return "", err
	}
	return fn(d, ops.Env{Path: path, Load: store.Read})
}

func (s *server) write(name string, create bool, actor string, fn func(*arec.Document, ops.Env) (string, error)) (string, error) {
	path, err := s.file(name)
	if err != nil {
		return "", err
	}
	env := ops.Env{Actor: actor, Path: path, Load: store.Read}
	return store.Write(path, create, store.Options{}, func(d *arec.Document) (string, error) { return fn(d, env) })
}

// NewServer builds the MCP server for the given files.
func NewServer(files []string, version string) *sdk.Server {
	s := &server{files: files, version: version, bin: newBinWatch(version)}
	single := len(files) == 1
	srv := sdk.NewServer(&sdk.Implementation{Name: "agentrec", Version: version}, &sdk.ServerOptions{Instructions: instructions})

	sdk.AddTool(srv, &sdk.Tool{Name: "describe", InputSchema: inputSchema[describeIn](single), Description: "Schema of the data: types, fields, required fields, allowed values, and the server version. Call it first."},
		func(ctx context.Context, req *sdk.CallToolRequest, in describeIn) (*sdk.CallToolResult, any, error) {
			return s.result(s.read(in.File, func(d *arec.Document, env ops.Env) (string, error) {
				return ops.Describe(d, env) + "server: agentrec " + s.version + "\n", nil
			}))
		})
	sdk.AddTool(srv, &sdk.Tool{Name: "query", InputSchema: inputSchema[queryIn](single), Description: "List records matching where. Output: Type[shown/total]{f1|f2...}, then one row per record; '|' separates fields, ';' list values, empty = missing. expand adds the records that reference fields point to."},
		func(ctx context.Context, req *sdk.CallToolRequest, in queryIn) (*sdk.CallToolResult, any, error) {
			exp, sup := includes(in.Include)
			r := ops.Request{Where: in.Where, Fields: in.Fields, Sort: in.Sort, Limit: in.Limit,
				IncludeExpired: exp, IncludeSuperseded: sup, Format: in.Format, Expand: in.Expand, Nearest: in.Nearest, Per: in.Per}
			r.Width = 40 // format table: same default as the CLI
			return s.result(s.read(in.File, func(d *arec.Document, env ops.Env) (string, error) { return ops.Query(d, r, env) }))
		})
	sdk.AddTool(srv, &sdk.Tool{Name: "count", InputSchema: inputSchema[countIn](single), Description: "Count records matching where. Use it for every 'how many' question."},
		func(ctx context.Context, req *sdk.CallToolRequest, in countIn) (*sdk.CallToolResult, any, error) {
			exp, sup := includes(in.Include)
			r := ops.Request{Where: in.Where, IncludeExpired: exp, IncludeSuperseded: sup}
			return s.result(s.read(in.File, func(d *arec.Document, env ops.Env) (string, error) { return ops.Count(d, r, env) }))
		})
	sdk.AddTool(srv, &sdk.Tool{Name: "aggregate", InputSchema: inputSchema[aggregateIn](single), Description: "Compute count, sum, avg, min or max over records matching where, optionally per group (group_by). Use it for totals, averages and comparisons between groups instead of adding values yourself."},
		func(ctx context.Context, req *sdk.CallToolRequest, in aggregateIn) (*sdk.CallToolResult, any, error) {
			exp, sup := includes(in.Include)
			r := ops.Request{Where: in.Where, IncludeExpired: exp, IncludeSuperseded: sup,
				GroupBy: in.GroupBy, Metrics: in.Metrics, Sort: in.Sort, Limit: in.Limit, Format: in.Format}
			r.Width = 40
			return s.result(s.read(in.File, func(d *arec.Document, env ops.Env) (string, error) { return ops.Aggregate(d, r, env) }))
		})
	sdk.AddTool(srv, &sdk.Tool{Name: "insert", InputSchema: inputSchema[insertIn](single), Description: "Insert one record. Values are validated; provenance is automatic."},
		func(ctx context.Context, req *sdk.CallToolRequest, in insertIn) (*sdk.CallToolResult, any, error) {
			r := ops.Request{Record: in.Record}
			return s.result(s.write(in.File, true, actorOf(req, in.Actor), func(d *arec.Document, env ops.Env) (string, error) { return ops.Insert(d, r, env) }))
		})
	sdk.AddTool(srv, &sdk.Tool{Name: "upsert", InputSchema: inputSchema[upsertIn](single), Description: "Write one record by its key: creates it if the key does not exist, otherwise changes only the fields sent (null removes a field) and keeps the others. Needs %key; the key is required in record."},
		func(ctx context.Context, req *sdk.CallToolRequest, in upsertIn) (*sdk.CallToolResult, any, error) {
			r := ops.Request{Record: in.Record}
			return s.result(s.write(in.File, false, actorOf(req, in.Actor), func(d *arec.Document, env ops.Env) (string, error) { return ops.Upsert(d, r, env) }))
		})
	sdk.AddTool(srv, &sdk.Tool{Name: "update", InputSchema: inputSchema[updateIn](single), Description: "Change records matching where. set replaces values (null removes the field); append adds to a list field (creating it). Never set and append the same field."},
		func(ctx context.Context, req *sdk.CallToolRequest, in updateIn) (*sdk.CallToolResult, any, error) {
			exp, sup := includes(in.Include)
			r := ops.Request{Where: in.Where, Set: in.Set, Append: in.Append, Expect: in.Expect,
				IncludeExpired: exp, IncludeSuperseded: sup}
			return s.result(s.write(in.File, false, actorOf(req, in.Actor), func(d *arec.Document, env ops.Env) (string, error) { return ops.Update(d, r, env) }))
		})
	sdk.AddTool(srv, &sdk.Tool{Name: "delete", InputSchema: inputSchema[deleteIn](single), Description: "Delete records matching where."},
		func(ctx context.Context, req *sdk.CallToolRequest, in deleteIn) (*sdk.CallToolResult, any, error) {
			exp, sup := includes(in.Include)
			r := ops.Request{Where: in.Where, IncludeExpired: exp, IncludeSuperseded: sup, Expect: in.Expect}
			return s.result(s.write(in.File, false, "", func(d *arec.Document, env ops.Env) (string, error) { return ops.Delete(d, r, env) }))
		})
	sdk.AddTool(srv, &sdk.Tool{Name: "validate", InputSchema: inputSchema[describeIn](single), Description: "Check the file against its schema; lists problems with line numbers."},
		func(ctx context.Context, req *sdk.CallToolRequest, in describeIn) (*sdk.CallToolResult, any, error) {
			return s.result(s.read(in.File, func(d *arec.Document, env ops.Env) (string, error) { rep, _ := ops.Validate(d, env); return rep, nil }))
		})
	sdk.AddTool(srv, &sdk.Tool{Name: "schema", InputSchema: inputSchema[schemaIn](single), Description: schemaDesc},
		func(ctx context.Context, req *sdk.CallToolRequest, in schemaIn) (*sdk.CallToolResult, any, error) {
			r := ops.SchemaRequest{Op: in.Op, DryRun: in.DryRun, Field: in.Field, To: in.To, Type: in.Type, Spec: in.Spec,
				After: in.After, Default: in.Default, Sort: in.Sort, Source: in.Source, Regex: in.Regex,
				TypeName: in.TypeName, Doc: in.Doc, Key: in.Key, Fields: in.Fields}
			keys := make([]string, 0, len(in.Docs))
			for k := range in.Docs {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			for _, k := range keys {
				r.Docs = append(r.Docs, ops.DocSet{Target: k, Text: in.Docs[k]})
			}
			path, err := s.file(in.File)
			if err != nil {
				return s.result("", err)
			}
			opts := store.Options{DryRun: in.DryRun, CreateOnly: in.Op == "init"}
			env := ops.Env{Path: path, Load: store.Read}
			return s.result(store.Write(path, false, opts, func(d *arec.Document) (string, error) { return ops.Schema(d, r, env) }))
		})
	return srv
}

// Serve runs the MCP server on stdio until the client disconnects.
func Serve(ctx context.Context, files []string, version string) error {
	for _, f := range files {
		if _, err := os.Stat(filepath.Dir(f)); err != nil {
			return &ops.Error{Code: ops.CodeUser, Msg: fmt.Sprintf("directory of %s does not exist", f)}
		}
	}
	return NewServer(files, version).Run(ctx, &sdk.StdioTransport{})
}
