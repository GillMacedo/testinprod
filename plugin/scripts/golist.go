package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
)

// listFields are the fields testinprod asks go list for. --list files must
// be written with the same command, shown by listCommand.
const listFields = "ImportPath,Name,Standard,DepOnly,Module,Imports,GoFiles,CgoFiles,Dir,Export,Error,DepsErrors,Incomplete"

type listModule struct {
	Path    string
	Version string
	Main    bool
	Dir     string
	Replace *listModule
}

type listError struct {
	ImportStack []string
	Pos         string
	Err         string
}

type listPackage struct {
	ImportPath string
	Name       string
	Standard   bool
	DepOnly    bool
	Module     *listModule
	Imports    []string
	GoFiles    []string
	CgoFiles   []string
	Dir        string
	Export     string
	Error      *listError
	DepsErrors []*listError
	Incomplete bool

	// TestinprodEnd is set only on the last object of a file written by
	// --save. It isn't a package.
	TestinprodEnd *listEnd `json:",omitempty"`
}

// listEnd closes a file written by --save, so that a file cut between two
// packages can be told apart from a complete one.
type listEnd struct {
	Packages int
	GOOS     string
	GOARCH   string
	Tags     string `json:",omitempty"`
}

// untrusted is an error that means the input can't be used, so there is no
// result. It exits 3.
type untrusted struct{ msg string }

func (u *untrusted) Error() string { return u.msg }

func refuse(format string, args ...any) error {
	return &untrusted{fmt.Sprintf(format, args...)}
}

func listCommand(tags string, patterns []string) []string {
	args := []string{"go", "list", "-e", "-export", "-deps", "-json=" + listFields}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	return append(args, patterns...)
}

// runGoList runs go list in dir. It compiles every package (-export), as go
// build would, so code that doesn't compile is reported. It never runs the
// code.
type goTarget struct {
	dir, tags, goos, goarch, save string
}

func (e *listEnd) platform() string {
	s := "GOOS=" + e.GOOS + " GOARCH=" + e.GOARCH
	if e.Tags != "" {
		s += " -tags " + e.Tags
	}
	return s
}

func (t goTarget) env() []string {
	env := os.Environ()
	if t.goos != "" {
		env = append(env, "GOOS="+t.goos)
	}
	if t.goarch != "" {
		env = append(env, "GOARCH="+t.goarch)
	}
	return env
}

func runGoList(t goTarget, patterns []string) ([]byte, *listEnd, error) {
	dir := t.dir
	args := listCommand(t.tags, patterns)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = t.env()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	errText := strings.TrimSpace(stderr.String())
	if err != nil {
		if errText == "" {
			errText = err.Error()
		}
		return nil, nil, refuse("go list failed in %s: %s", dir, firstLines(errText, 6))
	}
	for _, line := range strings.Split(errText, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "go: downloading ") || strings.HasPrefix(line, "go: finding ") || strings.HasPrefix(line, "go: extracting ") {
			continue
		}
		if strings.HasPrefix(line, "go: ") || strings.Contains(line, "matched no packages") {
			return nil, nil, refuse("go list in %s: %s", dir, firstLines(errText, 6))
		}
	}
	end := &listEnd{GOOS: "?", GOARCH: "?", Tags: t.tags}
	envCmd := exec.Command("go", "env", "GOOS", "GOARCH")
	envCmd.Dir = dir
	envCmd.Env = t.env()
	out, err := envCmd.Output()
	if err == nil {
		f := strings.Fields(string(out))
		if len(f) == 2 {
			end.GOOS, end.GOARCH = f[0], f[1]
		}
	}
	return stdout.Bytes(), end, nil
}

// saveList writes go list output and an end marker to name.
func saveList(name string, data []byte, end *listEnd) error {
	b, err := json.Marshal(map[string]*listEnd{"TestinprodEnd": end})
	if err != nil {
		return err
	}
	out := append(append(append([]byte{}, bytes.TrimRight(data, "\n")...), '\n'), b...)
	return os.WriteFile(name, append(out, '\n'), 0o644)
}

func firstLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = append(lines[:n], fmt.Sprintf("(%d more lines)", len(lines)-n))
	}
	return strings.Join(lines, "\n  ")
}

// failedCommandPrefixes are how the output of a failed go, shell or CI
// command usually starts. A --list file or a binary that starts like this
// holds an error message, not data.
var failedCommandPrefixes = []string{
	"go: ", "# ", "panic:", "fatal error:", "error:", "Error:", "ERROR", "FAIL", "can't load package",
	"pattern ", "no Go files", "cannot find", "warning:", "flag provided but not defined", "usage:", "Usage:",
	"sh:", "bash:", "/bin/sh:", "exec:", "open ", "stat ", "command not found", "permission denied",
}

func looksLikeFailedCommand(data []byte) (string, bool) {
	s := strings.TrimLeft(string(data[:min(len(data), 300)]), " \t\r\n")
	first := s
	if i := strings.IndexByte(first, '\n'); i >= 0 {
		first = first[:i]
	}
	for _, p := range failedCommandPrefixes {
		if strings.HasPrefix(s, p) {
			return quoteExcerpt(first), true
		}
	}
	if strings.Contains(first, ": command not found") || strings.Contains(first, "No such file or directory") {
		return quoteExcerpt(first), true
	}
	return "", false
}

func quoteExcerpt(s string) string {
	if len(s) > 80 {
		s = s[:80] + "..."
	}
	return fmt.Sprintf("%q", s)
}

