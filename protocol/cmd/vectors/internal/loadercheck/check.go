// SPDX-License-Identifier: MPL-2.0

// Package loadercheck is the structure check of block CV1 (gates/CV1.toml): in the test files of one directory
// (protocol/cmd/vectors) the vectors corpus is read only by the shared loader, every runner goes through it, and the
// helpers that read files stay the ones that read other files. It parses the Go files (go/ast), so a token in a
// comment, a dead import, a helper under another name or a call whose result is dropped does not satisfy it.
//
// [CheckDir] is what TestVectorsReadOnlyThroughLoader calls; testdata/loadercheck is its command form.
package loadercheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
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

// loaderFuncs are the functions of the shared loader, each declared once, in loaderFile.
var loaderFuncs = []string{"loadVectors", "readVectors", "rawVectors"}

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

// CheckDir returns the findings of rules R1-R6 on the test files of dir, each as « Rn: file: message », sorted.
func CheckDir(dir string) ([]string, error) {
	findings, err := checkDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(findings))
	for _, f := range findings {
		out = append(out, f.rule+": "+f.file+": "+f.msg)
	}
	return out, nil
}

// Run checks the directory args names, prints each finding to stdout and returns the exit code: 0 clean, 1 on any
// finding, 2 on a usage or parse error (written to stderr). testdata/loadercheck/main.go, which the frozen gate CV1
// builds and runs, calls it; ./... does not compile that command, so renaming Run breaks CV1's replay without a
// warning here.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		_, _ = fmt.Fprintln(stderr, "usage: loadercheck <dir>")
		return 2
	}
	findings, err := CheckDir(args[0])
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 2
	}
	for _, f := range findings {
		_, _ = fmt.Fprintln(stdout, f)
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

// literalHas reports whether a string literal under n has elem as one of its slash-separated elements.
func literalHas(n ast.Node, elem string) bool {
	for x := range ast.Preorder(n) {
		if l, ok := x.(*ast.BasicLit); ok && l.Kind == token.STRING {
			if s, err := strconv.Unquote(l.Value); err == nil && slices.Contains(strings.Split(s, "/"), elem) {
				return true
			}
		}
	}
	return false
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
	if vecName := ck.checkImports(name, f); vecName != "" {
		ck.checkCorpusUse(fset, name, f, vecName)
	}
	ck.checkReads(name, f)
	ck.checkPaths(name, f)
}

// checkImports is the import half of R1; it returns the name the corpus package is imported as, "" when it is not.
func (ck *checker) checkImports(name string, f *ast.File) string {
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
	return vecName
}

// checkCorpusUse is the other half of R1: the corpus package is used only inside loadVectors (functions, package-level
// variables, anything).
func (ck *checker) checkCorpusUse(fset *token.FileSet, name string, f *ast.File, vecName string) {
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && name == loaderFile && fn.Name.Name == "loadVectors" {
			continue
		}
		if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.IMPORT {
			continue
		}
		for x := range ast.Preorder(d) {
			if id, ok := x.(*ast.Ident); ok && id.Name == vecName && id.Obj == nil {
				ck.report("R1", name, "%s used outside loadVectors (line %d)", vecName, fset.Position(id.Pos()).Line)
			}
		}
	}
}

// checkReads is R6 (reading a file is the business of the listed functions) and R5 (readJSON reads pinned files of
// testdata/ only).
func (ck *checker) checkReads(name string, f *ast.File) {
	for _, fn := range funcs(f) {
		for x := range ast.Preorder(fn.Body) {
			c, ok := x.(*ast.CallExpr)
			if !ok {
				continue
			}
			pkg, n := callName(c)
			if (n == "ReadFile" || (pkg == "os" && (n == "Open" || n == "OpenFile" || n == "ReadDir"))) && !fileReaders[name+"/"+fn.Name.Name] {
				ck.report("R6", name, "%s calls %s (not a listed file reader)", fn.Name.Name, n)
			}
			if pkg == "" && n == "readJSON" && len(c.Args) >= 2 && !testdataArg(fn, c.Args[1]) {
				ck.report("R5", name, "%s calls readJSON with a path that does not name testdata/", fn.Name.Name)
			}
		}
		if fn.Name.Name == "readJSON" && literalHas(fn.Body, "vectors") {
			ck.report("R5", name, "readJSON names the vectors directory")
		}
	}
}

// checkPaths is R2: no path into the corpus outside the generator test.
func (ck *checker) checkPaths(name string, f *ast.File) {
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
	for x := range ast.Preorder(fn.Body) {
		as, ok := x.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != len(as.Lhs) {
			continue
		}
		for i, l := range as.Lhs {
			if li, ok := l.(*ast.Ident); ok && li.Name == id.Name && literalHas(as.Rhs[i], "testdata") {
				return true
			}
		}
	}
	return false
}

