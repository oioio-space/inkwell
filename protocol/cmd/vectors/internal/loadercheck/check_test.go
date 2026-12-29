// SPDX-License-Identifier: MPL-2.0

package loadercheck

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// cleanTree is the smallest directory that satisfies R1-R6: the loader in hybrid_test.go, one runner per vectors
// file (each form the rule accepts: a range over the loader with a named vector, a bound result), the listed file
// readers, readJSON on testdata/ paths, and the generator test that reads the corpus byte for byte. The sources are
// only parsed, never compiled.
var cleanTree = map[string]string{
	"hybrid_test.go": `package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"testing"

	"github.com/oioio-space/inkwell/protocol/vectors"
)

func loadVectors[T any](t testing.TB, name string) []T {
	t.Helper()
	return readVectors[T](t, vectors.FS, name)
}

func readVectors[T any](t testing.TB, fsys fs.FS, name string) []T {
	t.Helper()
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var file struct{ Vectors []T }
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(file.Vectors) == 0 {
		t.Fatalf("%s has no vector", name)
	}
	return file.Vectors
}

func rawVectors(t testing.TB, name string) []map[string]json.RawMessage {
	t.Helper()
	return loadVectors[map[string]json.RawMessage](t, name)
}

func shaFile(t *testing.T) []byte {
	b, _ := os.ReadFile("testdata/pinned.bin")
	return b
}

func shadow() {
	vectors := 1
	_ = vectors
}

func TestHybridVectors(t *testing.T) {
	for _, v := range rawVectors(t, "hybrid.json") {
		_ = v
	}
}
`,
	"attestv2_test.go": `package main

func TestAttestationV2Vectors(t *testing.T) {
	for _, v := range loadVectors[int](t, "attestv2.json") {
		_ = v
	}
}
`,
	"attestwant_test.go": `package main

func TestAttestWantVectors(t *testing.T) {
	vs := loadVectors[int](t, "attestwant.json")
	_ = vs
}
`,
	"invitev2_test.go": `package main

func readJSON(t *testing.T, path string, v any) {
	raw, _ := os.ReadFile(path)
	_ = json.Unmarshal(raw, v)
}

func TestInviteV2CryptoVectors(t *testing.T) {
	for _, v := range rawVectors(t, "invitev2.json") {
		_ = v
	}
	var a, b int
	readJSON(t, filepath.Join("testdata", "a.json"), &a)
	n, p := 1, filepath.Join("testdata", "b.json")
	_ = n
	readJSON(t, p, &b)
	readJSON(t)
	other.ReadDir("x")
}
`,
	"linkproof_test.go": `package main

func TestLinkProofVectors(t *testing.T) {
	for _, v := range rawVectors(t, "linkproof.json") {
		_ = v
	}
}

func TestLinkScopeVectors(t *testing.T) {
	for _, v := range loadVectors[int](t, "linkscope.json") {
		_ = v
	}
}
`,
	"lobby2_test.go": `package main

func refEntryList(t *testing.T) []byte {
	b, _ := os.ReadFile("../../fingerprint/wordlist/en.txt")
	return b
}

func TestLobby2Vectors(t *testing.T) {
	for _, v := range rawVectors(t, "lobby2.json") {
		_ = v
	}
	_ = "myvectors/vectorsish.json"
}
`,
	"main_test.go": `package main

func TestGenerateMatchesCommittedCorpus(t *testing.T) {
	raw, _ := os.ReadFile(filepath.Join("..", "..", "vectors", "hybrid.json"))
	_ = raw
}
`,
}

// edit is one change to a copy of cleanTree: file's text has old replaced by new (old must occur once; an empty old
// appends new, and an empty new with deleted set removes the file).
type edit struct {
	file, old, new string
	deleted        bool
}

