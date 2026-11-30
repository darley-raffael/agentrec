// Package cli implements the agentrec command line (built with Cobra).
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/darley-raffael/agentrec/internal/arec"
	"github.com/darley-raffael/agentrec/internal/importer"
	"github.com/darley-raffael/agentrec/internal/mcp"
	"github.com/darley-raffael/agentrec/internal/ops"
	"github.com/darley-raffael/agentrec/internal/query"
	"github.com/darley-raffael/agentrec/internal/store"
	"github.com/darley-raffael/agentrec/internal/upgrade"
)

// Version is set at build time with -ldflags "-X github.com/darley-raffael/agentrec/internal/cli.Version=..."
// (release binaries). For `go install ...@vX.Y.Z` it comes from the module
// version recorded in the binary.
var Version = moduleVersion("dev")

func moduleVersion(fallback string) string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return strings.TrimPrefix(bi.Main.Version, "v")
	}
	return fallback
}

const condHelp = `Conditions (-w, repeatable, combined with AND):
  'Status = pending'  'Status != done'  'Port > 1000'  'Port >= 1000'  'Due <= 2026-12-31'
  'Status in pending,doing'  'Status nin done'  (in/nin: comma-separated; \, = literal comma)
  'Tags has infra'    'Text ~ redis'    'Text word CI'  'Due missing'  'Due present'
  '@created >= 2026-11-01'  '@updated_by = agent:x'  (provenance)
'~' matches a substring and 'has' the whole value, both ignoring case; on list fields
every operator tests each item ('Tags ~ fís' finds física, 'Tags has física' only física).
Decimal fields accept a comma in single-value conditions ('Views > 72,5'); in/nin always
split on commas, so write 72.5 there.`

const writeHelp = `Writes need an actor: --actor, or the AGENTREC_ACTOR environment variable.
Writes wait up to 5s for the file lock (AGENTREC_LOCK_TIMEOUT, e.g. 30s, changes it).
In values, \n becomes a line break. For a list field, -s Tags=a,b gives two items, and so
does repeating the field (-s Tags=a -s Tags=b); for an item with a comma, use --json.
A decimal field accepts a comma: -s Views=72,6 is written 72.6.`

const rootLong = `agentrec stores structured data for AI agents in .arec files (plain text, one
record type per file, schema at the top) and exposes it through this CLI and an
MCP server. To convert a recfile, CSV or JSON, use 'agentrec import'.

Exit codes: 0 ok, 1 usage/validation error, 2 conflict or locked (retry), 3 internal error.`

// exitCode carries an exit status whose message was already printed.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit %d", int(e)) }

func userErr(format string, a ...any) error {
	return &ops.Error{Code: ops.CodeUser, Msg: fmt.Sprintf(format, a...)}
}

// fileArg requires exactly one FILE argument with a helpful message.
func fileArg(cmd *cobra.Command, args []string) error {
	switch {
	case len(args) == 0:
		return userErr("%s needs FILE as an argument (see agentrec %s --help)", cmd.Name(), cmd.Name())
	case len(args) > 1:
		return userErr("unexpected argument %q: %s takes a single FILE", args[1], cmd.Name())
	}
	return nil
}

type opts struct {
	typ, fields, sortBy, format, actor, jsonRec, groupBy, expand, nearest, per string
	limit, expect, width, maxWarnings                                          int
	inclExp, inclSup, upsert, expectSet, strict                                bool
	where, setRec, setF, appendF, unset, metrics                               []string
}

// addTypeFlag keeps -t/--type hidden only to explain that it is gone
// (formato-proprio D-8).
func addTypeFlag(c *cobra.Command, o *opts) {
	c.Flags().StringVarP(&o.typ, "type", "t", "", "")
	_ = c.Flags().MarkHidden("type")
}

func addWhereFlags(c *cobra.Command, o *opts) {
	c.Flags().StringArrayVarP(&o.where, "where", "w", nil, "condition 'FIELD OP VALUE' (repeatable)")
	c.Flags().BoolVar(&o.inclExp, "include-expired", false, "include expired records")
	c.Flags().BoolVar(&o.inclSup, "include-superseded", false, "include superseded records")
}

