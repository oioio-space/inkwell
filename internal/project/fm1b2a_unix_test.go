//go:build unix

package project

import (
	"bytes"
	"io/fs"
	"testing"

	"golang.org/x/sys/unix"
)

// TestProjectionJudgeRefusesNonRegular (§14.8 step 4): what beforePublish plants at the path is
// displaced and judged without following links: a symbolic link to a file holding the recorded
// bytes, a fifo (never opened: it would block), a file with a second name holding them. Each is
// kept and reported; the link's target and the other name are untouched.
func TestProjectionJudgeRefusesNonRegular(t *testing.T) {
	for _, kind := range []string{"symlink", "fifo", "hardlink"} {
		t.Run(kind, func(t *testing.T) {
			c := textCase(t)
			got := collect(c.p)
			writeAt(t, c.p, "other.typ", c.old) // the recorded bytes under another name
			c.p.hooks = &projHooks{beforePublish: func(rel string) {
				if err := c.p.root.Remove(rel); err != nil {
					t.Error(err)
				}
				var err error
				switch kind {
				case "symlink":
					err = c.p.root.Symlink("other.typ", rel)
				case "fifo":
					err = unix.Mkfifo(c.p.root.Name()+"/"+rel, 0o600)
				case "hardlink":
					err = c.p.root.Link("other.typ", rel)
				}
				if err != nil {
					t.Error(err)
				}
			}}
			if err := c.write(); err != nil {
				t.Fatalf("write = %v", err)
			}
			if b := readAt(t, c.p, c.rel); !bytes.Equal(b, c.next) {
				t.Errorf("path holds %q", b)
			}
			kept := SuffixedName(c.rel, keptTag, 1)
			info, err := c.p.root.Lstat(kept)
			if err != nil {
				t.Fatalf("nothing kept at %s: %v", kept, err)
			}
			wantType := map[string]fs.FileMode{"symlink": fs.ModeSymlink, "fifo": fs.ModeNamedPipe, "hardlink": 0}[kind]
			if info.Mode().Type() != wantType {
				t.Errorf("kept %s is %v, want the planted %s", kept, info.Mode().Type(), kind)
			}
			if r := got.all(); len(r) != 1 || r[0] != [2]string{c.rel, kept} {
				t.Errorf("reports %q", r)
			}
			if b := readAt(t, c.p, "other.typ"); !bytes.Equal(b, c.old) {
				t.Errorf("other.typ holds %q, want it untouched", b)
			}
			checkClean(t, c.p, c.rel)
		})
	}
}