// checkLoader: one generic loadVectors in the loader file; readVectors names the file in every failure.
func (ck *checker) checkLoader(files map[string]*ast.File) {
	ck.checkDeclarations(files)
	lf := files[loaderFile]
	if lf == nil {
		return
	}
	for _, fn := range funcs(lf) {
		switch fn.Name.Name {
		case "rawVectors":
			ck.checkRawVectors(fn)
		case "loadVectors":
			if !callsIn(fn, "", "readVectors") {
				ck.report("R3", loaderFile, "loadVectors does not call readVectors")
			}
		case "readVectors":
			ck.checkReadVectors(fn)
		}
	}
}

// checkDeclarations: the loader functions are declared once, in the loader file, and are generic (rawVectors apart);
// hybridFile, which they replaced, is gone.
func (ck *checker) checkDeclarations(files map[string]*ast.File) {
	count := map[string]int{}
	for name, f := range files {
		for _, fn := range funcs(f) {
			n := fn.Name.Name
			if n != "hybridFile" && !slices.Contains(loaderFuncs, n) {
				continue
			}
			count[n]++
			if name != loaderFile || n == "hybridFile" {
				ck.report("R3", name, "%s declared here (the loader lives in %s, hybridFile is generalised)", n, loaderFile)
			}
			if fn.Type.TypeParams == nil && n != "hybridFile" && n != "rawVectors" {
				ck.report("R3", name, "%s is not generic", n)
			}
		}
	}
	for _, n := range loaderFuncs {
		if count[n] != 1 {
			ck.report("R3", loaderFile, "%d declarations of %s, want 1", count[n], n)
		}
	}
}

// checkRawVectors: rawVectors only wraps loadVectors, the loose shape of the loader: t.Helper(), then one return of a
// loadVectors call, nothing else.
func (ck *checker) checkRawVectors(fn *ast.FuncDecl) {
	n := len(fn.Body.List)
	ok := n >= 1
	for _, st := range fn.Body.List[:max(n-1, 0)] {
		es, isExpr := st.(*ast.ExprStmt)
		if !isExpr || !isCallTo(es.X, "", "Helper") && !isCallTo(es.X, "t", "Helper") {
			ok = false
		}
	}
	if ok {
		r, isRet := fn.Body.List[n-1].(*ast.ReturnStmt)
		ok = isRet && len(r.Results) == 1 && isCallTo(r.Results[0], "", "loadVectors")
	}
	if !ok {
		ck.report("R3", loaderFile, "rawVectors must be t.Helper() then a single return of loadVectors")
	}
}

// checkReadVectors: readVectors reads, decodes and names the file in every failure.
func (ck *checker) checkReadVectors(fn *ast.FuncDecl) {
	fatal := 0
	for x := range ast.Preorder(fn.Body) {
		c, ok := x.(*ast.CallExpr)
		if !ok {
			continue
		}
		if p, n := callName(c); p == "t" && (n == "Fatal" || n == "Fatalf") {
			fatal++
			if !mentions(c, "name") {
				ck.report("R3", loaderFile, "readVectors: a %s call does not name the file", n)
			}
		}
	}
	if fatal < 3 {
		ck.report("R3", loaderFile, "readVectors has %d failure calls, want one each for read, decode and empty", fatal)
	}
	if !callsIn(fn, "fs", "ReadFile") || !callsIn(fn, "json", "Unmarshal") {
		ck.report("R3", loaderFile, "readVectors must read with fs.ReadFile and decode with json.Unmarshal")
	}
}

// callsIn reports whether fn calls pkg.name; an empty pkg accepts any qualifier.
func callsIn(fn *ast.FuncDecl, pkg, name string) bool {
	for x := range ast.Preorder(fn.Body) {
		if c, ok := x.(*ast.CallExpr); ok {
			if p, n := callName(c); n == name && (pkg == "" || p == pkg) {
				return true
			}
		}
	}
	return false
}

func mentions(n ast.Node, ident string) bool {
	for x := range ast.Preorder(n) {
		if id, ok := x.(*ast.Ident); ok && id.Name == ident {
			return true
		}
	}
	return false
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
		for want := range strings.FieldsSeq(list) {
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

// isCallTo reports whether e is a call of pkg.name, or of the unqualified name when pkg is empty.
func isCallTo(e ast.Expr, pkg, name string) bool {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	p, n := callName(c)
	return p == pkg && n == name
}

func isLoad(e ast.Expr) bool {
	return isCallTo(e, "", "loadVectors") || isCallTo(e, "", "rawVectors")
}

// isNamed reports whether e is an identifier other than the blank one (a nil e is not).
func isNamed(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name != "_"
}

// usesLoader reports whether fn ranges over the loader's result with the vector bound to a name, or binds the result.
func usesLoader(fn *ast.FuncDecl) bool {
	for x := range ast.Preorder(fn.Body) {
		switch s := x.(type) {
		case *ast.RangeStmt:
			if isLoad(s.X) && isNamed(s.Value) {
				return true
			}
		case *ast.AssignStmt:
			if len(s.Rhs) == 1 && isLoad(s.Rhs[0]) && isNamed(s.Lhs[0]) {
				return true
			}
		}
	}
	return false
}