func addActorFlag(c *cobra.Command, o *opts) {
	c.Flags().StringVar(&o.actor, "actor", "", "who makes the change (default: $AGENTREC_ACTOR)")
}

// request converts parsed flags into an ops.Request.
func (o *opts) request() (ops.Request, error) {
	if o.typ != "" {
		return ops.Request{}, userErr("-t/--type no longer exists: each .arec file holds a single record type")
	}
	req := ops.Request{Sort: o.sortBy, Limit: o.limit, Format: o.format, Width: o.width,
		IncludeExpired: o.inclExp, IncludeSuperseded: o.inclSup}
	if o.expectSet { // any value given, negative included, goes to ops (which refuses negatives)
		e := o.expect
		req.Expect = &e
	}
	for _, w := range o.where {
		c, err := query.ParseCLI(w)
		if err != nil {
			return req, userErr("%s", err)
		}
		req.Where = append(req.Where, c)
	}
	req.Fields = splitFields(o.fields)
	req.GroupBy = splitFields(o.groupBy)
	req.Expand = splitFields(o.expand)
	req.Nearest = strings.TrimSpace(o.nearest)
	req.Per = splitFields(o.per)
	req.Metrics = o.metrics
	var err error
	if req.Set, err = assignments(o.setF); err != nil {
		return req, err
	}
	if req.Append, err = assignments(o.appendF); err != nil {
		return req, err
	}
	if o.jsonRec != "" && len(o.setRec) > 0 {
		return req, userErr("use --json OR -s/--set for the record, not both")
	}
	if o.jsonRec != "" {
		if err := json.Unmarshal([]byte(o.jsonRec), &req.Record); err != nil {
			return req, userErr("--json must be a JSON object: %v", err)
		}
	} else if req.Record, err = assignments(o.setRec); err != nil {
		return req, err
	}
	// --unset removes fields: in update it goes to Set; in upsert, which
	// writes a single record map, it goes to Record as null (D-7).
	dest, flag := &req.Set, "--set"
	if o.upsert {
		dest, flag = &req.Record, "-s/--json"
	}
	for _, u := range o.unset {
		if *dest == nil {
			*dest = map[string]any{}
		}
		if _, dup := (*dest)[u]; dup {
			return req, userErr("use %s OR --unset for field %s, not both", flag, u)
		}
		(*dest)[u] = nil
	}
	return req, nil
}

func splitFields(s string) []string {
	var out []string
	for f := range strings.SplitSeq(s, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func (o *opts) env(path string) ops.Env {
	actor := o.actor
	if actor == "" {
		actor = os.Getenv("AGENTREC_ACTOR")
	}
	return ops.Env{Actor: actor, Path: path, Load: store.Read}
}

func readCmd(use, short, long string, o *opts, fn func(*arec.Document, ops.Request, ops.Env) (string, error)) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short, Long: long, Args: fileArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			req, err := o.request()
			if err != nil {
				return err
			}
			d, err := store.Read(args[0])
			if err != nil {
				return err
			}
			out, err := fn(d, req, o.env(args[0]))
			if err != nil {
				return err
			}
			fmt.Fprint(cmd.OutOrStdout(), ensureNL(out))
			return nil
		},
	}
}

func writeCmd(use, short, long string, create bool, o *opts, fn func(*arec.Document, ops.Request, ops.Env) (string, error)) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short, Long: long, Args: fileArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			req, err := o.request()
			if err != nil {
				return err
			}
			env := o.env(args[0])
			out, err := store.Write(args[0], create, store.Options{}, func(d *arec.Document) (string, error) { return fn(d, req, env) })
			if err != nil {
				return err
			}
			fmt.Fprint(cmd.OutOrStdout(), ensureNL(out))
			return nil
		},
	}
}

