// Package tests runs the testinprod command on the examples, on real go
// list output from telegraf, on compiled programs and on broken input.
package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	binPath   string
	buildErr  error
	root, _   = filepath.Abs("..")
)

// tool builds testinprod once per test run.
func tool(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "testinprod-bin")
		if err != nil {
			buildErr = err
			return
		}
		binPath = filepath.Join(dir, "testinprod")
		if runtime.GOOS == "windows" {
			binPath += ".exe"
		}
		cmd := exec.Command("go", "build", "-o", binPath, "./plugin/scripts")
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build: %v\n%s", err, out)
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return binPath
}

// run runs testinprod in the repository root and returns its stdout and
// exit code.
func run(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(tool(t), args...)
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("running testinprod: %v", err)
		}
		code = ee.ExitCode()
	}
	return stdout.String() + stderr.String(), code
}

// mustRefuse checks that input is refused with exit 3 and no result, with
// each --fail-on level and in JSON.
func mustRefuse(t *testing.T, label string, args ...string) {
	t.Helper()
	for _, extra := range [][]string{nil, {"--fail-on", "never"}, {"--fail-on", "error"}, {"--format", "json"}} {
		a := append(append([]string{}, extra...), args...)
		out, code := run(t, a...)
		if code != 3 {
			t.Errorf("%s %v: exit %d, want 3\n%s", label, extra, code, out)
			continue
		}
		if strings.Contains(out, "Result:") || strings.Contains(out, "no test code found") {
			t.Errorf("%s %v: printed a result for untrusted input\n%s", label, extra, out)
		}
		if len(extra) == 2 && extra[0] == "--format" {
			var v map[string]any
			if err := json.Unmarshal([]byte(out), &v); err != nil || v["untrusted"] != true {
				t.Errorf("%s: JSON output %q", label, out)
			}
		} else if !strings.Contains(out, "can't trust this input") {
			t.Errorf("%s %v: output doesn't say the input can't be trusted\n%s", label, extra, out)
		}
	}
}

func TestLeakyExample(t *testing.T) {
	out, code := run(t, "--dir", "examples/leaky", "--goos", "linux", "--goarch", "amd64")
	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out)
	}
	for _, want := range []string{
		"ERROR TP101 examples/leaky/internal/store/fixtures.go:3  example.com/shop/internal/store imports testing",
		"Linked into: example.com/shop/cmd/api, example.com/shop/cmd/worker",
		"ERROR TP101 examples/leaky/internal/web/helpers.go:5  example.com/shop/internal/web imports testing",
		"ERROR TP102 examples/leaky/internal/web/helpers.go:7  example.com/shop/internal/web imports example.com/shop/internal/testutil",
		"Also brings in: net/http/httptest, testing",
		"rename it to fixtures_test.go",
		"Result: 3 findings (3 errors, 0 warnings)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q\n%s", want, out)
		}
	}
	if _, code := run(t, "--fail-on", "never", "--dir", "examples/leaky"); code != 0 {
		t.Errorf("--fail-on never: exit %d", code)
	}
	if _, code := run(t, "--fail-on", "error", "--dir", "examples/leaky"); code != 1 {
		t.Errorf("--fail-on error: exit %d", code)
	}
	// Only the worker: it links store, so it has the store finding only.
	out, code = run(t, "--dir", "examples/leaky", "./cmd/worker")
	if code != 1 || strings.Contains(out, "testutil") || !strings.Contains(out, "fixtures.go") {
		t.Errorf("worker only: exit %d\n%s", code, out)
	}
}

