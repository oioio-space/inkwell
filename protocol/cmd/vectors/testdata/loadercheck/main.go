// SPDX-License-Identifier: MPL-2.0

// Command loadercheck is the structure check of block CV1 (gates/CV1.toml): in the test files of one directory
// (protocol/cmd/vectors) the vectors corpus is read only by the shared loader, every runner goes through it, and the
// helpers that read files stay the ones that read other files. It parses the Go files (go/ast), so a token in a
// comment, a dead import, a helper under another name or a call whose result is dropped does not satisfy it.
//
// Usage: go run ./cmd/vectors/testdata/loadercheck <dir>. Each finding is « Rn: file: message »; exit 1 on any.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	vectorsImport = "github.com/oioio-space/inkwell/protocol/vectors"
	loaderFile    = "hybrid_test.go"
	generatorTest = "TestGenerateMatchesCommittedCorpus" // in main_test.go: compares the generator's bytes with the committed corpus, never decodes it
)

// runners are the test functions that run a vectors file: each must use the loader's result.
var runners = map[string]string{
	"attestv2_test.go":   "TestAttestationV2Vectors",
	"attestwant_test.go": "TestAttestWantVectors",
	"invitev2_test.go":   "TestInviteV2CryptoVectors",
	"linkproof_test.go":  "TestLinkProofVectors TestLinkScopeVectors",
	"lobby2_test.go":     "TestLobby2Vectors",
	"hybrid_test.go":     "TestHybridVectors",
}

// fileReaders are the functions allowed to call ReadFile outside main_test.go, and what each reads.
var fileReaders = map[string]bool{
	"hybrid_test.go/shaFile":        true, // a pinned file of testdata/
	"hybrid_test.go/readVectors":    true, // the loader
	"invitev2_test.go/readJSON":     true, // testdata/ only: its calls are checked (R5)
	"lobby2_test.go/refEntryList":   true, // the fingerprint word list
	"main_test.go/" + generatorTest: true, // reads the committed corpus byte for byte, never decodes it
}

type finding struct{ rule, file, msg string }

// checker gathers the findings of one run.
type checker struct{ findings []finding }

func (ck *checker) report(rule, file, format string, args ...any) {
	ck.findings = append(ck.findings, finding{rule, file, fmt.Sprintf(format, args...)})
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run checks the directory args names, prints each finding to stdout and returns the exit code: 0 clean, 1 on any
// finding, 2 on a usage or parse error (written to stderr).
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: loadercheck <dir>")
		return 2
	}
	findings, err := checkDir(args[0])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	for _, f := range findings {
		fmt.Fprintf(stdout, "%s: %s: %s\n", f.rule, f.file, f.msg)
	}
	if len(findings) > 0 {
		return 1
	}
	return 0
}

// checkDir parses the test files of dir and returns the findings of rules R1-R6, sorted.
func checkDir(dir string) ([]finding, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil || len(names) == 0 {
		return nil, fmt.Errorf("no test file in %s", dir)
	}
	fset := token.NewFileSet()
	files := make(map[string]*ast.File, len(names))
	for _, name := range names {
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			return nil, err
		}
		files[filepath.Base(name)] = f
	}
	var ck checker
	for name, f := range files {
		ck.checkFile(fset, name, f)
	}
	ck.checkLoader(files)
	ck.checkRunners(files)
	slices.SortFunc(ck.findings, func(a, b finding) int {
		return strings.Compare(a.rule+a.file+a.msg, b.rule+b.file+b.msg)
	})
	return ck.findings, nil
}

func funcs(f *ast.File) []*ast.FuncDecl {
	var out []*ast.FuncDecl
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
			out = append(out, fn)
		}
	}
	return out
}

func literalHas(n ast.Node, elem string) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if l, ok := x.(*ast.BasicLit); ok && l.Kind == token.STRING {
			if s, err := strconv.Unquote(l.Value); err == nil {
				for _, e := range strings.Split(s, "/") {
					found = found || e == elem
				}
			}
		}
		return !found
	})
	return found
}

// callName is the called function's name for f(...), f[T](...) and pkg.f(...).
func callName(c *ast.CallExpr) (pkg, name string) {
	fun := c.Fun
	if ix, ok := fun.(*ast.IndexExpr); ok {
		fun = ix.X
	}
	if ix, ok := fun.(*ast.IndexListExpr); ok {
		fun = ix.X
	}
	switch v := fun.(type) {
	case *ast.Ident:
		return "", v.Name
	case *ast.SelectorExpr:
		if id, ok := v.X.(*ast.Ident); ok {
			return id.Name, v.Sel.Name
		}
		return "?", v.Sel.Name
	}
	return "?", ""
}