// newRoot builds the command tree. A fresh tree per run keeps flag state
// isolated (Run may be called many times in one process).
func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "agentrec",
		Short:         "Structured storage and tools for AI agents (.arec files)",
		Long:          rootLong,
		Version:       Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetVersionTemplate("agentrec {{.Version}}\n")

	var o opts
	describe := readCmd("describe FILE", "Describe record types, fields and allowed values", "", &o,
		func(d *arec.Document, _ ops.Request, env ops.Env) (string, error) { return ops.Describe(d, env), nil })

	query := readCmd("query FILE", "List records matching conditions", condHelp, &o, ops.Query)
	addTypeFlag(query, &o)
	addWhereFlags(query, &o)
	query.Flags().StringVarP(&o.fields, "fields", "f", "", "comma-separated fields to show")
	query.Flags().StringVar(&o.sortBy, "sort", "", "sort field; -FIELD for descending")
	query.Flags().IntVar(&o.limit, "limit", 0, fmt.Sprintf("maximum records (default %d)", ops.DefaultLimit))
	query.Flags().StringVar(&o.format, "format", "", "recview (default), rec, json, table or md")
	query.Flags().IntVar(&o.width, "width", 40, "with --format table: max cell width in characters (0 = no limit)")
	query.Flags().StringVar(&o.expand, "expand", "", "comma-separated reference fields whose records are included")
	query.Flags().StringVar(&o.nearest, "nearest", "", "FIELD=VALUE: keep only the record closest to VALUE (number or date)")
	query.Flags().StringVar(&o.per, "per", "", "comma-separated fields: with --nearest, one record per group")

	count := readCmd("count FILE", "Count records matching conditions", condHelp, &o, ops.Count)
	addTypeFlag(count, &o)
	addWhereFlags(count, &o)

	aggregate := readCmd("aggregate FILE", "Compute count, sum, avg, min or max, optionally per group",
		"Metrics (-m, repeatable; default count): count, sum:FIELD, avg:FIELD, min:FIELD, max:FIELD.\n"+
			"--group-by A,B computes them per combination of values (a list field gives one group per item).\n"+
			"--sort takes a result column, e.g. --sort '-avg(Ficaram)'.\n\n"+condHelp, &o, ops.Aggregate)
	addTypeFlag(aggregate, &o)
	addWhereFlags(aggregate, &o)
	aggregate.Flags().StringVar(&o.groupBy, "group-by", "", "comma-separated fields to group by")
	aggregate.Flags().StringArrayVarP(&o.metrics, "metric", "m", nil, "count | sum:F | avg:F | min:F | max:F (repeatable)")
	aggregate.Flags().StringVar(&o.sortBy, "sort", "", "result column; -COLUMN for descending (default: group values)")
	aggregate.Flags().IntVar(&o.limit, "limit", 0, fmt.Sprintf("maximum groups (default %d)", ops.DefaultLimit))
	aggregate.Flags().StringVar(&o.format, "format", "", "recview (default), rec, json, table or md")
	aggregate.Flags().IntVar(&o.width, "width", 40, "with --format table: max cell width in characters (0 = no limit)")

	insert := writeCmd("insert FILE", "Insert a record", writeHelp, true, &o, ops.Insert)
	addTypeFlag(insert, &o)
	insert.Flags().StringArrayVarP(&o.setRec, "set", "s", nil, "FIELD=VALUE (repeatable)")
	insert.Flags().StringVar(&o.jsonRec, "json", "", "the record as a JSON object")
	addActorFlag(insert, &o)

	update := writeCmd("update FILE", "Change records matching conditions", condHelp+"\n\n"+writeHelp, false, &o, ops.Update)
	addTypeFlag(update, &o)
	addWhereFlags(update, &o)
	update.Flags().StringArrayVarP(&o.setF, "set", "s", nil, "FIELD=VALUE replaces the field (repeatable)")
	update.Flags().StringArrayVar(&o.appendF, "append", nil, "FIELD=VALUE adds to a list field (repeatable)")
	update.Flags().StringArrayVar(&o.unset, "unset", nil, "FIELD removes the field (repeatable)")
	update.Flags().IntVar(&o.expect, "expect", 0, "number of records that must change; otherwise nothing is written (exit 2)")
	update.PreRun = func(c *cobra.Command, _ []string) { o.expectSet = c.Flags().Changed("expect") }
	addActorFlag(update, &o)

	upsert := writeCmd("upsert FILE", "Insert a record, or change the one with the same key",
		"Finds the record by its %key. If it does not exist, creates it like insert; if it\n"+
			"exists, changes only the fields given (--unset removes one) and keeps the others.\n\n"+writeHelp,
		false, &o, ops.Upsert)
	upsert.PreRun = func(*cobra.Command, []string) { o.upsert = true }
	addTypeFlag(upsert, &o)
	upsert.Flags().StringArrayVarP(&o.setRec, "set", "s", nil, "FIELD=VALUE (repeatable; the key field is required)")
	upsert.Flags().StringVar(&o.jsonRec, "json", "", "the record as a JSON object (null removes a field)")
	upsert.Flags().StringArrayVar(&o.unset, "unset", nil, "FIELD removes the field (repeatable)")
	addActorFlag(upsert, &o)

	del := writeCmd("delete FILE", "Delete records matching conditions", condHelp, false, &o, ops.Delete)
	addTypeFlag(del, &o)
	addWhereFlags(del, &o)
	del.Flags().IntVar(&o.expect, "expect", 0, "number of records that must be deleted; otherwise nothing is deleted (exit 2)")
	del.PreRun = func(c *cobra.Command, _ []string) { o.expectSet = c.Flags().Changed("expect") }

	validate := &cobra.Command{
		Use: "validate FILE", Short: "Check the file against its schema", Args: fileArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			limit := o.maxWarnings // -1 (default): no limit
			if cmd.Flags().Changed("max-warnings") && limit < 0 {
				return userErr("--max-warnings needs a number >= 0")
			}
			if o.strict {
				if cmd.Flags().Changed("max-warnings") {
					return userErr("use --strict or --max-warnings, not both")
				}
				limit = 0
			}
			d, err := store.Read(args[0])
			if err != nil {
				return err
			}
			rep, nerr, nwarn := ops.ValidateCount(d, o.env(args[0]))
			fmt.Fprint(cmd.OutOrStdout(), rep)
			if nerr > 0 {
				return exitCode(ops.CodeUser)
			}
			if limit >= 0 && nwarn > limit {
				return userErr("%d warnings, more than the %d allowed", nwarn, limit)
			}
			return nil
		},
	}
	validate.Flags().BoolVar(&o.strict, "strict", false, "exit 1 on any warning (same as --max-warnings 0)")
	validate.Flags().IntVar(&o.maxWarnings, "max-warnings", -1, "exit 1 when there are more than N warnings (for pre-commit and CI)")

	mcpCmd := &cobra.Command{
		Use: "mcp FILE...", Short: "Run the MCP server on stdio for one or more files",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return userErr("mcp needs at least one FILE")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return mcp.Serve(cmd.Context(), args, Version)
		},
	}

	version := &cobra.Command{
		Use: "version", Short: "Print the version", Args: cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) { fmt.Fprintln(cmd.OutOrStdout(), "agentrec", Version) },
	}

	root.AddCommand(describe, query, count, aggregate, insert, update, upsert, del, validate, schemaCommand(), importCommand(), upgradeCommand(), mcpCmd, version)
	return root
}

