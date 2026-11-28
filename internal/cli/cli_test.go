package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

var bin string

func TestMain(m *testing.M) {
	// AGENTREC_BIN runs the end-to-end tests against a prebuilt binary
	// (e.g. a release artifact) instead of building one.
	if b := os.Getenv("AGENTREC_BIN"); b != "" {
		bin = b
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "agentrec-bin")
	if err != nil {
		panic(err)
	}
	bin = filepath.Join(dir, "agentrec")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/agentrec").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type res struct {
	out, err string
	code     int
}

func run(t *testing.T, env []string, args ...string) res {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), env...)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return res{o.String(), e.String(), code}
}

func TestEndToEnd(t *testing.T) {
	f := filepath.Join(t.TempDir(), "tasks.rec")
	actor := []string{"AGENTREC_ACTOR=agent:e2e"}
	fk := filepath.Join(t.TempDir(), "keyed.rec")
	_ = os.WriteFile(fk, []byte("%rec: Task\n%key: Id\n"), 0o644)

	if r := run(t, nil, "insert", f, "-t", "Task", "-s", "Id=t1", "-s", "Title=Write spec"); r.code != 1 || !strings.Contains(r.err, "actor is required") {
		t.Fatalf("insert without actor: %+v", r)
	}
	steps := []struct {
		args []string
		code int
		out  string
	}{
		{[]string{"insert", f, "-t", "Task", "-s", "Id=t1", "-s", "Title=Write spec", "-s", "Status=pending", "-s", "Tags=docs", "-s", "Tags=spec"}, 0, "inserted 1 record"},
		{[]string{"insert", f, "--json", `{"Id":"t2","Title":"Code\nit","Status":"doing","Tags":["code"]}`}, 0, "inserted 1 record"},
		{[]string{"count", f, "-w", "Tags has spec"}, 0, "1"},
		{[]string{"update", f, "-w", "Id = t1", "--set", "Status=done", "--append", "Tags=review"}, 0, "1 record updated"},
		{[]string{"query", f, "-w", "Status = done", "-f", "Id,Tags"}, 0, "Task[1]{Id|Tags}\nt1|docs;spec;review\n"},
		{[]string{"count", f, "-w", "Status in done, doing"}, 0, "2"},
		{[]string{"aggregate", f, "--group-by", "Status", "-m", "count"}, 0, "Task[2]{Status|count}\ndoing|1\ndone|1\n"},
		{[]string{"aggregate", f, "-m", "sum:Title"}, 1, "sum needs a numeric field"},
		{[]string{"aggregate", f, "--group-by", "Tags", "--sort", "-count", "--limit", "1", "--format", "json"}, 0, `"count": 1`},
		{[]string{"count", f, "-w", "Status nin done"}, 0, "1"},
		{[]string{"query", f, "-w", "Id <= t1", "-f", "Id"}, 0, "Task[1]{Id}\nt1\n"},
		{[]string{"count", f, "-w", "Status in"}, 1, "operator in needs a value"},
		{[]string{"query", "--help"}, 0, "'Status nin done'"},                                                  // RN-7
		{[]string{"count", f, "-w", "Status like x"}, 1, "use =, !=, in, nin, ~ (contains), has, word, >, >="}, // RN-7
		{[]string{"count", f, "-w", "Status in ,"}, 1, "needs at least one value"},
		{[]string{"query", f, "--format", "json", "-w", "Id = t2", "-f", "Title"}, 0, `"Title": "Code\nit"`},
		{[]string{"update", f, "-w", "Id = t2", "-s", "Status=pending"}, 0, "1 record updated"}, // -s shorthand
		{[]string{"insert", f, "--json", `{"Id":"t3","Title":"x","Tags":[["a"]]}`}, 1, "no nested lists"},
		{[]string{"update", f, "-w", "Id = t1", "-w", "Status = pending", "--set", "Status=x", "--expect", "1"}, 2, "expected 1 record(s) to change, 0 matched"}, // escritas-e-esquema CA-1
		{[]string{"update", f, "-w", "Id = t1", "--set", "Status=done", "--expect", "-5"}, 1, "expect must be 0 or more"},
		{[]string{"update", f, "-w", "Id = t1", "--set", "Status=done", "--expect", "1"}, 0, "1 record updated"},
		{[]string{"delete", f, "-w", "Id = nope", "--expect", "1"}, 2, "expected 1 record(s) to change, 0 matched"},
		{[]string{"update", f, "--set", "Status=x"}, 1, "at least one condition"},
		{[]string{"update", f, "-w", "Id = t1", "--set", "Status=x", "--unset", "Status"}, 1, "use --set OR --unset"},
		{[]string{"update", f, "-w", "Id = t1", "--set", "Nope=1"}, 1, `unknown field "Nope"`},
		{[]string{"query", f, "-w", "Status like x"}, 1, "unknown operator"},
		{[]string{"upsert", fk, "-t", "Task", "-s", "Id=t3", "-s", "Title=Upsert", "-s", "Status=pending", "-s", "Tags=a"}, 0, "inserted t3"},
		{[]string{"upsert", fk, "-s", "Id=t3", "-s", "Status=done", "--unset", "Tags"}, 0, "updated t3"},
		{[]string{"query", fk, "-w", "Id = t3", "--format", "rec", "-f", "Title,Status"}, 0, "Title: Upsert\nStatus: done\n"}, // rec follows the projection order
		{[]string{"describe", fk}, 0, "Type Task: 1 records"},
		{[]string{"upsert", fk, "-s", "Id=t3", "-s", "Tags=x", "--unset", "Tags"}, 1, "use -s/--json OR --unset for field Tags"},
		{[]string{"upsert", fk, "--json", `{"Id":"t3","Status":"doing"}`}, 0, "updated t3"},
		{[]string{"upsert", fk, "--json", `{"Id":"t4"}`, "-s", "Id=t5"}, 1, "use --json OR -s/--set"},
		{[]string{"upsert", fk, "-s", "Id=t3", "-s", "Nope=1"}, 1, `unknown field "Nope"`}, // CA-16
		{[]string{"delete", fk, "-w", "Id = t3"}, 0, "1 record deleted"},
		{[]string{"delete", f, "-w", "Id = t2"}, 0, "1 record deleted"},
		{[]string{"validate", f}, 0, "1 records in 1 types: 0 errors"},
		{[]string{"describe", f}, 0, "Type Task: 1 records."},
		{[]string{"query", filepath.Join(t.TempDir(), "missing.rec")}, 1, "does not exist"},
		{[]string{"bogus", f}, 1, "unknown command"},
		{[]string{"query"}, 1, "needs FILE"},
		{[]string{"query", "-w", "Status = done", f}, 0, "Task[1]{"}, // flags before FILE (Cobra)
		{[]string{"query", f, "extra"}, 1, "unexpected argument"},
	}
	for _, s := range steps {
		r := run(t, actor, s.args...)
		text := r.out + r.err
		if r.code != s.code || !strings.Contains(text, s.out) {
			t.Fatalf("%v: code %d (want %d)\nstdout: %s\nstderr: %s\nwant: %q", s.args, r.code, s.code, r.out, r.err, s.out)
		}
	}
	// ajustes-do-piloto: split by the separator and --nearest/--per through the CLI
	fp := filepath.Join(t.TempDir(), "p.rec")
	_ = os.WriteFile(fp, []byte("%rec: L\n%key: Id\n%type: Idade int\n%agentrec_list: Testes ,\n\nId: 1\nV: a\nIdade: 3\n\nId: 2\nV: a\nIdade: 23\n"), 0o644)
	if r := run(t, actor, "upsert", fp, "-s", "Id=1", "-s", "Testes=C1,C2"); r.code != 0 {
		t.Fatal(r)
	}
	if data, _ := os.ReadFile(fp); !strings.Contains(string(data), "Testes: C1, C2\n") {
		t.Fatalf("split:\n%s", data)
	}
	if r := run(t, nil, "query", fp, "--nearest", "Idade=24", "--per", "V", "-f", "Id"); r.code != 0 || r.out != "L[1]{Id}\n2\n" {
		t.Fatalf("nearest: %+v", r)
	}
	if r := run(t, actor, "update", fp, "-w", "Id = 1", "--append", "Testes=C3,,C4,"); r.code != 0 {
		t.Fatal(r)
	}
	if data, _ := os.ReadFile(fp); !strings.Contains(string(data), "Testes: C1, C2, C3, C4\n") {
		t.Fatalf("append split:\n%s", data)
	}
	if r := run(t, nil, "query", fp, "--per", "V"); r.code != 1 || !strings.Contains(r.err, "per needs nearest") {
		t.Fatalf("per without nearest: %+v", r)
	}

	// import-e-upgrade CA-5: -o never overwrites; --schema-only
	src := filepath.Join(t.TempDir(), "d.csv")
	_ = os.WriteFile(src, []byte("id,v\n1,a\n2,a\n"), 0o644)
	outp := filepath.Join(filepath.Dir(src), "d.rec")
	if r := run(t, nil, "import", src, "-t", "D", "--key", "id", "-o", outp); r.code != 0 || !strings.Contains(r.out, "wrote") {
		t.Fatalf("import: %+v", r)
	}
	if r := run(t, nil, "validate", outp); r.code != 0 {
		t.Fatalf("imported file invalid: %+v", r)
	}
	if r := run(t, nil, "import", src, "-t", "D", "-o", outp); r.code != 1 || !strings.Contains(r.err, "already exists") {
		t.Fatalf("overwrite: %+v", r)
	}
	if r := run(t, nil, "import", src, "-t", "D", "--schema-only"); r.code != 0 || strings.Contains(r.out, "v: a") || !strings.Contains(r.out, "%type: v enum a") {
		t.Fatalf("schema-only: %+v", r)
	}

	// listas-e-objetos: empty list vs removed field through the CLI
	fl := filepath.Join(t.TempDir(), "l.rec")
	_ = os.WriteFile(fl, []byte("%rec: N\n%key: Id\n%agentrec_list: Tags ,\n\nId: 1\nTags: a, b\n"), 0o644)
	for _, step := range []struct {
		args []string
		want string
	}{
		{[]string{"upsert", fl, "-s", "Id=1", "-s", "Tags="}, "Id: 1\nTags:"},
		{[]string{"upsert", fl, "--json", `{"Id":"1","Tags":["c","d"]}`}, "Id: 1\nTags: c, d\n"},
		{[]string{"upsert", fl, "--json", `{"Id":"1","Tags":[]}`}, "Id: 1\nTags:"},
		{[]string{"update", fl, "-w", "Id = 1", "--append", "Tags=e"}, "Id: 1\nTags: e\n"},
	} {
		if r := run(t, actor, step.args...); r.code != 0 {
			t.Fatalf("%v: %+v", step.args, r)
		}
		if data, _ := os.ReadFile(fl); !strings.Contains(string(data), step.want) {
			t.Fatalf("%v:\n%s", step.args, data)
		}
	}
	if r := run(t, actor, "upsert", fl, "-s", "Id=1", "--unset", "Tags"); r.code != 0 {
		t.Fatal(r)
	}
	if data, _ := os.ReadFile(fl); strings.Contains(string(data), "Tags:") && strings.Count(string(data), "Tags") > 1 {
		t.Fatalf("--unset must remove the field:\n%s", data)
	}

	// consultas-e-referencias CA-10/CA-11 through the CLI: paths are relative to the file
	dir := t.TempDir()
	ar, cr := filepath.Join(dir, "a.rec"), filepath.Join(dir, "c.rec")
	_ = os.WriteFile(ar, []byte("%rec: A\n%key: Id\n%agentrec_ref: Canal c.rec Canal\n\nId: a1\nCanal: x\n\nId: a2\nCanal: nada\n"), 0o644)
	_ = os.WriteFile(cr, []byte("%rec: Canal\n%key: Id\n\nId: x\nNome: Xis\n"), 0o644)
	if r := run(t, nil, "validate", ar); r.code != 1 || !strings.Contains(r.out, `A a2: field Canal: Canal "nada" does not exist in c.rec`) {
		t.Fatalf("validate refs: %+v", r)
	}
	if r := run(t, nil, "query", ar, "-w", "Id = a1", "--expand", "Canal"); r.code != 0 || !strings.Contains(r.out, "Canal@c.rec[1]{Id|Nome}\nx|Xis\n") {
		t.Fatalf("expand: %+v", r)
	}
	if r := run(t, nil, "upsert", fk, "-s", "Id=t1"); r.code != 1 || !strings.Contains(r.err, "actor is required") {
		t.Fatalf("upsert without actor: %+v", r)
	}
	data, _ := os.ReadFile(f)
	if !strings.Contains(string(data), "Created_by: agent:e2e") || !strings.Contains(string(data), "Updated_by: agent:e2e") {
		t.Fatalf("provenance missing:\n%s", data)
	}
	if r := run(t, nil, "version"); r.code != 0 || !strings.HasPrefix(r.out, "agentrec ") {
		t.Fatal(r)
	}
}

