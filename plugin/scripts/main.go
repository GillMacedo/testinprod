// Command testinprod finds test code linked into Go programs: the testing
// package, httptest, testify, gomock, Testcontainers, mocks and test
// helpers that non-test files import. It reads the package graph from go
// list, or the functions in a compiled binary, and prints the import to
// change.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const version = "0.1.0"

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }
func (m *multiFlag) Set(s string) error {
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.Contains(p, "...") && !strings.HasSuffix(p, "/...") || strings.Count(p, "...") > 1 {
			return fmt.Errorf("pattern %q: only a trailing /... is supported", p)
		}
		*m = append(*m, p)
	}
	return nil
}

const usage = `testinprod finds test code linked into Go programs.

Usage:
  testinprod [flags] [PACKAGES...]      run go list on PACKAGES (default ./...) and check every main package
  testinprod [flags] --list FILE        check the saved output of:
                                        go list -e -export -deps -json=` + listFields + ` PACKAGES
  testinprod [flags] --binary FILE...   check compiled Go programs

Flags:
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("testinprod", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var allow, deny multiFlag
	dir := fs.String("dir", ".", "folder to run go list in")
	tags := fs.String("tags", "", "build tags for go list, as the production build uses them")
	goos := fs.String("goos", "", "GOOS to check, such as linux (default: go env GOOS)")
	goarch := fs.String("goarch", "", "GOARCH to check, such as amd64 (default: go env GOARCH)")
	list := fs.String("list", "", "read a file written by --save, or go list -json output, instead of running go list")
	save := fs.String("save", "", "also write the go list output to this file, for --list later")
	binaryMode := fs.Bool("binary", false, "the arguments are compiled Go programs")
	format := fs.String("format", "text", "output format: text or json")
	failOn := fs.String("fail-on", "warn", "exit 1 on findings at this level: warn, error or never")
	showVersion := fs.Bool("version", false, "print the version")
	fs.Var(&allow, "allow", "accept a package, or a path ending in /..., and what only it brings in (repeatable)")
	fs.Var(&deny, "deny", "also report a package, or a path ending in /..., as test code (repeatable)")
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
		fmt.Fprint(stderr, "\nExit codes: 0 clean, 1 findings at the --fail-on level, 2 bad options, 3 input that can't be trusted (no result).\n")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, "testinprod", version)
		return 0
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "testinprod: --format must be text or json, not %q\n", *format)
		return 2
	}
	if *failOn != "warn" && *failOn != "error" && *failOn != "never" {
		fmt.Fprintf(stderr, "testinprod: --fail-on must be warn, error or never, not %q\n", *failOn)
		return 2
	}
	rest := fs.Args()
	for _, a := range rest {
		if strings.HasPrefix(a, "-") {
			fmt.Fprintf(stderr, "testinprod: flags go before packages and files: %q\n", a)
			return 2
		}
	}
	if *save != "" && (*list != "" || *binaryMode) {
		fmt.Fprintln(stderr, "testinprod: --save applies only when testinprod runs go list")
		return 2
	}
	if *list != "" && *binaryMode {
		fmt.Fprintln(stderr, "testinprod: use --list or --binary, not both")
		return 2
	}
	if *list != "" && len(rest) > 0 {
		fmt.Fprintln(stderr, "testinprod: --list reads one file and takes no packages")
		return 2
	}
	if *binaryMode && len(rest) == 0 {
		fmt.Fprintln(stderr, "testinprod: --binary needs at least one file")
		return 2
	}
	if (*list != "" || *binaryMode) && (*tags != "" || *dir != "." || *goos != "" || *goarch != "") {
		fmt.Fprintln(stderr, "testinprod: --dir, --tags, --goos and --goarch apply only when testinprod runs go list")
		return 2
	}
	cl := classifier{allow: allow, deny: deny}

	target := goTarget{dir: *dir, tags: *tags, goos: *goos, goarch: *goarch, save: *save}
	rep, err := check(cl, *list, *binaryMode, target, rest)
	if err != nil {
		var u *untrusted
		if errors.As(err, &u) {
			if *format == "json" {
				enc := json.NewEncoder(stdout)
				enc.SetIndent("", "  ")
				enc.Encode(map[string]any{"untrusted": true, "error": u.msg})
			} else {
				fmt.Fprintln(stdout, "testinprod: can't trust this input, so there is no result.")
				fmt.Fprintln(stdout, u.msg)
			}
			return 3
		}
		fmt.Fprintln(stderr, "testinprod:", err)
		return 3
	}
	if *format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if rep.Findings == nil {
			rep.Findings = []finding{}
		}
		enc.Encode(rep)
	} else {
		printText(stdout, rep)
	}
	switch *failOn {
	case "never":
		return 0
	case "error":
		for _, f := range rep.Findings {
			if f.Level == "error" {
				return 1
			}
		}
		return 0
	}
	if len(rep.Findings) > 0 {
		return 1
	}
	return 0
}

func check(cl classifier, list string, binaryMode bool, t goTarget, rest []string) (*report, error) {
	if binaryMode {
		var bins []*binaryInfo
		for _, name := range rest {
			b, err := readBinary(name)
			if err != nil {
				return nil, err
			}
			bins = append(bins, b)
		}
		rep := analyzeBinaries(bins, cl)
		rep.Source = "functions in the compiled programs"
		rep.ScopeNote = "testinprod read the functions linked into these files. Code the linker removed, or inlined everywhere, isn't counted."
		return rep, nil
	}
	var (
		pkgs     []*listPackage
		err      error
		source   string
		platform string
	)
	var notes []string
	if list != "" {
		var end *listEnd
		pkgs, end, err = readListFile(list)
		source = list
		if end != nil {
			platform = end.platform()
		} else if err == nil {
			notes = append(notes, "no end marker")
		}
	} else {
		patterns := rest
		if len(patterns) == 0 {
			patterns = []string{"./..."}
		}
		st, statErr := os.Stat(t.dir)
		if statErr != nil || !st.IsDir() {
			return nil, refuse("--dir %s isn't a folder", t.dir)
		}
		var data []byte
		var end *listEnd
		data, end, err = runGoList(t, patterns)
		if err == nil {
			pkgs, _, err = parseList("go list in "+t.dir, data)
		}
		if err == nil {
			platform = end.platform()
			if t.save != "" {
				end.Packages = len(pkgs)
				if werr := saveList(t.save, data, end); werr != nil {
					return nil, fmt.Errorf("writing %s: %v", t.save, werr)
				}
			}
		}
		source = "go list " + strings.Join(patterns, " ")
	}
	if err != nil {
		return nil, err
	}
	rep, err := analyzeList(pkgs, cl)
	if err != nil {
		return nil, err
	}
	rep.Source = source
	rep.Platform = platform
	if len(notes) > 0 {
		rep.Findings = append(rep.Findings, finding{
			Code: "TP901", Level: "error", Package: list,
			Why:      "a list with no end marker from testinprod --save, so a cut between two packages can't be detected and programs may be missing",
			Programs: rep.Programs,
			Fix:      "Write the list with testinprod --save FILE, or run testinprod on the source.",
		})
		sortFindings(rep.Findings)
	}
	rep.ScopeNote = "testinprod checked the packages linked for this platform and these build tags. Other GOOS, GOARCH or tags can link other packages."
	return rep, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func printText(w io.Writer, rep *report) {
	where := rep.Source
	if rep.Platform != "" {
		where += ", " + rep.Platform
	}
	fmt.Fprintf(w, "testinprod: %s (%s)\n", plural(len(rep.Programs), "program", "programs"), where)
	for _, p := range rep.Programs {
		fmt.Fprintf(w, "  %s\n", p)
	}
	for _, f := range rep.Findings {
		fmt.Fprintln(w)
		loc := ""
		if f.File != "" {
			loc = fmt.Sprintf("%s:%d  ", f.File, f.Line)
		}
		if f.Code == "TP901" {
			fmt.Fprintf(w, "%s %s %s is %s.\n", strings.ToUpper(f.Level), f.Code, f.Package, f.Why)
			fmt.Fprintf(w, "  Fix: %s\n", f.Fix)
			continue
		}
		if f.Importer != "" {
			fmt.Fprintf(w, "%s %s %s%s imports %s\n", strings.ToUpper(f.Level), f.Code, loc, f.Importer, f.Package)
		} else {
			fmt.Fprintf(w, "%s %s %s is linked into %s (%s)\n", strings.ToUpper(f.Level), f.Code, f.Package, strings.Join(f.Programs, ", "), plural(f.Functions, "function", "functions"))
		}
		fmt.Fprintf(w, "  %s is %s.\n", f.Package, f.Why)
		if f.Module != "" && f.Module != "std" {
			fmt.Fprintf(w, "  Module: %s\n", f.Module)
		}
		if f.Importer != "" {
			fmt.Fprintf(w, "  Linked into: %s\n", strings.Join(f.Programs, ", "))
			fmt.Fprintf(w, "  Chain: %s\n", strings.Join(f.Chain, " -> "))
		}
		if len(f.BringsIn) > 0 {
			shown := f.BringsIn
			more := ""
			if len(shown) > 6 {
				more = fmt.Sprintf(" and %d more", len(shown)-6)
				shown = shown[:6]
			}
			label := "Also brings in"
			if f.Importer == "" {
				label = "Also linked"
			}
			fmt.Fprintf(w, "  %s: %s%s\n", label, strings.Join(shown, ", "), more)
		}
		fmt.Fprintf(w, "  Fix: %s\n", f.Fix)
	}
	fmt.Fprintln(w)
	if len(rep.Findings) == 0 {
		fmt.Fprintf(w, "Result: no test code found in %s.\n", plural(len(rep.Programs), "program", "programs"))
	} else {
		errs, warns := 0, 0
		for _, f := range rep.Findings {
			if f.Level == "error" {
				errs++
			} else {
				warns++
			}
		}
		fmt.Fprintf(w, "Result: %s (%s, %s) where test code is linked into production programs.\n", plural(len(rep.Findings), "finding", "findings"), plural(errs, "error", "errors"), plural(warns, "warning", "warnings"))
	}
	fmt.Fprintln(w, rep.ScopeNote)
}
