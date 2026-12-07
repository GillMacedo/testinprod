package main

import (
	"bytes"
	"debug/buildinfo"
	"debug/elf"
	"debug/gosym"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"os"
	"sort"
	"strings"
)

// binaryInfo is what testinprod reads from a compiled Go program: its build
// information and the package of every function in its pclntab, which
// survives stripping with -ldflags=-s.
type binaryInfo struct {
	Name     string
	Main     string
	Platform string
	GoVer    string
	Packages map[string]int // package path -> functions linked
	Modules  map[string]string
	ModPath  string // the main module's path
}

var pclntabMagics = [][]byte{
	{0xf1, 0xff, 0xff, 0xff}, // Go 1.20 and later
	{0xf0, 0xff, 0xff, 0xff}, // Go 1.18 and 1.19
}

func readBinary(name string) (*binaryInfo, error) {
	st, err := os.Stat(name)
	if err != nil {
		return nil, refuse("can't read %s: %v", name, err)
	}
	if st.IsDir() {
		return nil, refuse("%s is a folder. --binary takes a compiled Go program", name)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, refuse("can't read %s: %v", name, err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, refuse("%s is empty. If go build wrote it, the build failed or was cut short. Build it again", name)
	}
	if ex, ok := looksLikeFailedCommand(data); ok {
		return nil, refuse("%s starts like the output of a failed command, not a program: %s", name, ex)
	}

	var (
		textAddr uint64
		pcln     []byte
		format   string
	)
	switch {
	case bytes.HasPrefix(data, []byte("\x7fELF")):
		format = "ELF"
		textAddr, pcln, err = elfTables(data)
	case isMachO(data):
		format = "Mach-O"
		textAddr, pcln, err = machoTables(data)
	case bytes.HasPrefix(data, []byte("MZ")):
		format = "PE"
		textAddr, pcln, err = peTables(data)
	default:
		return nil, refuse("%s isn't an ELF, Mach-O or PE program (it starts with %s)", name, quoteExcerpt(string(data[:min(16, len(data))])))
	}
	if err != nil {
		return nil, refuse("%s is a %s file that can't be read completely (%v), so it is cut off or damaged. Build it again", name, format, err)
	}
	bi, err := buildinfo.Read(bytes.NewReader(data))
	if err != nil {
		return nil, refuse("%s has no Go build information (%v). It isn't a Go program, was built before Go 1.18, or is cut off", name, err)
	}
	if pcln == nil {
		return nil, refuse("%s has no function table that testinprod can find, so its packages can't be listed", name)
	}
	tab, err := gosym.NewTable(nil, gosym.NewLineTable(pcln, textAddr))
	if err != nil || len(tab.Funcs) == 0 {
		return nil, refuse("%s has a function table that can't be read (%v), so it is cut off or damaged", name, err)
	}
	info := &binaryInfo{Name: name, Main: bi.Path, GoVer: bi.GoVersion, Packages: map[string]int{}, Modules: map[string]string{}, ModPath: bi.Main.Path}
	hasMain := false
	for _, fn := range tab.Funcs {
		pkg := fn.PackageName()
		if pkg == "" || strings.ContainsAny(pkg, ":") {
			continue
		}
		info.Packages[pkg]++
		if fn.Name == "main.main" {
			hasMain = true
		}
	}
	if !hasMain {
		return nil, refuse("%s has no main.main function, so it isn't a Go program or its function table is damaged", name)
	}
	var goos, goarch string
	for _, s := range bi.Settings {
		switch s.Key {
		case "GOOS":
			goos = s.Value
		case "GOARCH":
			goarch = s.Value
		}
	}
	info.Platform = "GOOS=" + goos + " GOARCH=" + goarch
	for _, d := range bi.Deps {
		v := d.Version
		if d.Replace != nil {
			v += " => " + d.Replace.Path + "@" + d.Replace.Version
		}
		info.Modules[d.Path] = v
	}
	return info, nil
}

func isMachO(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	le := binary.LittleEndian.Uint32(data)
	be := binary.BigEndian.Uint32(data)
	return le == macho.Magic32 || le == macho.Magic64 || be == macho.Magic32 || be == macho.Magic64
}

func fits(size int, off, n uint64) bool {
	return off <= uint64(size) && n <= uint64(size)-off
}

func elfTables(data []byte) (uint64, []byte, error) {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return 0, nil, err
	}
	for _, p := range f.Progs {
		if !fits(len(data), p.Off, p.Filesz) {
			return 0, nil, fmt.Errorf("segment at offset %d ends past the end of the file", p.Off)
		}
	}
	for _, s := range f.Sections {
		if s.Type != elf.SHT_NOBITS && s.Type != elf.SHT_NULL && !fits(len(data), s.Offset, s.FileSize) {
			return 0, nil, fmt.Errorf("section %s ends past the end of the file", s.Name)
		}
	}
	var text uint64
	if s := f.Section(".text"); s != nil {
		text = s.Addr
	}
	if s := f.Section(".gopclntab"); s != nil {
		d, err := s.Data()
		return text, d, err
	}
	for _, name := range []string{".data.rel.ro", ".rodata"} {
		if s := f.Section(name); s != nil {
			d, err := s.Data()
			if err != nil {
				return 0, nil, err
			}
			return text, findPclntab(d), nil
		}
	}
	return text, nil, nil
}