// parseList reads the output of listCommand: a stream of JSON objects. It
// refuses empty, garbage and cut-off streams, failed command output,
// packages with errors, and streams that miss a package another one
// imports.
func parseList(name string, data []byte) ([]*listPackage, *listEnd, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil, refuse("%s is empty. Run %s again and keep its output", name, strings.Join(listCommand("", []string{"PACKAGES"}), " "))
	}
	if ex, ok := looksLikeFailedCommand(data); ok {
		return nil, nil, refuse("%s starts like the output of a failed command, not go list -json: %s", name, ex)
	}
	if !bytes.HasPrefix(bytes.TrimLeft(data, " \t\r\n"), []byte("{")) {
		return nil, nil, refuse("%s isn't go list -json output: it starts with %s", name, quoteExcerpt(firstLine(data)))
	}
	if !bytes.HasSuffix(bytes.TrimRight(data, " \t\r"), []byte("}\n")) {
		return nil, nil, refuse("%s doesn't end with a newline after the last package, so it looks cut off", name)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var pkgs []*listPackage
	var end *listEnd
	seen := map[string]bool{}
	for {
		p := new(listPackage)
		err := dec.Decode(p)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, refuse("%s isn't complete go list -json output (package %d: %v). If go list was cut off or failed, run it again", name, len(pkgs)+1, err)
		}
		if p.TestinprodEnd != nil {
			end = p.TestinprodEnd
			if dec.More() {
				return nil, nil, refuse("%s has data after its end marker. Pass the file testinprod --save wrote, unchanged", name)
			}
			if end.Packages != len(pkgs) {
				return nil, nil, refuse("%s should hold %d packages and holds %d, so it was cut or edited. Run testinprod --save again", name, end.Packages, len(pkgs))
			}
			continue
		}
		if end != nil {
			return nil, nil, refuse("%s has data after its end marker. Pass the file testinprod --save wrote, unchanged", name)
		}
		if p.ImportPath == "" || p.Name == "" && p.Error == nil {
			return nil, nil, refuse("%s has a package with no ImportPath or Name (package %d), so it wasn't written by %s", name, len(pkgs)+1, strings.Join(listCommand("", []string{"PACKAGES"}), " "))
		}
		if seen[p.ImportPath] {
			return nil, nil, refuse("%s lists %s twice. Pass the output of one go list run", name, p.ImportPath)
		}
		seen[p.ImportPath] = true
		pkgs = append(pkgs, p)
	}
	if len(pkgs) == 0 {
		return nil, nil, refuse("%s has no packages", name)
	}
	if err := checkComplete(name, pkgs); err != nil {
		return nil, nil, err
	}
	return pkgs, end, nil
}

func firstLine(data []byte) string {
	s := strings.TrimLeft(string(data[:min(len(data), 200)]), " \t\r\n")
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

// checkComplete refuses package errors, packages that weren't compiled, and
// imports with no package in the stream.
func checkComplete(name string, pkgs []*listPackage) error {
	byPath := map[string]*listPackage{}
	for _, p := range pkgs {
		byPath[p.ImportPath] = p
	}
	var errs []string
	for _, p := range pkgs {
		if p.Error != nil {
			errs = append(errs, describeListError(p.ImportPath, p.Error))
		}
	}
	if len(errs) == 0 {
		for _, p := range pkgs {
			if p.Incomplete || len(p.DepsErrors) > 0 {
				msg := p.ImportPath + ": incomplete"
				if len(p.DepsErrors) > 0 {
					msg = describeListError(p.ImportPath, p.DepsErrors[0])
				}
				errs = append(errs, msg)
			}
		}
	}
	if len(errs) > 0 {
		sort.Strings(errs)
		return refuse("go list reported errors, so the build is broken and the package graph can't be trusted (%s):\n  %s", name, firstLines(strings.Join(errs, "\n"), 8))
	}
	var notCompiled []string
	for _, p := range pkgs {
		if p.Export == "" && p.ImportPath != "unsafe" && !(p.Name == "main" && !p.DepOnly) {
			notCompiled = append(notCompiled, p.ImportPath)
		}
	}
	if len(notCompiled) > 0 {
		return refuse("%s has %d packages that weren't compiled (no Export), starting with %s. Use go list -export, as in: %s", name, len(notCompiled), notCompiled[0], strings.Join(listCommand("", []string{"PACKAGES"}), " "))
	}
	var missing []string
	for _, p := range pkgs {
		for _, imp := range p.Imports {
			if imp == "C" {
				continue
			}
			if byPath[imp] == nil {
				missing = append(missing, p.ImportPath+" imports "+imp)
			}
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return refuse("%s is missing %d imported packages (%s), so it was cut off or written without -deps", name, len(missing), missing[0])
	}
	return nil
}

func describeListError(pkg string, e *listError) string {
	msg := strings.TrimSpace(e.Err)
	msg = strings.Join(strings.Fields(msg), " ")
	if len(msg) > 200 {
		msg = msg[:200] + "..."
	}
	if e.Pos != "" && !strings.Contains(msg, e.Pos) {
		return pkg + ": " + e.Pos + ": " + msg
	}
	return pkg + ": " + msg
}

func readListFile(name string) ([]*listPackage, *listEnd, error) {
	st, err := os.Stat(name)
	if err != nil {
		return nil, nil, refuse("can't read %s: %v", name, err)
	}
	if st.IsDir() {
		return nil, nil, refuse("%s is a folder. --list takes the file go list -json wrote", name)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, nil, refuse("can't read %s: %v", name, err)
	}
	return parseList(name, data)
}
