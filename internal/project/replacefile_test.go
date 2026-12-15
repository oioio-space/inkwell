package project

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"syscall"
	"testing"
	"unicode/utf16"
)

// fakeSwap is a file system of names for the executor of ReplaceFileW's outcomes: it records what
// is done, and fails the renames fail names.
type fakeSwap struct {
	files map[string]string // name -> content
	fail  map[[2]string]error
	log   []string
}

func (f *fakeSwap) renameNoReplace(src, dst string) error {
	f.log = append(f.log, "rename "+src+" "+dst)
	if err := f.fail[[2]string{src, dst}]; err != nil {
		return err
	}
	if _, ok := f.files[dst]; ok {
		return fs.ErrExist
	}
	f.files[dst] = f.files[src]
	delete(f.files, src)
	return nil
}

func (f *fakeSwap) remove(name string) error {
	f.log = append(f.log, "remove "+name)
	delete(f.files, name)
	return nil
}

func (f *fakeSwap) judge(name string) error {
	f.log = append(f.log, "judge "+name)
	return nil
}

func (f *fakeSwap) lstat(name string) (bool, error) {
	_, ok := f.files[name]
	return ok, nil
}

var fakeNames = replaceNames{rel: "a.md", tmp: ".inkwell/swap/T", aside: ".inkwell/swap/A"}

// TestReplaceFileRecoveryTable (§14.8 step 3, Windows): each outcome of ReplaceFileW the
// documentation describes, and those it does not, says where each file is and what Inkwell does;
// no outcome removes the backup (the replaced file) unjudged.
func TestReplaceFileRecoveryTable(t *testing.T) {
	for _, tt := range []struct {
		code uint32
		want recovery
	}{
		{0, recDone},
		{1175, recNothingMoved},
		{1176, recNothingMoved},
		{1177, recPutBack},
		{2, recAbsent},
		{3, recAbsent},
		{1, recFallback},
		{50, recFallback},
		{32, recNothingMoved},
		{5, recNothingMoved},
	} {
		if got := replaceRecovery(tt.code); got != tt.want {
			t.Errorf("replaceRecovery(%d) = %d, want %d", tt.code, got, tt.want)
		}
		// Where the files are after the outcome, with the path present (her file at a.md unless
		// 1177 moved it to the backup), and what the executor does there.
		f := &fakeSwap{files: map[string]string{fakeNames.rel: "hers", fakeNames.tmp: "new"}, fail: map[[2]string]error{}}
		switch tt.code {
		case 0:
			f.files = map[string]string{fakeNames.rel: "new", fakeNames.aside: "hers"}
		case 1177:
			f.files = map[string]string{fakeNames.tmp: "new", fakeNames.aside: "hers"}
		}
		displaced, err := recoverReplace(replaceRecovery(tt.code), f, fakeNames, replaceCodeErr(tt.code))
		for _, op := range f.log {
			if op == "remove "+fakeNames.aside {
				t.Errorf("code %d: the backup removed unjudged (%q)", tt.code, f.log)
			}
		}
		if tt.code == 0 && (displaced != fakeNames.aside || err != nil) {
			t.Errorf("code 0: displaced %q, %v; want the backup to judge", displaced, err)
		}
		if tt.code != 0 && displaced != "" {
			t.Errorf("code %d: displaced %q, want none", tt.code, displaced)
		}
		if f.files[fakeNames.rel] != "hers" && tt.code != 0 && tt.code != 1 && tt.code != 50 {
			t.Errorf("code %d: the path holds %q, want her file", tt.code, f.files[fakeNames.rel])
		}
	}
}