func TestValidateExitCode(t *testing.T) { // CA-7
	f := filepath.Join(t.TempDir(), "x.rec")
	_ = os.WriteFile(f, []byte("%rec: T\n%mandatory: Title\n\nId: 1\n"), 0o644)
	r := run(t, nil, "validate", f)
	if r.code != 1 || !strings.Contains(r.out, "line 4: T (record at line 4): field Title: mandatory field is missing") {
		t.Fatalf("%+v", r)
	}
}

func TestValidateMaxWarnings(t *testing.T) { // #18
	f := filepath.Join(t.TempDir(), "x.rec")
	// two %sort descriptors and a %sort on a missing field: warnings only
	_ = os.WriteFile(f, []byte("%rec: T\n%sort: Nada\n%sort: Id\n\nId: 1\n"), 0o644)
	r := run(t, nil, "validate", f)
	if r.code != 0 || !strings.Contains(r.out, ": 0 errors, 2 warnings") {
		t.Fatalf("no limit: %+v", r)
	}
	for _, c := range []struct {
		args []string
		code int
	}{
		{[]string{"--strict"}, 1},
		{[]string{"--max-warnings", "0"}, 1},
		{[]string{"--max-warnings", "1"}, 1},
		{[]string{"--max-warnings", "2"}, 0},
	} {
		r := run(t, nil, append([]string{"validate", f}, c.args...)...)
		if r.code != c.code {
			t.Fatalf("%v: %+v", c.args, r)
		}
		if c.code == 1 && !strings.Contains(r.err, "2 warnings, more than the") {
			t.Fatalf("%v: %+v", c.args, r)
		}
	}
	if r := run(t, nil, "validate", f, "--strict", "--max-warnings", "5"); r.code != 1 || !strings.Contains(r.err, "not both") {
		t.Fatalf("both flags: %+v", r)
	}
	if r := run(t, nil, "validate", f, "--max-warnings", "-3"); r.code != 1 || !strings.Contains(r.err, ">= 0") {
		t.Fatalf("negative: %+v", r)
	}
	// errors still exit 1 whatever the limit
	_ = os.WriteFile(f, []byte("%rec: T\n%mandatory: Title\n\nId: 1\n"), 0o644)
	if r := run(t, nil, "validate", f, "--max-warnings", "9"); r.code != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestConcurrentProcesses(t *testing.T) { // CA-18
	f := filepath.Join(t.TempDir(), "n.rec")
	_ = os.WriteFile(f, []byte("%rec: Note\n%key: Id\n"), 0o644)
	var wg sync.WaitGroup
	results := make([]res, 20)
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = run(t, []string{"AGENTREC_ACTOR=p"}, "insert", f, "-s", fmt.Sprintf("Id=n%d", i))
		}()
	}
	wg.Wait()
	ok := 0
	for _, r := range results {
		switch r.code {
		case 0:
			ok++
		case 2: // explicit, retryable failure is acceptable
		default:
			t.Errorf("unexpected failure: %+v", r)
		}
	}
	r := run(t, nil, "count", f)
	if strings.TrimSpace(r.out) != fmt.Sprint(ok) {
		t.Fatalf("count %q, successful inserts %d", r.out, ok)
	}
	if v := run(t, nil, "validate", f); v.code != 0 {
		t.Fatal(v.out)
	}
	if ok < 20 {
		t.Logf("%d of 20 inserts reported a retryable conflict", 20-ok)
	}
}
