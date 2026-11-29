package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/ops"
	"github.com/darley-raffael/agentrec/internal/store"
)

const schemaLong = `Create a file with its schema, or change the schema without editing the header
by hand (esquema-por-comando). Every operation is all or nothing: if the result has a
new validation error, nothing is written. Only the changed directives are rewritten;
comments and the rest of the header stay as they are. Provenance (@created/@updated)
is not changed and no actor is needed. --dry-run shows the result without writing.`

// schemaArgs requires the positional arguments of a schema operation.
func schemaArgs(names ...string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		switch {
		case len(args) < len(names):
			return userErr("schema %s needs %s (see agentrec schema %s --help)", cmd.Name(), strings.Join(names[len(args):], " "), cmd.Name())
		case len(args) > len(names) && cmd.Name() != "set-doc" && cmd.Name() != "set-sort":
			return userErr("unexpected argument %q: schema %s takes %s", args[len(names)], cmd.Name(), strings.Join(names, " "))
		}
		return nil
	}
}

// fieldFlags are the flags that build a FieldSpec (add-field, set-type).
type fieldFlags struct {
	typ, doc, broken, role string
	required, unique, auto bool
	values, record, file   []string
}

func (f *fieldFlags) add(c *cobra.Command, full bool) {
	c.Flags().StringArrayVar(&f.values, "values", nil, "enum values: a,b,c, or one 'value:doc' per flag (the doc may hold commas)")
	c.Flags().StringArrayVar(&f.record, "record", nil, "ref: .arec file whose keys the values point to (repeatable)")
	c.Flags().StringArrayVar(&f.file, "file", nil, "ref: file pattern with {} for the value, e.g. notes/{}.md (repeatable)")
	c.Flags().StringVar(&f.broken, "broken", "", "ref: warn makes a broken reference a warning")
	c.Flags().BoolVar(&f.auto, "auto", false, "insert generates the value (int, uuid, date, datetime)")
	if !full {
		return
	}
	c.Flags().StringVar(&f.typ, "type", "", "type, as in %field: line, int, enum, 'list ref'...")
	c.Flags().BoolVar(&f.required, "required", false, "the field is required")
	c.Flags().BoolVar(&f.unique, "unique", false, "values do not repeat between records")
	c.Flags().StringVar(&f.doc, "doc", "", "documentation of the field")
	c.Flags().StringVar(&f.role, "role", "", "expires (datetime) or supersedes (ref)")
}

func (f *fieldFlags) spec(name string) *ops.FieldSpec {
	s := &ops.FieldSpec{Name: name, Type: f.typ, Required: f.required, Unique: f.unique,
		Doc: unescape(f.doc), Record: f.record, File: f.file, Broken: f.broken, Role: f.role, Auto: f.auto}
	for _, v := range f.values {
		if strings.Contains(v, ":") { // one documented value: its doc may hold commas
			s.Values = append(s.Values, ops.ParseEnumSpec(v))
			continue
		}
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				s.Values = append(s.Values, ops.ParseEnumSpec(p))
			}
		}
	}
	return s
}

func unescape(s string) string { return strings.ReplaceAll(s, `\n`, "\n") }