func TestHealthyExampleIsQuiet(t *testing.T) {
	for _, failOn := range []string{"warn", "error", "never"} {
		out, code := run(t, "--fail-on", failOn, "--dir", "examples/healthy")
		if code != 0 || !strings.Contains(out, "Result: no test code found in 2 programs.") || strings.Contains(out, "TP") {
			t.Errorf("--fail-on %s: exit %d\n%s", failOn, code, out)
		}
	}
	out, code := run(t, "--format", "json", "--dir", "examples/healthy")
	var rep struct {
		Programs []string
		Findings []any
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil || code != 0 || len(rep.Programs) != 2 || rep.Findings == nil || len(rep.Findings) != 0 {
		t.Errorf("json: exit %d, %v\n%s", code, err, out)
	}
}

func TestTelegrafBeforeFix(t *testing.T) {
	out, code := run(t, "--list", "tests/testdata/telegraf-before-fix.json")
	if code != 1 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	for _, want := range []string{
		"GOOS=linux GOARCH=amd64 -tags custom,inputs.conntrack,inputs.libvirt,outputs.cloud_pubsub,processors.filepath",
		"ERROR TP101 github.com/influxdata/telegraf/plugins/common/psutil imports github.com/stretchr/testify/mock",
		"ERROR TP101 github.com/influxdata/telegraf/plugins/inputs/libvirt imports github.com/stretchr/testify/mock",
		"ERROR TP101 github.com/influxdata/telegraf/plugins/outputs/cloud_pubsub imports github.com/stretchr/testify/require",
		"ERROR TP101 github.com/influxdata/telegraf/plugins/outputs/cloud_pubsub imports testing",
		"ERROR TP101 github.com/influxdata/telegraf/plugins/processors/filepath imports testing",
		"ERROR TP101 github.com/influxdata/telegraf/plugins/serializers imports testing",
		"ERROR TP102 github.com/influxdata/telegraf/plugins/processors/filepath imports github.com/influxdata/telegraf/testutil",
		"github.com/testcontainers/testcontainers-go",
		"Result: 7 findings (7 errors, 0 warnings)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q\n%s", want, out)
		}
	}
}