func machoTables(data []byte) (uint64, []byte, error) {
	f, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		return 0, nil, err
	}
	for _, l := range f.Loads {
		if s, ok := l.(*macho.Segment); ok && !fits(len(data), s.Offset, s.Filesz) {
			return 0, nil, fmt.Errorf("segment %s ends past the end of the file", s.Name)
		}
	}
	var text uint64
	if s := f.Section("__text"); s != nil {
		text = s.Addr
	}
	if s := f.Section("__gopclntab"); s != nil {
		d, err := s.Data()
		return text, d, err
	}
	return text, nil, nil
}

func peTables(data []byte) (uint64, []byte, error) {
	f, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		return 0, nil, err
	}
	var imageBase uint64
	switch oh := f.OptionalHeader.(type) {
	case *pe.OptionalHeader32:
		imageBase = uint64(oh.ImageBase)
	case *pe.OptionalHeader64:
		imageBase = oh.ImageBase
	}
	for _, s := range f.Sections {
		if !fits(len(data), uint64(s.Offset), uint64(s.Size)) {
			return 0, nil, fmt.Errorf("section %s ends past the end of the file", s.Name)
		}
	}
	var text uint64
	if s := f.Section(".text"); s != nil {
		text = imageBase + uint64(s.VirtualAddress)
	}
	for _, name := range []string{".rdata", ".data"} {
		if s := f.Section(name); s != nil {
			d, err := s.Data()
			if err != nil {
				return 0, nil, err
			}
			if p := findPclntab(d); p != nil {
				return text, p, nil
			}
		}
	}
	return text, nil, nil
}

// findPclntab looks for the pclntab header in a data section, for files
// where it has no section of its own: the magic, two zero bytes, the
// instruction size quantum (1, 2 or 4) and the pointer size (4 or 8).
func findPclntab(d []byte) []byte {
	for _, magic := range pclntabMagics {
		off := 0
		for {
			i := bytes.Index(d[off:], magic)
			if i < 0 {
				break
			}
			i += off
			if i+8 <= len(d) && d[i+4] == 0 && d[i+5] == 0 && (d[i+6] == 1 || d[i+6] == 2 || d[i+6] == 4) && (d[i+7] == 4 || d[i+7] == 8) {
				return d[i:]
			}
			off = i + 1
		}
	}
	return nil
}