func schemaCommand() *cobra.Command {
	var dry bool
	root := &cobra.Command{Use: "schema", Short: "Create a file with its schema, or change the schema", Long: schemaLong}
	root.PersistentFlags().BoolVar(&dry, "dry-run", false, "show the result without writing")

	run := func(cmd *cobra.Command, path string, req ops.SchemaRequest, opts store.Options) error {
		req.DryRun, opts.DryRun = dry, dry
		env := ops.Env{Path: path, Load: store.Read}
		out, err := store.Write(path, false, opts, func(d *arec.Document) (string, error) { return ops.Schema(d, req, env) })
		if err != nil {
			return err
		}
		fmt.Fprint(cmd.OutOrStdout(), ensureNL(out))
		return nil
	}

	// init
	var initFields, initSort []string
	var initType, initDoc, initKey, initJSON string
	initC := &cobra.Command{
		Use: "init FILE", Short: "Create an .arec file with its schema",
		Long: "Creates FILE (it must not exist) with %agentrec, %type, %key, %sort and the fields.\n" +
			"--field takes a %field line: 'status enum required'. Fields with properties (values,\n" +
			"record, file, doc...) go in --json, the whole schema:\n" +
			`  {"type": "Tarefa", "doc": "...", "key": "id", "sort": ["-data"], "fields": [` + "\n" +
			`    {"name": "id", "type": "int", "auto": true},` + "\n" +
			`    {"name": "status", "type": "enum", "required": true, "values": ["aberta", {"value": "feita", "doc": "..."}]},` + "\n" +
			`    {"name": "dono", "type": "ref", "record": "pessoas.arec"}]}`,
		Args: schemaArgs("FILE"),
		RunE: func(cmd *cobra.Command, args []string) error {
			req := ops.SchemaRequest{Op: "init", TypeName: initType, Doc: unescape(initDoc), Key: initKey}
			for _, s := range initSort {
				req.Sort = append(req.Sort, strings.Split(s, ",")...)
			}
			for _, f := range initFields {
				spec, err := ops.ParseFieldLine(f)
				if err != nil {
					return err
				}
				req.Fields = append(req.Fields, spec)
			}
			if initJSON != "" {
				if cmd.Flags().Changed("type") || initDoc != "" || initKey != "" || len(initSort) > 0 || len(initFields) > 0 {
					return userErr("use --json OR the other schema flags, not both")
				}
				var j struct {
					Type   string          `json:"type"`
					Doc    string          `json:"doc"`
					Key    string          `json:"key"`
					Sort   ops.StringList  `json:"sort"`
					Fields []ops.FieldSpec `json:"fields"`
				}
				dec := json.NewDecoder(strings.NewReader(initJSON))
				dec.DisallowUnknownFields()
				if err := dec.Decode(&j); err != nil {
					return userErr("--json: %v", err)
				}
				req = ops.SchemaRequest{Op: "init", TypeName: j.Type, Doc: j.Doc, Key: j.Key, Sort: j.Sort, Fields: j.Fields}
			}
			return run(cmd, args[0], req, store.Options{CreateOnly: true})
		},
	}
	initC.Flags().StringVar(&initType, "type", "", "record type name (default: the file name)")
	initC.Flags().StringVar(&initDoc, "doc", "", "documentation of the type")
	initC.Flags().StringVar(&initKey, "key", "", "key field (declared as line when not in --field)")
	initC.Flags().StringArrayVar(&initSort, "sort", nil, "default order: FIELD or -FIELD (comma-separated or repeated)")
	initC.Flags().StringArrayVar(&initFields, "field", nil, "a field as in %field: 'name type [required] [unique]' (repeatable)")
	initC.Flags().StringVar(&initJSON, "json", "", "the whole schema as a JSON object (see above)")

	// add-field
	var af fieldFlags
	var afAfter, afDefault, afJSON string
	addC := &cobra.Command{
		Use: "add-field FILE NAME", Short: "Declare a field",
		Long: "Declares NAME after the last %field (or after --after FIELD). --default fills the\n" +
			"records that do not have the field, as an update would. The field can also come\n" +
			`whole in --json: {"name": "status", "type": "enum", "values": ["a", {"value": "b", "doc": "..."}]}.`,
		Args: func(cmd *cobra.Command, args []string) error {
			if afJSON != "" && len(args) == 1 { // the name is in the JSON
				return nil
			}
			return schemaArgs("FILE", "NAME")(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			req := ops.SchemaRequest{Op: "add-field", After: afAfter}
			if cmd.Flags().Changed("default") {
				req.Default = unescape(afDefault)
			}
			if afJSON != "" {
				var spec ops.FieldSpec
				dec := json.NewDecoder(strings.NewReader(afJSON))
				dec.DisallowUnknownFields()
				if err := dec.Decode(&spec); err != nil {
					return userErr("--json: %v", err)
				}
				if len(args) > 1 && spec.Name == "" {
					spec.Name = args[1]
				}
				req.Spec = &spec
			} else {
				if af.typ == "" {
					return userErr("add-field needs --type (e.g. --type line)")
				}
				req.Spec = af.spec(args[1])
			}
			return run(cmd, args[0], req, store.Options{})
		},
	}
	af.add(addC, true)
	addC.Flags().StringVar(&afAfter, "after", "", "declare it right after this field")
	addC.Flags().StringVar(&afDefault, "default", "", "value for the records that do not have the field")
	addC.Flags().StringVar(&afJSON, "json", "", "the field as a JSON object")

	dropC := &cobra.Command{
		Use: "drop-field FILE NAME", Short: "Remove a field from the schema and from every record",
		Long: "Removes the declaration, the field in every record and the field in %sort. The key\n" +
			"and the source of a derived field cannot be dropped.",
		Args: schemaArgs("FILE", "NAME"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, args[0], ops.SchemaRequest{Op: "drop-field", Field: args[1]}, store.Options{})
		},
	}

	renameC := &cobra.Command{
		Use: "rename-field FILE FROM TO", Short: "Rename a field in the schema and in every record",
		Long: "Renames the field in its declaration, %key, %sort, the source of derive: properties\n" +
			"and every record. Other files and comments are not changed.",
		Args: schemaArgs("FILE", "FROM", "TO"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, args[0], ops.SchemaRequest{Op: "rename-field", Field: args[1], To: args[2]}, store.Options{})
		},
	}

	var st fieldFlags
	setTypeC := &cobra.Command{
		Use: "set-type FILE NAME TYPE", Short: "Change the type of a field",
		Long: "Changes the type, keeping required and unique. Stored values are not converted: each\n" +
			"must be valid in the new type. Properties that do not apply to the new type are\n" +
			"removed (and listed); give the ones it needs with --values, --record, --file.\n" +
			"From a value to a list, each value becomes a one-item list; back, a record with\n" +
			"more than one item is refused.",
		Args: schemaArgs("FILE", "NAME", "TYPE"),
		RunE: func(cmd *cobra.Command, args []string) error {
			req := ops.SchemaRequest{Op: "set-type", Field: args[1], Type: args[2]}
			if len(st.values)+len(st.record)+len(st.file) > 0 || st.broken != "" || st.auto {
				req.Spec = st.spec(args[1])
			}
			return run(cmd, args[0], req, store.Options{})
		},
	}
	st.add(setTypeC, false)

	setDocC := &cobra.Command{
		Use: "set-doc FILE TARGET=TEXT...", Short: "Document fields, enum values or the type",
		Long: "TARGET is a field, field.value (a value of an enum) or %type. An empty TEXT removes\n" +
			`the documentation; \n in TEXT is a line break. Several targets go in one operation.`,
		Args: schemaArgs("FILE", "TARGET=TEXT"),
		RunE: func(cmd *cobra.Command, args []string) error {
			req := ops.SchemaRequest{Op: "set-doc"}
			for _, a := range args[1:] {
				k, v, ok := strings.Cut(a, "=")
				if !ok || k == "" {
					return userErr("%q: expected TARGET=TEXT", a)
				}
				req.Docs = append(req.Docs, ops.DocSet{Target: k, Text: unescape(v)})
			}
			return run(cmd, args[0], req, store.Options{})
		},
	}

	setSortC := &cobra.Command{
		Use: "set-sort FILE [FIELD|-FIELD]...", Short: "Set the default order (%sort)",
		Long: "Replaces %sort; without fields, removes it. Put -- before a descending field so it\n" +
			"is not read as a flag: agentrec schema set-sort f.arec -- -data chave",
		Args: schemaArgs("FILE"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, args[0], ops.SchemaRequest{Op: "set-sort", Sort: args[1:]}, store.Options{})
		},
	}

	var dvType string
	deriveC := &cobra.Command{
		Use: "derive FILE NAME SOURCE REGEX", Short: "Make a field computed from another one",
		Long: "Writes 'derive: SOURCE REGEX' in the declaration, removes required and removes the\n" +
			"field from every record. Each stored value must equal the computed one (compared by\n" +
			"type); otherwise nothing is written and the records are listed. A field not declared\n" +
			"needs --type.",
		Args: schemaArgs("FILE", "NAME", "SOURCE", "REGEX"),
		RunE: func(cmd *cobra.Command, args []string) error {
			req := ops.SchemaRequest{Op: "derive", Field: args[1], Source: args[2], Regex: args[3], Type: dvType}
			return run(cmd, args[0], req, store.Options{})
		},
	}
	deriveC.Flags().StringVar(&dvType, "type", "", "type of a field that is not declared yet")

	root.AddCommand(initC, addC, dropC, renameC, setTypeC, setDocC, setSortC, deriveC)
	return root
}