func TestTelegrafAfterFixIsQuiet(t *testing.T) {
	out, code := run(t, "--list", "tests/testdata/telegraf-after-fix.json")
	if code != 0 || !strings.Contains(out, "Result: no test code found in 1 program.") {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

// Every cut of the real telegraf list is refused, or loses its end marker
// and gets TP901, so no cut prints a clean result.
func TestEveryCutOfARealList(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(root, "tests/testdata/telegraf-after-fix.json"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var cuts []int
	for i := 0; i < len(data); i += 4999 {
		cuts = append(cuts, i)
	}
	// Cuts between two packages, the hardest case, and near the end.
	for i, n := 0, 0; i < len(data) && n < 30; i++ {
		if data[i] == '\n' && i > 0 && data[i-1] == '}' {
			cuts = append(cuts, i+1)
			n++
		}
	}
	cuts = append(cuts, len(data)-1, len(data)-2, len(data)-60)
	for _, c := range cuts {
		name := filepath.Join(dir, fmt.Sprintf("cut-%d.json", c))
		if err := os.WriteFile(name, data[:c], 0o644); err != nil {
			t.Fatal(err)
		}
		for _, failOn := range []string{"warn", "error", "never"} {
			out, code := run(t, "--fail-on", failOn, "--list", name)
			if strings.Contains(out, "no test code found") {
				t.Fatalf("cut at %d (--fail-on %s) printed a clean result:\n%s", c, failOn, out)
			}
			if failOn != "never" && code == 0 {
				t.Fatalf("cut at %d exited 0:\n%s", c, out)
			}
		}
	}
}

func TestBadListFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	garbage := make([]byte, 3000)
	for i := range garbage {
		garbage[i] = byte(i*7 + 3)
	}
	cases := map[string]string{
		"empty":           write("empty.json", ""),
		"garbage":         write("garbage.json", string(garbage)),
		"failed go list":  write("failed.json", "go: updates to go.mod needed; to update it:\n\tgo mod tidy\n"),
		"failed build":    write("build.json", "# example.com/shop/cmd/api\ncmd/api/main.go:12:2: undefined: store.Nw\n"),
		"failed run":      write("panic.json", "panic: runtime error: invalid memory address or nil pointer dereference\n"),
		"missing":         filepath.Join(dir, "does-not-exist.json"),
		"folder":          dir,
		"truncated start": write("trunc.json", "{\n\t\"ImportPath\": \"example.com/shop/cmd/api\",\n\t\"Na"),
	}
	for label, p := range cases {
		mustRefuse(t, label, "--list", p)
	}
}

// A plain go list file with no end marker gets TP901, an error, so it never
// prints a clean result or exits 0 under --fail-on, even when its packages
// are clean.
func TestPlainGoListGetsTP901(t *testing.T) {
	cmd := exec.Command("go", "list", "-e", "-export", "-deps", "-json=ImportPath,Name,Standard,DepOnly,Module,Imports,GoFiles,CgoFiles,Dir,Export,Error,DepsErrors,Incomplete", "./...")
	cmd.Dir = filepath.Join(root, "examples/healthy")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "plain.json")
	os.WriteFile(p, out, 0o644)
	text, code := run(t, "--list", p)
	if code != 1 || !strings.Contains(text, "ERROR TP901") || strings.Contains(text, "no test code found") {
		t.Fatalf("exit %d\n%s", code, text)
	}
	// A list that may be cut off fails at every --fail-on level but never.
	if _, code := run(t, "--fail-on", "error", "--list", p); code != 1 {
		t.Errorf("--fail-on error: exit %d, want 1", code)
	}
}

func TestSaveThenList(t *testing.T) {
	p := filepath.Join(t.TempDir(), "saved.json")
	out1, code1 := run(t, "--save", p, "--goos", "linux", "--goarch", "arm64", "--dir", "examples/leaky")
	out2, code2 := run(t, "--list", p)
	if code1 != 1 || code2 != 1 {
		t.Fatalf("exit %d and %d", code1, code2)
	}
	if !strings.Contains(out2, "GOOS=linux GOARCH=arm64") || strings.Count(out1, "ERROR") != strings.Count(out2, "ERROR") {
		t.Errorf("saved list differs:\n%s\n%s", out1, out2)
	}
}

// module writes a Go module into a temp folder.
func module(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const goMod = "module example.com/m\n\ngo 1.22\n"

func TestBrokenModules(t *testing.T) {
	cases := map[string]map[string]string{
		"type error":     {"go.mod": goMod, "main.go": "package main\n\nfunc main() { undefinedName() }\n"},
		"syntax error":   {"go.mod": goMod, "main.go": "package main\n\nfunc main( {\n"},
		"missing import": {"go.mod": goMod, "main.go": "package main\n\nimport _ \"example.com/nope\"\n\nfunc main() {}\n"},
		"broken dep":     {"go.mod": goMod, "main.go": "package main\n\nimport _ \"example.com/m/lib\"\n\nfunc main() {}\n", "lib/lib.go": "package lib\n\nvar X int = \"s\"\n"},
		"bad go.mod":     {"go.mod": "this is not a go.mod\n", "main.go": "package main\n\nfunc main() {}\n"},
		"no go.mod":      {"main.go": "package main\n\nfunc main() {}\n"},
		"empty folder":   {},
		"no main":        {"go.mod": goMod, "lib/lib.go": "package lib\n"},
		"cut off file":   {"go.mod": goMod, "main.go": "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"hi\"\n"},
	}
	for label, files := range cases {
		dir := module(t, files)
		mustRefuse(t, label, "--dir", dir)
	}
	mustRefuse(t, "dir missing", "--dir", filepath.Join(t.TempDir(), "nope"))
	mustRefuse(t, "pattern matches nothing", "--dir", "examples/healthy", "./nothing/...")
}

// The platform comes from --goos, never from the machine running the test.
func TestGoosSelectsFiles(t *testing.T) {
	other := "windows"
	if runtime.GOOS == "windows" {
		other = "linux"
	}
	dir := module(t, map[string]string{
		"go.mod":                    goMod,
		"main.go":                   "package main\n\nfunc main() { debug() }\n",
		"debug_" + other + ".go":    "package main\n\nimport \"testing\"\n\nfunc debug() { _ = testing.Short }\n",
		"debug_not" + other + ".go": "//go:build !" + other + "\n\npackage main\n\nfunc debug() {}\n",
	})
	out, code := run(t, "--goos", other, "--goarch", "amd64", "--dir", dir)
	if code != 1 || !strings.Contains(out, "debug_"+other+".go:3") {
		t.Errorf("--goos %s: exit %d\n%s", other, code, out)
	}
	host := "linux"
	if other == "linux" {
		host = "darwin"
	}
	out, code = run(t, "--goos", host, "--goarch", "arm64", "--dir", dir)
	if code != 0 {
		t.Errorf("--goos %s: exit %d\n%s", host, code, out)
	}
}

func TestBadOptions(t *testing.T) {
	for _, args := range [][]string{
		{"--format", "xml"},
		{"--fail-on", "always"},
		{"--list", "a", "--binary", "b"},
		{"--binary"},
		{"--list", "x.json", "./..."},
		{"--list", "x.json", "--tags", "foo"},
		{"--save", "x.json", "--binary", "b"},
		{"--allow", "a/.../b"},
		{"./...", "--tags", "x"},
		{"--nope"},
	} {
		if out, code := run(t, args...); code != 2 {
			t.Errorf("%v: exit %d, want 2\n%s", args, code, out)
		}
	}
}

// buildExample cross-compiles an example program for a target picked by
// the test, so results don't depend on the machine.
func buildExample(t *testing.T, example, goos, goarch string, strip bool) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), fmt.Sprintf("api-%s-%s", goos, goarch))
	args := []string{"build", "-o", out}
	if strip {
		args = append(args, "-ldflags=-s -w")
	}
	cmd := exec.Command("go", append(args, "./cmd/api")...)
	cmd.Dir = filepath.Join(root, "examples", example)
	cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s %s/%s: %v\n%s", example, goos, goarch, err, b)
	}
	return out
}