// TestReplaceFileRecoveryExecutor (§14.8 step 3, Windows): the executor over a fake file system,
// each recovery rename able to fail. 1177: the put-back succeeding, finding the path taken (the
// backup judged), failing (the backup left under the mark, nothing removed); 2 and 3 with the path
// absent: published without replacement; with the path present: nothing moved.
func TestReplaceFileRecoveryExecutor(t *testing.T) {
	type state = map[string]string
	for _, tt := range []struct {
		name      string
		code      uint32
		files     state
		fail      map[[2]string]error
		wantFiles state
		wantErr   error // nil: success
		wantOps   []string
	}{
		{
			"putback-ok", 1177,
			state{fakeNames.tmp: "new", fakeNames.aside: "hers"},
			nil,
			state{fakeNames.rel: "hers"},
			syscall.Errno(1177),
			[]string{"rename .inkwell/swap/A a.md", "remove .inkwell/swap/T"},
		},
		{
			"putback-taken", 1177,
			state{fakeNames.tmp: "new", fakeNames.aside: "hers", fakeNames.rel: "another"},
			nil,
			state{fakeNames.rel: "another", fakeNames.aside: "hers"},
			ErrExternalEdit,
			[]string{"rename .inkwell/swap/A a.md", "judge .inkwell/swap/A", "remove .inkwell/swap/T"},
		},
		{
			"putback-fails", 1177,
			state{fakeNames.tmp: "new", fakeNames.aside: "hers"},
			map[[2]string]error{{fakeNames.aside, fakeNames.rel}: syscall.EIO},
			state{fakeNames.tmp: "new", fakeNames.aside: "hers"},
			syscall.EIO,
			[]string{"rename .inkwell/swap/A a.md"},
		},
		{
			"absent-2", 2,
			state{fakeNames.tmp: "new"},
			nil,
			state{fakeNames.rel: "new"},
			nil,
			[]string{"rename .inkwell/swap/T a.md"},
		},
		{
			"absent-3", 3,
			state{fakeNames.tmp: "new"},
			nil,
			state{fakeNames.rel: "new"},
			nil,
			[]string{"rename .inkwell/swap/T a.md"},
		},
		{
			"present-2", 2,
			state{fakeNames.tmp: "new", fakeNames.rel: "hers"},
			nil,
			state{fakeNames.rel: "hers"},
			syscall.Errno(2),
			[]string{"remove .inkwell/swap/T"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeSwap{files: tt.files, fail: tt.fail}
			displaced, err := recoverReplace(replaceRecovery(tt.code), f, fakeNames, replaceCodeErr(tt.code))
			if displaced != "" {
				t.Errorf("displaced %q, want none", displaced)
			}
			if (tt.wantErr == nil) != (err == nil) || tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.name == "putback-fails" && (err == nil || !strings.Contains(err.Error(), fakeNames.aside)) {
				t.Errorf("err = %v, want it to name %s", err, fakeNames.aside)
			}
			if !mapsEqual(f.files, tt.wantFiles) {
				t.Errorf("files %v, want %v", f.files, tt.wantFiles)
			}
			if !slices.Equal(f.log, tt.wantOps) {
				t.Errorf("ops %q, want %q", f.log, tt.wantOps)
			}
		})
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// TestReplaceFileArgsNeedBackup (§14.8 step 3, Windows): ReplaceFileW is never called without a
// backup name (with NULL, 1176 means the replaced file no longer exists); the three names are
// encoded as NUL-terminated UTF-16.
func TestReplaceFileArgsNeedBackup(t *testing.T) {
	if _, err := replaceArgs(`C:\p\a.md`, `C:\p\.inkwell\swap\T`, ""); !errors.Is(err, errNoBackup) {
		t.Errorf("replaceArgs without a backup = %v, want errNoBackup", err)
	}
	names := [3]string{`C:\p\été.md`, `C:\p\.inkwell\swap\T`, `C:\p\.inkwell\swap\A 😀`}
	args, err := replaceArgs(names[0], names[1], names[2])
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range args {
		if len(a) == 0 || a[len(a)-1] != 0 {
			t.Fatalf("name %d not NUL-terminated: %v", i, a)
		}
		if got := string(utf16.Decode(a[:len(a)-1])); got != names[i] {
			t.Errorf("name %d decodes to %q, want %q", i, got, names[i])
		}
	}
	if _, err := replaceArgs("a\x00b", "t", "b"); err == nil {
		t.Error("replaceArgs accepted a name holding NUL")
	}
}
