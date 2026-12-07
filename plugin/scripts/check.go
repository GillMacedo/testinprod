package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type finding struct {
	Code      string   `json:"code"`
	Level     string   `json:"level"`
	Importer  string   `json:"importer,omitempty"`
	Module    string   `json:"module,omitempty"`
	Package   string   `json:"package"`
	Why       string   `json:"why"`
	File      string   `json:"file,omitempty"`
	Line      int      `json:"line,omitempty"`
	Programs  []string `json:"programs"`
	Chain     []string `json:"chain,omitempty"`
	BringsIn  []string `json:"bringsIn,omitempty"`
	Functions int      `json:"functions,omitempty"`
	Fix       string   `json:"fix"`
}

type report struct {
	Source    string    `json:"source"`
	Platform  string    `json:"platform"`
	Programs  []string  `json:"programs"`
	Linked    int       `json:"linkedPackages"`
	Findings  []finding `json:"findings"`
	Notes     []string  `json:"notes,omitempty"`
	ScopeNote string    `json:"scope"`
}

func levelRank(l string) int {
	if l == "error" {
		return 0
	}
	return 1
}

func sortFindings(fs []finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if levelRank(a.Level) != levelRank(b.Level) {
			return levelRank(a.Level) < levelRank(b.Level)
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.Importer != b.Importer {
			return a.Importer < b.Importer
		}
		return a.Package < b.Package
	})
}

// analyzeList finds every import edge where code that isn't test code
// imports test code, in the packages linked into each main package that
// was asked for (not DepOnly).
func analyzeList(pkgs []*listPackage, cl classifier) (*report, error) {
	byPath := map[string]*listPackage{}
	for _, p := range pkgs {
		byPath[p.ImportPath] = p
	}
	var mains []string
	for _, p := range pkgs {
		if p.Name == "main" && !p.DepOnly {
			mains = append(mains, p.ImportPath)
		}
	}
	sort.Strings(mains)
	if len(mains) == 0 {
		return nil, refuse("no main package among the packages asked for, so there is no program to check. Pass the program's package, such as ./cmd/server, or ./... for every program in the module")
	}

	// parent[m][p] is the package that imports p on a shortest path from m.
	parent := map[string]map[string]string{}
	linked := map[string]bool{}
	for _, m := range mains {
		par := map[string]string{m: ""}
		queue := []string{m}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			linked[cur] = true
			for _, imp := range byPath[cur].Imports {
				if imp == "C" || byPath[imp] == nil {
					continue
				}
				if _, ok := par[imp]; !ok {
					par[imp] = cur
					queue = append(queue, imp)
				}
			}
		}
		parent[m] = par
	}

	lastElems := map[string]bool{}
	for _, p := range pkgs {
		lastElems[strings.ToLower(path0(p.ImportPath))] = true
	}
	hasPackage := func(name string) bool { return lastElems[name] }
	class := map[string]classification{}
	isTest := func(path string) bool {
		if c, ok := class[path]; ok {
			return c.Kind != ""
		}
		p := byPath[path]
		c, ok := cl.classify(path, p.Standard, inMainModule(p), hasPackage)
		if !ok {
			c = classification{}
		}
		class[path] = c
		return ok
	}
	allowed := func(path string) bool { return matchAny(cl.allow, path) }

	var linkedList []string
	for p := range linked {
		linkedList = append(linkedList, p)
	}
	sort.Strings(linkedList)

	var findings []finding
	for _, imp := range linkedList {
		ip := byPath[imp]
		if isTest(imp) || allowed(imp) {
			continue
		}
		for _, t := range ip.Imports {
			if byPath[t] == nil || !isTest(t) {
				continue
			}
			c := class[t]
			f := finding{Importer: imp, Package: t, Why: c.Why}
			inModule := inMainModule(ip)
			switch {
			case c.Kind == "deny":
				f.Code, f.Level = "TP103", "error"
			case inModule && c.Kind == "known":
				f.Code, f.Level = "TP101", "error"
			case inModule && c.Kind == "name":
				// Filled in below, once BringsIn is known.
				f.Code, f.Level = "TP104", "warn"
			default:
				// A dependency imports a known test package. Name rules
				// don't apply outside the main module.
				f.Code, f.Level = "TP201", "warn"
			}
			if !inModule {
				f.Module = moduleString(ip)
			}
			for _, m := range mains {
				if _, ok := parent[m][imp]; ok {
					f.Programs = append(f.Programs, m)
				}
			}
			f.Chain = append(chainTo(parent[f.Programs[0]], imp), t)
			f.File, f.Line = importPos(ip, t)
			f.BringsIn = bringsIn(byPath, t, isTest)
			if f.Code == "TP104" {
				for _, b := range f.BringsIn {
					if class[b].Kind == "known" || class[b].Kind == "deny" {
						f.Code, f.Level = "TP102", "error"
						break
					}
				}
			}
			f.Fix = fixFor(f, inModule)
			findings = append(findings, f)
		}
	}
	sortFindings(findings)
	return &report{Programs: mains, Linked: len(linked), Findings: findings}, nil
}