func (ck *checker) checkFile(fset *token.FileSet, name string, f *ast.File) {
	vecName := ""
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		if p != vectorsImport {
			continue
		}
		vecName = "vectors"
		if im.Name != nil {
			vecName = im.Name.Name
		}
		if name != loaderFile {
			ck.report("R1", name, "imports the corpus package %s (only %s's loader reads it)", vectorsImport, loaderFile)
		}
	}
	// R1: the corpus package is used only inside loadVectors (functions, package-level variables, anything).
	if vecName != "" {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && name == loaderFile && fn.Name.Name == "loadVectors" {
				continue
			}
			if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.IMPORT {
				continue
			}
			ast.Inspect(d, func(x ast.Node) bool {
				if id, ok := x.(*ast.Ident); ok && id.Name == vecName && id.Obj == nil {
					ck.report("R1", name, "%s used outside loadVectors (line %d)", vecName, fset.Position(id.Pos()).Line)
				}
				return true
			})
		}
	}
	for _, fn := range funcs(f) {
		// R6: reading a file is the business of the listed functions.
		ast.Inspect(fn.Body, func(x ast.Node) bool {
			c, ok := x.(*ast.CallExpr)
			if !ok {
				return true
			}
			if pkg, n := callName(c); (n == "ReadFile" || (pkg == "os" && (n == "Open" || n == "OpenFile" || n == "ReadDir"))) && !fileReaders[name+"/"+fn.Name.Name] {
				ck.report("R6", name, "%s calls %s (not a listed file reader)", fn.Name.Name, n)
			}
			// R5: readJSON reads pinned files of testdata/ only.
			if p, n := callName(c); p == "" && n == "readJSON" && len(c.Args) >= 2 && !testdataArg(fn, c.Args[1]) {
				ck.report("R5", name, "%s calls readJSON with a path that does not name testdata/", fn.Name.Name)
			}
			return true
		})
		if fn.Name.Name == "readJSON" && literalHas(fn.Body, "vectors") {
			ck.report("R5", name, "readJSON names the vectors directory")
		}
	}
	// R2: no path into the corpus outside the generator test.
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && name == "main_test.go" && fn.Name.Name == generatorTest {
			continue
		}
		ast.Inspect(d, func(x ast.Node) bool {
			if _, ok := x.(*ast.ImportSpec); ok {
				return false // the import path is R1's business
			}
			if l, ok := x.(*ast.BasicLit); ok && l.Kind == token.STRING && literalHas(l, "vectors") {
				ck.report("R2", name, "string %s names a vectors path", l.Value)
			}
			return true
		})
	}
}

// testdataArg: the path argument names testdata/ itself, or is a local variable assigned from an expression that does.
func testdataArg(fn *ast.FuncDecl, arg ast.Expr) bool {
	if literalHas(arg, "testdata") {
		return true
	}
	id, ok := arg.(*ast.Ident)
	if !ok {
		return false
	}
	ok = false
	ast.Inspect(fn.Body, func(x ast.Node) bool {
		if as, isAs := x.(*ast.AssignStmt); isAs {
			for i, l := range as.Lhs {
				if li, isId := l.(*ast.Ident); isId && li.Name == id.Name && len(as.Rhs) == len(as.Lhs) && literalHas(as.Rhs[i], "testdata") {
					ok = true
				}
			}
		}
		return true
	})
	return ok
}