func writeTree(t *testing.T, edits ...edit) string {
	t.Helper()
	tree := maps.Clone(cleanTree)
	for _, e := range edits {
		text, ok := tree[e.file]
		switch {
		case e.deleted:
			delete(tree, e.file)
		case e.old == "":
			tree[e.file] = text + e.new
		case !ok || strings.Count(text, e.old) != 1:
			t.Fatalf("edit of %s: %q found %d times", e.file, e.old, strings.Count(text, e.old))
		default:
			tree[e.file] = strings.Replace(text, e.old, e.new, 1)
		}
	}
	dir := t.TempDir()
	for name, text := range tree {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func lines(findings []finding) []string {
	out := make([]string, 0, len(findings))
	for _, f := range findings {
		out = append(out, f.rule+": "+f.file+": "+f.msg)
	}
	return out
}

const (
	importR1   = `import "github.com/oioio-space/inkwell/protocol/vectors"`
	rangeLobby = `for _, v := range rawVectors(t, "lobby2.json") {
		_ = v
	}`
	helperRaw  = "\tt.Helper()\n\treturn loadVectors[map[string]json.RawMessage](t, name)\n"
	emptyCheck = "\tif len(file.Vectors) == 0 {\n\t\tt.Fatalf(\"%s has no vector\", name)\n\t}\n"
)

// TestCheckDir proves each rule of the checker on a small tree: every case that breaks a rule is reported under that
// rule's name and file with its message, every accepted form is not, and the findings come sorted.
func TestCheckDir(t *testing.T) {
	cases := []struct {
		name  string
		edits []edit
		want  []string
	}{
		{name: "clean tree passes"},

		// R1: the corpus package is imported by the loader file only and used only inside loadVectors.
		{
			name: "R1 import outside the loader file", edits: []edit{{file: "lobby2_test.go", old: "package main\n", new: "package main\n\n" + importR1 + "\n"}},
			want: []string{"R1: lobby2_test.go: imports the corpus package github.com/oioio-space/inkwell/protocol/vectors (only hybrid_test.go's loader reads it)"},
		},
		{
			name: "R1 renamed import used at package level", edits: []edit{{file: "lobby2_test.go", old: "package main\n", new: "package main\n\nimport corpus \"github.com/oioio-space/inkwell/protocol/vectors\"\n\nvar fsys = corpus.FS\n"}},
			want: []string{
				"R1: lobby2_test.go: corpus used outside loadVectors (line 5)",
				"R1: lobby2_test.go: imports the corpus package github.com/oioio-space/inkwell/protocol/vectors (only hybrid_test.go's loader reads it)",
			},
		},
		{
			name: "R1 package-level alias in the loader file", edits: []edit{{file: "hybrid_test.go", new: "\nvar corpusFS = vectors.FS\n"}},
			want: []string{"R1: hybrid_test.go: vectors used outside loadVectors (line 54)"},
		},
		{
			name: "R1 other function of the loader file", edits: []edit{{file: "hybrid_test.go", new: "\nfunc open() { _ = vectors.FS }\n"}},
			want: []string{"R1: hybrid_test.go: vectors used outside loadVectors (line 54)"},
		},
		{
			name: "R1 and R3 loadVectors declared in another file", edits: []edit{{file: "lobby2_test.go", old: "package main\n", new: "package main\n\n" + importR1 + "\n\nfunc loadVectors[T any]() { _ = vectors.FS }\n"}},
			want: []string{
				"R1: lobby2_test.go: imports the corpus package github.com/oioio-space/inkwell/protocol/vectors (only hybrid_test.go's loader reads it)",
				"R1: lobby2_test.go: vectors used outside loadVectors (line 5)",
				"R3: hybrid_test.go: 2 declarations of loadVectors, want 1",
				"R3: lobby2_test.go: loadVectors declared here (the loader lives in hybrid_test.go, hybridFile is generalised)",
			},
		},
		{name: "R1 an unrelated import is not the corpus", edits: []edit{{file: "lobby2_test.go", old: "package main\n", new: "package main\n\nimport vectors \"example.com/other/vectors\"\n\nvar x = vectors.X\n"}}},

		// R2: no string names a path into the corpus, outside the generator test of main_test.go.
		{
			name: "R2 corpus path in a runner", edits: []edit{{file: "lobby2_test.go", new: "\nfunc p() string { return \"../../vectors/lobby2.json\" }\n"}},
			want: []string{`R2: lobby2_test.go: string "../../vectors/lobby2.json" names a vectors path`},
		},
		{
			name: "R2 corpus path in another function of main_test.go", edits: []edit{{file: "main_test.go", new: "\nfunc TestOther(t *testing.T) { _ = \"vectors\" }\n"}},
			want: []string{`R2: main_test.go: string "vectors" names a vectors path`},
		},
		{
			name: "R2 generator test name in another file", edits: []edit{{file: "lobby2_test.go", new: "\nfunc TestGenerateMatchesCommittedCorpus(t *testing.T) { _ = \"vectors/x.json\" }\n"}},
			want: []string{`R2: lobby2_test.go: string "vectors/x.json" names a vectors path`},
		},

		// R3: one generic loader in hybrid_test.go whose every failure names the file; rawVectors only wraps it.
		{
			name: "R3 hybridFile kept", edits: []edit{{file: "hybrid_test.go", new: "\nfunc hybridFile(t *testing.T, name string) []int { return nil }\n"}},
			want: []string{"R3: hybrid_test.go: hybridFile declared here (the loader lives in hybrid_test.go, hybridFile is generalised)"},
		},
		{
			name: "R3 second readVectors in another file", edits: []edit{{file: "linkproof_test.go", new: "\nfunc readVectors[T any](t testing.TB, name string) []T { return nil }\n"}},
			want: []string{
				"R3: hybrid_test.go: 2 declarations of readVectors, want 1",
				"R3: linkproof_test.go: readVectors declared here (the loader lives in hybrid_test.go, hybridFile is generalised)",
			},
		},
		{
			name: "R3 loader not generic", edits: []edit{{file: "hybrid_test.go", old: "func loadVectors[T any](t testing.TB, name string) []T {", new: "func loadVectors(t testing.TB, name string) []int {"}},
			want: []string{"R3: hybrid_test.go: loadVectors is not generic"},
		},
		{
			name: "R3 rawVectors missing", edits: []edit{{file: "hybrid_test.go", old: "func rawVectors(", new: "func rawVectors2("}},
			want: []string{"R3: hybrid_test.go: 0 declarations of rawVectors, want 1"},
		},
		{name: "R3 rawVectors without t.Helper is accepted", edits: []edit{{file: "hybrid_test.go", old: "\tt.Helper()\n\treturn loadVectors[map", new: "\treturn loadVectors[map"}}},
		{name: "R3 rawVectors with a bare Helper call is accepted", edits: []edit{{file: "hybrid_test.go", old: helperRaw, new: "\tHelper()\n\treturn loadVectors[map[string]json.RawMessage](t, name)\n"}}},
		{
			name: "R3 rawVectors a stub", edits: []edit{{file: "hybrid_test.go", old: helperRaw, new: "\tt.Helper()\n\treturn nil\n"}},
			want: []string{"R3: hybrid_test.go: rawVectors must be t.Helper() then a single return of loadVectors"},
		},
		{
			name: "R3 rawVectors empty", edits: []edit{{file: "hybrid_test.go", old: helperRaw, new: ""}},
			want: []string{"R3: hybrid_test.go: rawVectors must be t.Helper() then a single return of loadVectors"},
		},
		{
			name: "R3 rawVectors with another statement", edits: []edit{{file: "hybrid_test.go", old: helperRaw, new: "\tt.Helper()\n\tt.Log(name)\n\treturn loadVectors[map[string]json.RawMessage](t, name)\n"}},
			want: []string{"R3: hybrid_test.go: rawVectors must be t.Helper() then a single return of loadVectors"},
		},
		{
			name: "R3 rawVectors with a non-call statement", edits: []edit{{file: "hybrid_test.go", old: helperRaw, new: "\tvar x int\n\treturn loadVectors[map[string]json.RawMessage](t, name)\n"}},
			want: []string{"R3: hybrid_test.go: rawVectors must be t.Helper() then a single return of loadVectors"},
		},
		{
			name: "R3 rawVectors ending without a return", edits: []edit{{file: "hybrid_test.go", old: helperRaw, new: "\tt.Helper()\n\tpanic(name)\n"}},
			want: []string{"R3: hybrid_test.go: rawVectors must be t.Helper() then a single return of loadVectors"},
		},
		{
			name: "R3 rawVectors returning two values", edits: []edit{{file: "hybrid_test.go", old: helperRaw, new: "\treturn loadVectors[map[string]json.RawMessage](t, name), nil\n"}},
			want: []string{"R3: hybrid_test.go: rawVectors must be t.Helper() then a single return of loadVectors"},
		},
		{
			name: "R3 loadVectors bypasses readVectors", edits: []edit{{file: "hybrid_test.go", old: "return readVectors[T](t, vectors.FS, name)", new: "return decode[T](t, vectors.FS, name)"}},
			want: []string{"R3: hybrid_test.go: loadVectors does not call readVectors"},
		},
		{
			name: "R3 a failure without the file name", edits: []edit{{file: "hybrid_test.go", old: "t.Fatalf(\"%s has no vector\", name)", new: "t.Fatal(\"no vector\")"}},
			want: []string{"R3: hybrid_test.go: readVectors: a Fatal call does not name the file"},
		},
		{
			name: "R3 the empty-file failure removed", edits: []edit{{file: "hybrid_test.go", old: emptyCheck, new: ""}},
			want: []string{"R3: hybrid_test.go: readVectors has 2 failure calls, want one each for read, decode and empty"},
		},
		{
			name: "R3 a failure on another receiver is not counted", edits: []edit{{file: "hybrid_test.go", old: emptyCheck, new: "\tif len(file.Vectors) == 0 {\n\t\ttb.Fatalf(\"%s has no vector\", name)\n\t}\n"}},
			want: []string{"R3: hybrid_test.go: readVectors has 2 failure calls, want one each for read, decode and empty"},
		},
		{
			name: "R3 read with os.ReadFile", edits: []edit{{file: "hybrid_test.go", old: "fs.ReadFile(fsys, name)", new: "os.ReadFile(name)"}},
			want: []string{"R3: hybrid_test.go: readVectors must read with fs.ReadFile and decode with json.Unmarshal"},
		},
		{
			name: "R3 decoded without json.Unmarshal", edits: []edit{{file: "hybrid_test.go", old: "json.Unmarshal(raw, &file)", new: "decode(raw, &file)"}},
			want: []string{"R3: hybrid_test.go: readVectors must read with fs.ReadFile and decode with json.Unmarshal"},
		},

		// R4: each runner uses the loader's result.
		{
			name: "R4 runner file missing", edits: []edit{{file: "attestv2_test.go", deleted: true}},
			want: []string{"R4: attestv2_test.go: missing"},
		},
		{
			name: "R4 runner function missing", edits: []edit{{file: "linkproof_test.go", old: "func TestLinkScopeVectors(", new: "func TestLinkScopeVectors2("}},
			want: []string{"R4: linkproof_test.go: TestLinkScopeVectors is missing"},
		},
		{
			name: "R4 result dropped", edits: []edit{{file: "lobby2_test.go", old: rangeLobby, new: `_ = rawVectors(t, "lobby2.json")`}},
			want: []string{"R4: lobby2_test.go: TestLobby2Vectors does not use the result of loadVectors or rawVectors"},
		},
		{
			name: "R4 vector bound to the blank name", edits: []edit{{file: "lobby2_test.go", old: rangeLobby, new: `for _, _ = range rawVectors(t, "lobby2.json") {}`}},
			want: []string{"R4: lobby2_test.go: TestLobby2Vectors does not use the result of loadVectors or rawVectors"},
		},
		{
			name: "R4 range without a vector", edits: []edit{{file: "lobby2_test.go", old: rangeLobby, new: `for range rawVectors(t, "lobby2.json") {}`}},
			want: []string{"R4: lobby2_test.go: TestLobby2Vectors does not use the result of loadVectors or rawVectors"},
		},
		{
			name: "R4 range over the index only", edits: []edit{{file: "lobby2_test.go", old: rangeLobby, new: `for i := range rawVectors(t, "lobby2.json") { _ = i }`}},
			want: []string{"R4: lobby2_test.go: TestLobby2Vectors does not use the result of loadVectors or rawVectors"},
		},
		{
			name: "R4 range over another call", edits: []edit{{file: "lobby2_test.go", old: rangeLobby, new: `for _, v := range other.rawVectors(t, "lobby2.json") { _ = v }`}},
			want: []string{"R4: lobby2_test.go: TestLobby2Vectors does not use the result of loadVectors or rawVectors"},
		},
		{
			name: "R4 loader result in a second assignment", edits: []edit{{file: "attestwant_test.go", old: `vs := loadVectors[int](t, "attestwant.json")`, new: `vs, n := loadVectors[int](t, "attestwant.json"), 1`}},
			want: []string{"R4: attestwant_test.go: TestAttestWantVectors does not use the result of loadVectors or rawVectors"},
		},
		{
			name: "R4 result bound to a field", edits: []edit{{file: "attestwant_test.go", old: `vs := loadVectors`, new: `s.vs = loadVectors`}},
			want: []string{"R4: attestwant_test.go: TestAttestWantVectors does not use the result of loadVectors or rawVectors"},
		},
		{
			name: "R4 result assigned to the blank name", edits: []edit{{file: "attestwant_test.go", old: `vs := loadVectors`, new: `_ = loadVectors`}},
			want: []string{"R4: attestwant_test.go: TestAttestWantVectors does not use the result of loadVectors or rawVectors"},
		},
		{name: "R4 loader call in another function", edits: []edit{
			{file: "lobby2_test.go", old: rangeLobby, new: "_ = t"},
			{file: "lobby2_test.go", new: "\nfunc unused(t *testing.T) {\n" + rangeLobby + "\n}\n"},
		}, want: []string{"R4: lobby2_test.go: TestLobby2Vectors does not use the result of loadVectors or rawVectors"}},

		// R5: readJSON reads testdata/ only.
		{
			name: "R5 readJSON on another directory", edits: []edit{{file: "lobby2_test.go", new: "\nfunc j(t *testing.T) { readJSON(t, \"other/x.json\") }\n"}},
			want: []string{"R5: lobby2_test.go: j calls readJSON with a path that does not name testdata/"},
		},
		{
			name: "R5 readJSON on a variable from another directory", edits: []edit{{file: "lobby2_test.go", new: "\nfunc j(t *testing.T) { p := filepath.Join(\"other\", \"x.json\"); readJSON(t, p, nil) }\n"}},
			want: []string{"R5: lobby2_test.go: j calls readJSON with a path that does not name testdata/"},
		},
		{
			name: "R5 readJSON on a variable set by a call", edits: []edit{{file: "lobby2_test.go", new: "\nfunc j(t *testing.T) { p := where(); readJSON(t, p, nil) }\n"}},
			want: []string{"R5: lobby2_test.go: j calls readJSON with a path that does not name testdata/"},
		},
		{
			name: "R5 readJSON on a variable set twice by one call", edits: []edit{{file: "lobby2_test.go", new: "\nfunc j(t *testing.T) { p, q := pair(\"testdata\"); _ = q; readJSON(t, p, nil) }\n"}},
			want: []string{"R5: lobby2_test.go: j calls readJSON with a path that does not name testdata/"},
		},
		{
			name: "R5 readJSON on an expression", edits: []edit{{file: "lobby2_test.go", new: "\nfunc j(t *testing.T) { readJSON(t, s.path, nil) }\n"}},
			want: []string{"R5: lobby2_test.go: j calls readJSON with a path that does not name testdata/"},
		},
		{name: "R5 qualified readJSON is not the helper", edits: []edit{{file: "lobby2_test.go", new: "\nfunc j(t *testing.T) { other.readJSON(t, \"x.json\") }\n"}}},
		{
			name: "R5 and R2 readJSON naming the corpus", edits: []edit{{file: "invitev2_test.go", old: "raw, _ := os.ReadFile(path)", new: "raw, _ := os.ReadFile(filepath.Join(\"vectors\", path))"}},
			want: []string{
				`R2: invitev2_test.go: string "vectors" names a vectors path`,
				"R5: invitev2_test.go: readJSON names the vectors directory",
			},
		},

		// R6: only the listed functions read files.
		{
			name: "R6 ReadFile in a runner", edits: []edit{{file: "lobby2_test.go", new: "\nfunc r() { _, _ = fs.ReadFile(nil, \"x\") }\n"}},
			want: []string{"R6: lobby2_test.go: r calls ReadFile (not a listed file reader)"},
		},
		{
			name: "R6 os.Open", edits: []edit{{file: "lobby2_test.go", new: "\nfunc r() { _, _ = os.Open(\"x\") }\n"}},
			want: []string{"R6: lobby2_test.go: r calls Open (not a listed file reader)"},
		},
		{
			name: "R6 os.OpenFile", edits: []edit{{file: "lobby2_test.go", new: "\nfunc r() { _, _ = os.OpenFile(\"x\", 0, 0) }\n"}},
			want: []string{"R6: lobby2_test.go: r calls OpenFile (not a listed file reader)"},
		},
		{
			name: "R6 os.ReadDir", edits: []edit{{file: "lobby2_test.go", new: "\nfunc r() { _, _ = os.ReadDir(\"x\") }\n"}},
			want: []string{"R6: lobby2_test.go: r calls ReadDir (not a listed file reader)"},
		},
		{
			name: "R6 a listed reader's name in another file", edits: []edit{{file: "linkproof_test.go", new: "\nfunc refEntryList() { _, _ = os.ReadFile(\"x\") }\n"}},
			want: []string{"R6: linkproof_test.go: refEntryList calls ReadFile (not a listed file reader)"},
		},
		{
			name: "R6 ReadFile through an expression", edits: []edit{{file: "lobby2_test.go", new: "\nfunc r() { _, _ = s.fs.ReadFile(\"x\") }\n"}},
			want: []string{"R6: lobby2_test.go: r calls ReadFile (not a listed file reader)"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			findings, err := checkDir(writeTree(t, tc.edits...))
			if err != nil {
				t.Fatal(err)
			}
			if got := lines(findings); !slices.Equal(got, tc.want) {
				t.Fatalf("findings:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

// TestCheckDirVectorsTree: the real test files of protocol/cmd/vectors satisfy every rule.
func TestCheckDirVectorsTree(t *testing.T) {
	findings, err := checkDir(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 0 {
		t.Fatalf("findings on protocol/cmd/vectors:\n%s", strings.Join(lines(findings), "\n"))
	}
}

// TestRun pins the command's contract: one directory argument, findings on stdout, exit 0 clean, 1 on a finding, 2 on a
// usage or parse error.
func TestRun(t *testing.T) {
	broken := writeTree(t, edit{file: "lobby2_test.go", new: "\nfunc broken( {\n"})
	finding := writeTree(t, edit{file: "lobby2_test.go", new: "\nfunc r() { _, _ = os.Open(\"x\") }\n"})
	cases := []struct {
		name               string
		args               []string
		code               int
		stdout, stderrPart string
	}{
		{name: "clean", args: []string{writeTree(t)}, code: 0},
		{name: "finding", args: []string{finding}, code: 1, stdout: "R6: lobby2_test.go: r calls Open (not a listed file reader)\n"},
		{name: "no argument", code: 2, stderrPart: "usage: loadercheck <dir>"},
		{name: "two arguments", args: []string{"a", "b"}, code: 2, stderrPart: "usage: loadercheck <dir>"},
		{name: "no test file", args: []string{t.TempDir()}, code: 2, stderrPart: "no test file in "},
		{name: "parse error", args: []string{broken}, code: 2, stderrPart: "lobby2_test.go:"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, &stdout, &stderr); code != tc.code {
				t.Fatalf("exit %d, want %d (stderr %q)", code, tc.code, stderr.String())
			}
			if stdout.String() != tc.stdout {
				t.Fatalf("stdout %q, want %q", stdout.String(), tc.stdout)
			}
			if !strings.Contains(stderr.String(), tc.stderrPart) || (tc.stderrPart == "") != (stderr.Len() == 0) {
				t.Fatalf("stderr %q, want it to hold %q", stderr.String(), tc.stderrPart)
			}
		})
	}
}
