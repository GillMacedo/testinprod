package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

func TestMatchPattern(t *testing.T) {
	cases := []struct {
		pattern, path string
		want          bool
	}{
		{"testing", "testing", true},
		{"testing", "testing/quick", false},
		{"testing/...", "testing/quick", true},
		{"testing/...", "testing", true},
		{"testing/...", "testingx", false},
		{"github.com/stretchr/testify/...", "github.com/stretchr/testify/assert/yaml", true},
		{"github.com/stretchr/testify/...", "github.com/stretchr/testifyx/assert", false},
	}
	for _, c := range cases {
		if got := matchPattern(c.pattern, c.path); got != c.want {
			t.Errorf("matchPattern(%q, %q) = %v, want %v", c.pattern, c.path, got, c.want)
		}
	}
}

func TestLooksLikeTestCode(t *testing.T) {
	has := func(names ...string) func(string) bool {
		return func(n string) bool {
			for _, x := range names {
				if x == n {
					return true
				}
			}
			return false
		}
	}
	cases := []struct {
		path string
		has  func(string) bool
		want bool
	}{
		{"example.com/shop/internal/testutil", nil, true},
		{"example.com/shop/internal/testutils/db", nil, true},
		{"example.com/shop/mocks", nil, true},
		{"example.com/shop/internal/mockstore", nil, true},
		{"example.com/shop/fakes/clock", nil, true},
		{"example.com/shop/test/e2e", nil, true},
		{"example.com/shop/ekm/ekmtest", has("ekm"), true},
		// Words that end in "test" without a package of the rest.
		{"github.com/showwin/speedtest-go/speedtest", has("speedtest"), false},
		{"example.com/shop/latest", has("la"), false},
		{"example.com/shop/manifest", has("manif"), false},
		{"example.com/shop/storetest", nil, false},
		// A host name with "test" in it is not a path element.
		{"test.example.com/shop/api", nil, false},
		{"example.com/shop/internal/store", nil, false},
		{"example.com/shop/contest", has("con"), false},
	}
	for _, c := range cases {
		_, got := looksLikeTestCode(c.path, c.has)
		if got != c.want {
			t.Errorf("looksLikeTestCode(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestClassify(t *testing.T) {
	cl := classifier{allow: []string{"github.com/stretchr/testify/assert"}, deny: []string{"github.com/google/go-cmp/..."}}
	if _, ok := cl.classify("github.com/stretchr/testify/assert", false, false, nil); ok {
		t.Error("an allowed package was classified")
	}
	if c, ok := cl.classify("github.com/stretchr/testify/require", false, false, nil); !ok || c.Kind != "known" {
		t.Errorf("testify/require = %+v, %v", c, ok)
	}
	if c, ok := cl.classify("github.com/google/go-cmp/cmp", false, false, nil); !ok || c.Kind != "deny" {
		t.Errorf("go-cmp with --deny = %+v, %v", c, ok)
	}
	if c, ok := cl.classify("testing", true, false, nil); !ok || c.Kind != "known" {
		t.Errorf("testing = %+v, %v", c, ok)
	}
	// Name rules apply to the main module only.
	if _, ok := cl.classify("k8s.io/client-go/testing", false, false, nil); ok {
		t.Error("a dependency package named testing was classified by name")
	}
	if c, ok := cl.classify("example.com/shop/testutil", false, true, nil); !ok || c.Kind != "name" {
		t.Errorf("main module testutil = %+v, %v", c, ok)
	}
	if _, ok := cl.classify("net/http/internal/testcert", true, false, nil); ok {
		t.Error("a standard library package was classified by name")
	}
}

// pkgSpec is a compact way to write a package graph for tests.
type pkgSpec struct {
	path    string
	name    string
	imports []string
	std     bool
	main    bool // in the main module
	depOnly bool
}

func listJSON(t *testing.T, specs []pkgSpec, withEnd bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	for _, s := range specs {
		p := listPackage{ImportPath: s.path, Name: s.name, Imports: s.imports, Standard: s.std, DepOnly: s.depOnly, Export: "/cache/" + s.path}
		if !s.std {
			mod := "example.com/shop"
			if !s.main {
				mod = strings.Join(strings.SplitN(s.path, "/", 4)[:min(3, len(strings.Split(s.path, "/")))], "/")
			}
			p.Module = &listModule{Path: mod, Main: s.main, Version: map[bool]string{true: "", false: "v1.0.0"}[s.main]}
		}
		b, err := json.MarshalIndent(p, "", "\t")
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	if withEnd {
		b, _ := json.Marshal(map[string]*listEnd{"TestinprodEnd": {Packages: len(specs), GOOS: "linux", GOARCH: "amd64"}})
		buf.Write(b)
		buf.WriteByte('\n')
	}
	return buf.Bytes()
}

var shopGraph = []pkgSpec{
	{path: "testing", name: "testing", std: true, depOnly: true},
	{path: "net/http/httptest", name: "httptest", std: true, imports: []string{"testing"}, depOnly: true},
	{path: "fmt", name: "fmt", std: true, depOnly: true},
	{path: "github.com/stretchr/testify/assert", name: "assert", imports: []string{"testing", "fmt"}, depOnly: true},
	{path: "github.com/stretchr/testify/require", name: "require", imports: []string{"github.com/stretchr/testify/assert", "testing"}, depOnly: true},
	{path: "github.com/acme/lib", name: "lib", imports: []string{"testing", "fmt"}, depOnly: true},
	{path: "example.com/shop/internal/testutil", name: "testutil", main: true, imports: []string{"net/http/httptest"}, depOnly: true},
	{path: "example.com/shop/internal/mocks", name: "mocks", main: true, imports: []string{"fmt"}, depOnly: true},
	{path: "example.com/shop/internal/store", name: "store", main: true, imports: []string{"github.com/stretchr/testify/require", "fmt"}, depOnly: true},
	{path: "example.com/shop/internal/web", name: "web", main: true, imports: []string{"example.com/shop/internal/testutil", "example.com/shop/internal/mocks", "example.com/shop/internal/store"}, depOnly: true},
	{path: "example.com/shop/cmd/api", name: "main", main: true, imports: []string{"example.com/shop/internal/web", "github.com/acme/lib"}},
	{path: "example.com/shop/cmd/worker", name: "main", main: true, imports: []string{"example.com/shop/internal/store"}},
	{path: "example.com/shop/cmd/clean", name: "main", main: true, imports: []string{"fmt"}},
}

func analyze(t *testing.T, specs []pkgSpec, cl classifier) *report {
	t.Helper()
	pkgs, _, err := parseList("test", listJSON(t, specs, true))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := analyzeList(pkgs, cl)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func findingKeys(rep *report) []string {
	var out []string
	for _, f := range rep.Findings {
		out = append(out, f.Code+" "+f.Importer+" -> "+f.Package)
	}
	return out
}

func TestAnalyzeShop(t *testing.T) {
	rep := analyze(t, shopGraph, classifier{})
	want := []string{
		"TP101 example.com/shop/internal/store -> github.com/stretchr/testify/require",
		"TP102 example.com/shop/internal/web -> example.com/shop/internal/testutil",
		"TP104 example.com/shop/internal/web -> example.com/shop/internal/mocks",
		"TP201 github.com/acme/lib -> testing",
	}
	got := findingKeys(rep)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("findings:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	f := rep.Findings[0]
	if strings.Join(f.Programs, ",") != "example.com/shop/cmd/api,example.com/shop/cmd/worker" {
		t.Errorf("programs = %v", f.Programs)
	}
	if strings.Join(f.Chain, " ") != "example.com/shop/cmd/api example.com/shop/internal/web example.com/shop/internal/store github.com/stretchr/testify/require" {
		t.Errorf("chain = %v", f.Chain)
	}
	if strings.Join(f.BringsIn, ",") != "github.com/stretchr/testify/assert,testing" {
		t.Errorf("brings in = %v", f.BringsIn)
	}
	if rep.Findings[3].Module != "github.com/acme/lib@v1.0.0" || rep.Findings[3].Level != "warn" {
		t.Errorf("dependency finding = %+v", rep.Findings[3])
	}
	if len(rep.Programs) != 3 {
		t.Errorf("programs = %v", rep.Programs)
	}
}

func TestAllowAbsorbs(t *testing.T) {
	rep := analyze(t, shopGraph, classifier{allow: []string{"github.com/stretchr/testify/...", "example.com/shop/internal/mocks", "example.com/shop/internal/testutil", "github.com/acme/lib"}})
	if len(rep.Findings) != 0 {
		t.Fatalf("findings with everything allowed: %v", findingKeys(rep))
	}
}

func TestDeny(t *testing.T) {
	rep := analyze(t, shopGraph, classifier{deny: []string{"fmt"}, allow: []string{"github.com/stretchr/testify/...", "example.com/shop/internal/mocks", "example.com/shop/internal/testutil", "github.com/acme/lib"}})
	got := findingKeys(rep)
	// clean imports fmt; store too. mocks and lib are allowed, so their
	// imports aren't boundaries.
	want := "TP103 example.com/shop/cmd/clean -> fmt\nTP103 example.com/shop/internal/store -> fmt"
	if strings.Join(got, "\n") != want {
		t.Fatalf("findings:\n%s\nwant:\n%s", strings.Join(got, "\n"), want)
	}
}

func TestCleanProgramOnly(t *testing.T) {
	var specs []pkgSpec
	for _, s := range shopGraph {
		if s.name == "main" && s.path != "example.com/shop/cmd/clean" {
			s.depOnly = true // not asked for
		}
		specs = append(specs, s)
	}
	rep := analyze(t, specs, classifier{})
	if len(rep.Findings) != 0 || len(rep.Programs) != 1 {
		t.Fatalf("findings %v, programs %v", findingKeys(rep), rep.Programs)
	}
}

func TestNoMainRefused(t *testing.T) {
	pkgs, _, err := parseList("x", listJSON(t, shopGraph[:3], true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := analyzeList(pkgs, classifier{}); !isUntrusted(err) {
		t.Fatalf("err = %v, want untrusted", err)
	}
}

func isUntrusted(err error) bool {
	_, ok := err.(*untrusted)
	return ok
}

func TestParseListRefuses(t *testing.T) {
	good := listJSON(t, shopGraph, true)
	cases := map[string][]byte{
		"empty":                  {},
		"whitespace":             []byte(" \n\t\n"),
		"text":                   []byte("hello world\n"),
		"go error":               []byte("go: cannot find main module, but found .git/config in /src\n\tto create a module there, run:\n\tgo mod init\n"),
		"build output":           []byte("# example.com/shop/cmd/api\ncmd/api/main.go:3:2: undefined: x\n"),
		"panic":                  []byte("panic: runtime error: index out of range\n\ngoroutine 1 [running]:\n"),
		"pattern":                []byte("pattern ./...: directory prefix . does not contain main module\n"),
		"json array":             []byte("[1,2,3]\n"),
		"not a package":          []byte("{\"a\": 1}\n"),
		"no newline":             bytes.TrimRight(good, "\n"),
		"duplicate":              append(append([]byte{}, listJSON(t, shopGraph[:1], false)...), listJSON(t, shopGraph[:1], false)...),
		"data after end":         append(append([]byte{}, good...), listJSON(t, shopGraph[:1], false)...),
		"count mismatch":         listJSON(t, shopGraph[1:], false),
		"end only":               []byte("{\"TestinprodEnd\":{\"Packages\":0,\"GOOS\":\"linux\",\"GOARCH\":\"amd64\"}}\n"),
		"missing import":         listJSON(t, shopGraph[1:], true),
		"html":                   []byte("<!DOCTYPE html>\n<html></html>\n"),
		"command not found":      []byte("bash: go: command not found\n"),
		"random":                 randomBytes(4096),
		"utf16 garbage":          []byte("\xff\xfe{\x00\"\x00"),
		"failed go list -e json": []byte(`{"ImportPath": "example.com/x", "Name": "main", "Export": "x", "Error": {"Err": "no Go files"}}` + "\n"),
	}
	// count mismatch: the stream holds 12 packages but says 13.
	cases["count mismatch"] = append(listJSON(t, shopGraph[1:], false), []byte(fmt.Sprintf("{\"TestinprodEnd\":{\"Packages\":%d}}\n", len(shopGraph)))...)
	for name, data := range cases {
		if _, _, err := parseList(name, data); !isUntrusted(err) {
			t.Errorf("%s: err = %v, want untrusted", name, err)
		}
	}
}

func TestParseListRefusesNotCompiled(t *testing.T) {
	data := bytes.ReplaceAll(listJSON(t, shopGraph, true), []byte(`"Export": "/cache/fmt",`), nil)
	if _, _, err := parseList("x", data); !isUntrusted(err) || !strings.Contains(err.Error(), "weren't compiled") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseListRefusesIncomplete(t *testing.T) {
	data := bytes.Replace(listJSON(t, shopGraph, true), []byte(`"Incomplete": false`), []byte(`"Incomplete": true`), 1)
	if _, _, err := parseList("x", data); !isUntrusted(err) {
		t.Fatalf("err = %v", err)
	}
}

// Every cut of a list with an end marker is refused, or, when it falls
// between two packages, loses the end marker, which run reports as TP901.
func TestParseListEveryCut(t *testing.T) {
	data := listJSON(t, shopGraph, true)
	for i := 0; i < len(data); i++ {
		_, end, err := parseList("cut", data[:i])
		if err == nil && end != nil {
			t.Fatalf("cut at %d of %d was accepted with an end marker", i, len(data))
		}
		if err != nil && !isUntrusted(err) {
			t.Fatalf("cut at %d: %v", i, err)
		}
	}
	if _, _, err := parseList("whole", data); err != nil {
		t.Fatal(err)
	}
}

func TestFindPclntab(t *testing.T) {
	d := append(randomBytes(100), 0xf1, 0xff, 0xff, 0xff, 0, 0, 1, 8, 9, 9)
	if p := findPclntab(d); p == nil || len(p) != 10 {
		t.Fatalf("findPclntab = %v", p)
	}
	if p := findPclntab([]byte{0xf1, 0xff, 0xff, 0xff, 1, 0, 1, 8}); p != nil {
		t.Fatal("matched a header with nonzero padding")
	}
}

func TestMultiFlag(t *testing.T) {
	var m multiFlag
	if err := m.Set("a/..., b"); err != nil || len(m) != 2 {
		t.Fatalf("%v %v", m, err)
	}
	if err := m.Set("a/.../b"); err == nil {
		t.Fatal("accepted ... in the middle")
	}
}

func randomBytes(n int) []byte {
	r := rand.New(rand.NewSource(1))
	b := make([]byte, n)
	r.Read(b)
	return b
}

// A module replaced by a local folder is the user's code, so its imports of
// test code are errors, not dependency warnings.
func TestLocalReplaceIsInModule(t *testing.T) {
	data := `{"ImportPath": "testing", "Name": "testing", "Standard": true, "DepOnly": true, "Export": "x"}
{"ImportPath": "example.com/shop/signer/ekm", "Name": "ekm", "DepOnly": true, "Export": "x", "Imports": ["testing"],
 "Module": {"Path": "example.com/shop/signer", "Version": "v0.0.0-1", "Replace": {"Path": "./signer"}}}
{"ImportPath": "example.com/lib", "Name": "lib", "DepOnly": true, "Export": "x", "Imports": ["testing"],
 "Module": {"Path": "example.com/lib", "Version": "v1.0.0", "Replace": {"Path": "example.com/fork", "Version": "v1.0.1"}}}
{"ImportPath": "example.com/shop/cmd/api", "Name": "main", "Export": "x", "Imports": ["example.com/shop/signer/ekm", "example.com/lib"],
 "Module": {"Path": "example.com/shop", "Main": true}}
`
	pkgs, _, err := parseList("x", []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := analyzeList(pkgs, classifier{})
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(findingKeys(rep), "\n")
	want := "TP101 example.com/shop/signer/ekm -> testing\nTP201 example.com/lib -> testing"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if rep.Findings[1].Module != "example.com/lib@v1.0.0 => example.com/fork@v1.0.1" {
		t.Errorf("module = %q", rep.Findings[1].Module)
	}
}