// analyzeBinaries classifies every package with code in the programs. A
// binary has no import graph, so findings name the package and its module
// but not the import that brought it in.
func analyzeBinaries(bins []*binaryInfo, cl classifier) *report {
	type agg struct {
		f     finding
		funcs int
	}
	byPkg := map[string]*agg{}
	linked := map[string]bool{}
	var programs, platforms []string
	for _, b := range bins {
		lastElems := map[string]bool{}
		for pkg := range b.Packages {
			lastElems[strings.ToLower(path0(pkg))] = true
		}
		hasPackage := func(name string) bool { return lastElems[name] }
		programs = append(programs, b.Name+" ("+b.Main+")")
		if !contains(platforms, b.Platform) {
			platforms = append(platforms, b.Platform)
		}
		for pkg, n := range b.Packages {
			linked[pkg] = true
			standard := b.isStd(pkg)
			c, ok := cl.classify(pkg, standard, b.inMainModule(pkg), hasPackage)
			if !ok {
				continue
			}
			// Report the outermost test package only: testify/assert/yaml
			// comes with testify/assert.
			a := byPkg[pkg]
			if a == nil {
				code, level := "TP301", "error"
				switch c.Kind {
				case "name":
					code, level = "TP302", "warn"
				case "deny":
					code = "TP303"
				}
				a = &agg{f: finding{Code: code, Level: level, Package: pkg, Why: c.Why, Module: moduleFor(pkg, b.Modules)}}
				byPkg[pkg] = a
			}
			a.funcs += n
			a.f.Programs = append(a.f.Programs, b.Name)
		}
	}
	var findings []finding
	for _, a := range byPkg {
		a.f.Functions = a.funcs
		a.f.Fix = "A binary doesn't record which import brought " + a.f.Package + " in. Run testinprod on the program's source to find the import and the file to change."
		findings = append(findings, a.f)
	}
	sortFindings(findings)
	findings = collapseNested(findings)
	return &report{Programs: programs, Platform: strings.Join(platforms, ", "), Linked: len(linked), Findings: findings}
}

// collapseNested folds findings for packages below another finding's
// package path into it, as BringsIn.
func collapseNested(fs []finding) []finding {
	sort.SliceStable(fs, func(i, j int) bool { return fs[i].Package < fs[j].Package })
	var out []finding
	for _, f := range fs {
		if n := len(out); n > 0 && strings.HasPrefix(f.Package, out[n-1].Package+"/") && out[n-1].Code == f.Code {
			out[n-1].BringsIn = append(out[n-1].BringsIn, f.Package)
			out[n-1].Functions += f.Functions
			continue
		}
		out = append(out, f)
	}
	sortFindings(out)
	return out
}

func moduleFor(pkg string, mods map[string]string) string {
	best := ""
	for m := range mods {
		if (pkg == m || strings.HasPrefix(pkg, m+"/")) && len(m) > len(best) {
			best = m
		}
	}
	if best == "" {
		if isStdPath(pkg) {
			return "std"
		}
		return ""
	}
	return best + "@" + mods[best]
}

func (b *binaryInfo) inMainModule(pkg string) bool {
	return pkg == "main" || b.ModPath != "" && (pkg == b.ModPath || strings.HasPrefix(pkg, b.ModPath+"/"))
}

// isStd reports whether pkg is in the standard library: not in the main
// module or any module the build information lists.
func (b *binaryInfo) isStd(pkg string) bool {
	if pkg == "main" || b.ModPath != "" && (pkg == b.ModPath || strings.HasPrefix(pkg, b.ModPath+"/")) {
		return false
	}
	for m := range b.Modules {
		if pkg == m || strings.HasPrefix(pkg, m+"/") {
			return false
		}
	}
	return isStdPath(pkg)
}

// isStdPath reports whether a package path is in the standard library: its
// first element has no dot. The main module's packages can look like this
// too, but those are matched by name rules only, and the standard library
// has no package named like test helpers outside testing.
func isStdPath(p string) bool {
	first, _, _ := strings.Cut(p, "/")
	return !strings.Contains(first, ".") && first != "main"
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