var targets = [][2]string{{"linux", "amd64"}, {"darwin", "arm64"}, {"windows", "amd64"}, {"linux", "386"}}

func TestBinaries(t *testing.T) {
	for _, tg := range targets {
		for _, strip := range []bool{false, true} {
			leaky := buildExample(t, "leaky", tg[0], tg[1], strip)
			out, code := run(t, "--binary", leaky)
			if code != 1 || !strings.Contains(out, "ERROR TP301 testing is linked into") || !strings.Contains(out, "ERROR TP301 net/http/httptest is linked into") || !strings.Contains(out, "GOOS="+tg[0]+" GOARCH="+tg[1]) {
				t.Errorf("leaky %v strip=%v: exit %d\n%s", tg, strip, code, out)
			}
			healthy := buildExample(t, "healthy", tg[0], tg[1], strip)
			out, code = run(t, "--binary", healthy)
			if code != 0 || !strings.Contains(out, "no test code found in 1 program") {
				t.Errorf("healthy %v strip=%v: exit %d\n%s", tg, strip, code, out)
			}
		}
	}
}

// No cut of a compiled program, and no damaged copy, prints a clean result.
func TestBrokenBinaries(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	mustRefuse(t, "empty", "--binary", write("empty", nil))
	mustRefuse(t, "missing", "--binary", filepath.Join(dir, "nope"))
	mustRefuse(t, "build output", "--binary", write("build-out", []byte("# example.com/shop/cmd/api\n./main.go:5:2: undefined: x\n")))
	mustRefuse(t, "run output", "--binary", write("run-out", []byte("panic: boom\n\ngoroutine 1 [running]:\nmain.main()\n")))
	mustRefuse(t, "text", "--binary", write("text", []byte("just some text\n")))
	mustRefuse(t, "folder", "--binary", dir)
	r := make([]byte, 1<<16)
	for i := range r {
		r[i] = byte(i*31 + i/7)
	}
	mustRefuse(t, "random", "--binary", write("random", r))
	for _, tg := range targets[:3] {
		healthy := buildExample(t, "healthy", tg[0], tg[1], true)
		data, err := os.ReadFile(healthy)
		if err != nil {
			t.Fatal(err)
		}
		// Not a Go program: the build info magic is gone.
		damaged := bytes.Replace(data, []byte("\xff Go buildinf:"), []byte("\xff No buildinf:"), 1)
		mustRefuse(t, tg[0]+" no buildinfo", "--binary", write(tg[0]+"-nobi", damaged))
		// Mixed with a good one: one bad file means no result.
		out, code := run(t, "--binary", healthy, write(tg[0]+"-empty2", nil))
		if code != 3 {
			t.Errorf("%v good+empty: exit %d\n%s", tg, code, out)
		}
		for _, frac := range []int{1, 5, 10, 25, 40, 50, 60, 75, 90, 95, 99} {
			c := len(data) * frac / 100
			p := write(fmt.Sprintf("%s-cut%d", tg[0], frac), data[:c])
			mustRefuse(t, fmt.Sprintf("%v cut at %d%%", tg, frac), "--binary", p)
		}
		for _, back := range []int{1, 16, 512, 4096} {
			p := write(fmt.Sprintf("%s-short%d", tg[0], back), data[:len(data)-back])
			mustRefuse(t, fmt.Sprintf("%v cut %d bytes short", tg, back), "--binary", p)
		}
	}
}