// checkLoader: one generic loadVectors in the loader file; readVectors names the file in every failure.
func (ck *checker) checkLoader(files map[string]*ast.File) {
	count := map[string]int{}
	for name, f := range files {
		for _, fn := range funcs(f) {
			if fn.Name.Name == "loadVectors" || fn.Name.Name == "readVectors" || fn.Name.Name == "rawVectors" || fn.Name.Name == "hybridFile" {
				count[fn.Name.Name]++
				if name != loaderFile || fn.Name.Name == "hybridFile" {
					ck.report("R3", name, "%s declared here (the loader lives in %s, hybridFile is generalised)", fn.Name.Name, loaderFile)
				}
				if fn.Type.TypeParams == nil && fn.Name.Name != "hybridFile" && fn.Name.Name != "rawVectors" {
					ck.report("R3", name, "%s is not generic", fn.Name.Name)
				}
			}
		}
	}
	for _, n := range []string{"loadVectors", "readVectors", "rawVectors"} {
		if count[n] != 1 {
			ck.report("R3", loaderFile, "%d declarations of %s, want 1", count[n], n)
		}
	}
	lf := files[loaderFile]
	if lf == nil {
		return
	}
	for _, fn := range funcs(lf) {
		switch fn.Name.Name {
		case "rawVectors":
			// the loose shape of the loader: t.Helper(), then one return of a loadVectors call, nothing else
			n := len(fn.Body.List)
			ok := n >= 1
			for _, st := range fn.Body.List[:max(n-1, 0)] {
				es, isExpr := st.(*ast.ExprStmt)
				c, isCall := ast.Expr(nil), false
				if isExpr {
					c, isCall = es.X, true
				}
				if !isCall || !isCallTo(c, "Helper") && !isSelCall(c, "t", "Helper") {
					ok = false
				}
			}
			if ok {
				r, isRet := fn.Body.List[n-1].(*ast.ReturnStmt)
				ok = isRet && len(r.Results) == 1 && isCallTo(r.Results[0], "loadVectors")
			}
			if !ok {
				ck.report("R3", loaderFile, "rawVectors must be t.Helper() then a single return of loadVectors")
			}
		case "loadVectors":
			if !callsIn(fn, "", "readVectors") {
				ck.report("R3", loaderFile, "loadVectors does not call readVectors")
			}
		case "readVectors":
			fatal := 0
			ast.Inspect(fn.Body, func(x ast.Node) bool {
				c, ok := x.(*ast.CallExpr)
				if !ok {
					return true
				}
				if p, n := callName(c); p == "t" && (n == "Fatal" || n == "Fatalf") {
					fatal++
					if !mentions(c, "name") {
						ck.report("R3", loaderFile, "readVectors: a %s call does not name the file", n)
					}
				}
				return true
			})
			if fatal < 3 {
				ck.report("R3", loaderFile, "readVectors has %d failure calls, want one each for read, decode and empty", fatal)
			}
			if !callsIn(fn, "fs", "ReadFile") || !callsIn(fn, "json", "Unmarshal") {
				ck.report("R3", loaderFile, "readVectors must read with fs.ReadFile and decode with json.Unmarshal")
			}
		}
	}
}

func callsIn(fn *ast.FuncDecl, pkg, name string) bool {
	found := false
	ast.Inspect(fn.Body, func(x ast.Node) bool {
		if c, ok := x.(*ast.CallExpr); ok {
			if p, n := callName(c); n == name && (pkg == "" || p == pkg) {
				found = true
			}
		}
		return true
	})
	return found
}

func mentions(n ast.Node, ident string) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok && id.Name == ident {
			found = true
		}
		return true
	})
	return found
}

// checkRunners: each runner calls the loader and uses its result (a range expression or a bound value), so a call
// whose result is dropped, or a loader call in another function, does not stand for the runner's.
func (ck *checker) checkRunners(files map[string]*ast.File) {
	for name, list := range runners {
		f := files[name]
		if f == nil {
			ck.report("R4", name, "missing")
			continue
		}
		for _, want := range strings.Fields(list) {
			var fn *ast.FuncDecl
			for _, c := range funcs(f) {
				if c.Name.Name == want {
					fn = c
				}
			}
			if fn == nil {
				ck.report("R4", name, "%s is missing", want)
				continue
			}
			if !usesLoader(fn) {
				ck.report("R4", name, "%s does not use the result of loadVectors or rawVectors", want)
			}
		}
	}
}

func isSelCall(e ast.Expr, pkg, name string) bool {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	p, n := callName(c)
	return p == pkg && n == name
}

func isCallTo(e ast.Expr, name string) bool {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	p, n := callName(c)
	return p == "" && n == name
}

func isLoad(e ast.Expr) bool {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	p, n := callName(c)
	return p == "" && (n == "loadVectors" || n == "rawVectors")
}

func usesLoader(fn *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fn.Body, func(x ast.Node) bool {
		switch s := x.(type) {
		case *ast.RangeStmt:
			// range over the loader's result, with the vector bound to a name
			if isLoad(s.X) && s.Value != nil {
				if id, ok := s.Value.(*ast.Ident); ok && id.Name != "_" {
					found = true
				}
			}
		case *ast.AssignStmt:
			if len(s.Rhs) == 1 && isLoad(s.Rhs[0]) {
				if id, ok := s.Lhs[0].(*ast.Ident); ok && id.Name != "_" {
					found = true
				}
			}
		}
		return true
	})
	return found
}