// Run executes the CLI and returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	root := newRoot()
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	err := root.ExecuteContext(context.Background())
	if err == nil {
		return 0
	}
	var ec exitCode
	if errors.As(err, &ec) {
		return int(ec)
	}
	fmt.Fprintln(stderr, "agentrec:", err)
	var e *ops.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ops.CodeUser // flag and command errors reported by Cobra
}

// assignments turns FIELD=VALUE pairs into a map; a repeated field becomes a list.
func assignments(pairs []string) (map[string]any, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	m := map[string]any{}
	for _, p := range pairs {
		k, v, ok := strings.Cut(p, "=")
		if !ok || k == "" {
			return nil, userErr("%q: expected FIELD=VALUE", p)
		}
		v = strings.ReplaceAll(v, `\n`, "\n")
		switch cur := m[k].(type) {
		case nil:
			m[k] = v
		case string:
			m[k] = []string{cur, v}
		case []string:
			m[k] = append(cur, v)
		}
	}
	return m, nil
}

func ensureNL(s string) string {
	if strings.HasSuffix(s, "\n") {
		return s
	}
	return s + "\n"
}

// importCommand converts a recfile, CSV, JSON or JSONL into an .arec file
// (formato-proprio RN-36 to RN-39).
func importCommand() *cobra.Command {
	var typ, key, out, from string
	var schemaOnly bool
	c := &cobra.Command{
		Use:   "import SOURCE",
		Short: "Create an .arec file from a recfile, CSV, JSON or JSONL",
		Long: `Reads a recfile (.rec, agentrec 0.3 or GNU recutils), a CSV with a header, a JSON array
of objects or JSONL (one object per line; SOURCE "-" reads standard input, with --from) and
writes an .arec file.

From a recfile, the schema is converted (%type, %mandatory, %key, %sort, %doc and the
%agentrec_* descriptors) and provenance fields become @created/@updated; what has no
equivalent is listed as a warning. A recfile with several types needs --type.

From CSV and JSON, types (int, decimal, bool, date, datetime, enum), required fields and
lists are deduced from the data; --type names the record type (default: the file name).
Review the schema before using the file. Without -o, the result goes to standard output.`,
		Args: fileArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			if out != "" && !strings.EqualFold(filepath.Ext(out), ".arec") {
				return userErr("-o must name an .arec file, got %q", out)
			}
			var in io.Reader = cmd.InOrStdin()
			if args[0] != "-" {
				f, err := os.Open(args[0])
				if err != nil {
					return userErr("%v", err)
				}
				defer f.Close()
				in = f
			}
			text, warnings, err := importer.Run(in, importer.Options{Type: typ, Key: key, From: from, Source: args[0], Output: out, SchemaOnly: schemaOnly, Now: time.Now()})
			if err != nil {
				return userErr("%v", err)
			}
			for _, w := range warnings {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning:", w)
			}
			if out == "" {
				fmt.Fprint(cmd.OutOrStdout(), text)
				return nil
			}
			f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if err != nil {
				if os.IsExist(err) {
					return userErr("%s already exists; choose another name (import never overwrites)", out)
				}
				return userErr("%v", err)
			}
			if _, err := f.WriteString(text); err != nil {
				f.Close()
				return userErr("%v", err)
			}
			if err := f.Close(); err != nil {
				return userErr("%v", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", out)
			return nil
		},
	}
	c.Flags().StringVarP(&typ, "type", "t", "", "CSV/JSON: name of the record type (default: the file name); recfile: the type to import")
	c.Flags().StringVar(&key, "key", "", "CSV/JSON: field to use as %key (must be present and unique)")
	c.Flags().StringVarP(&out, "output", "o", "", "write to this file (never overwrites) instead of standard output")
	c.Flags().StringVar(&from, "from", "", "rec, csv, json or jsonl (default: by the file suffix)")
	c.Flags().BoolVar(&schemaOnly, "schema-only", false, "write only the deduced schema")
	return c
}

// upgradeCommand replaces this executable with a GitHub release
// (import-e-upgrade RN-7 to RN-10).
func upgradeCommand() *cobra.Command {
	var check, force bool
	var version string
	c := &cobra.Command{
		Use:   "upgrade",
		Short: "Update agentrec to the latest release",
		Long: `Downloads the latest release for this system from GitHub, checks its SHA-256
against the release checksums and replaces this executable. --check only reports.
It works with MCP clients open, but 'agentrec mcp' servers already running keep the
old version until their client is restarted.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			err := upgrade.Run(upgrade.Options{Current: Version, Version: version, Check: check, Force: force, Out: cmd.OutOrStdout()})
			if err != nil {
				return userErr("%v", err)
			}
			return nil
		},
	}
	c.Flags().BoolVar(&check, "check", false, "only report whether a newer release exists")
	c.Flags().StringVar(&version, "version", "", "install this version instead of the latest (e.g. 0.2.0)")
	c.Flags().BoolVar(&force, "force", false, "replace a development build, or reinstall the same version")
	return c
}