// inMainModule reports whether p is code the user edits: the main module,
// a go.work module, or a module replaced by a local folder.
func inMainModule(p *listPackage) bool {
	if p.Module == nil {
		return !p.Standard
	}
	return p.Module.Main || isLocalReplace(p.Module)
}

func isLocalReplace(m *listModule) bool {
	return m.Replace != nil && m.Replace.Version == ""
}

func moduleString(p *listPackage) string {
	if p.Standard {
		return "std"
	}
	if p.Module == nil {
		return ""
	}
	m := p.Module
	s := m.Path
	if m.Version != "" {
		s += "@" + m.Version
	}
	if m.Replace != nil {
		s += " => " + m.Replace.Path
		if m.Replace.Version != "" {
			s += "@" + m.Replace.Version
		}
	}
	return s
}

func chainTo(par map[string]string, p string) []string {
	var rev []string
	for cur := p; cur != ""; cur = par[cur] {
		rev = append(rev, cur)
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// bringsIn lists the other test packages linked through t.
func bringsIn(byPath map[string]*listPackage, t string, isTest func(string) bool) []string {
	seen := map[string]bool{t: true}
	queue := []string{t}
	var out []string
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, imp := range byPath[cur].Imports {
			if seen[imp] || byPath[imp] == nil {
				continue
			}
			seen[imp] = true
			queue = append(queue, imp)
			if isTest(imp) {
				out = append(out, imp)
			}
		}
	}
	sort.Strings(out)
	return out
}

// importPos finds the import of t in p's source files. It returns no
// position when the files can't be read, as with a --list file from
// another machine.
func importPos(p *listPackage, t string) (string, int) {
	if p.Dir == "" {
		return "", 0
	}
	files := append(append([]string{}, p.GoFiles...), p.CgoFiles...)
	sort.Strings(files)
	fset := token.NewFileSet()
	for _, name := range files {
		full := filepath.Join(p.Dir, name)
		f, err := parser.ParseFile(fset, full, nil, parser.ImportsOnly)
		if err != nil {
			continue
		}
		for _, spec := range f.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			if path == t || "vendor/"+path == t || strings.HasSuffix(t, "/vendor/"+path) {
				return displayFile(p, full), fset.Position(spec.Pos()).Line
			}
		}
	}
	return "", 0
}

// displayFile shows files of the main module relative to the working
// folder, and files of dependencies as module@version/path, so the output
// doesn't depend on where the module cache is.
func displayFile(p *listPackage, full string) string {
	if p.Module != nil && !p.Module.Main && !isLocalReplace(p.Module) && p.Module.Dir != "" {
		if rel, err := filepath.Rel(p.Module.Dir, full); err == nil && !strings.HasPrefix(rel, "..") {
			m := p.Module
			if m.Replace != nil {
				m = m.Replace
			}
			v := m.Path
			if m.Version != "" {
				v += "@" + m.Version
			}
			return v + "/" + filepath.ToSlash(rel)
		}
	}
	if p.Standard {
		if i := strings.Index(filepath.ToSlash(full), "/src/"); i >= 0 {
			return "$GOROOT" + filepath.ToSlash(full)[i:]
		}
	}
	return displayPath(full)
}

func displayPath(p string) string {
	wd, err := os.Getwd()
	if err != nil {
		return p
	}
	rel, err := filepath.Rel(wd, p)
	if err != nil || strings.HasPrefix(rel, "..") {
		return p
	}
	return filepath.ToSlash(rel)
}

func fixFor(f finding, inModule bool) string {
	if !inModule {
		return "The import is in a dependency. Check for a newer version that moved it to a _test.go file, report it upstream, or stop using " + f.Importer + ". If the cost is acceptable, pass --allow " + f.Package + "."
	}
	if f.Code == "TP102" || f.Code == "TP104" {
		return "If " + f.Package + " is only for tests, import it from _test.go files only. If it is production code, pass --allow " + f.Package + "."
	}
	if f.File == "" {
		return "Move the code that imports " + f.Package + " into _test.go files, or into a package that only _test.go files import."
	}
	file := filepath.Base(f.File)
	if f.Code == "TP103" {
		return "Remove the import from " + file + ", or move the code that needs it into a _test.go file or a package only tests import."
	}
	return "If only this package's tests use " + file + ", rename it to " + strings.TrimSuffix(file, ".go") + "_test.go. If tests in other packages use it, move it to a package that only _test.go files import, such as " + path0(f.Importer) + "test."
}

func path0(importPath string) string {
	i := strings.LastIndex(importPath, "/")
	return importPath[i+1:]
}
