//go:build ses1spec

package app

// SES1 (a), rules AP-1 to AP-3 of the design spec §4.18: every change Inkwell makes to a visible file of the project is
// told once it is on the disk, whoever asked for it; what changes nothing tells nothing; the preview then reads the
// bytes that are there. docs/plans/2027-01-01-ses1-session-defects.md.

import (
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
	"github.com/oioio-space/inkwell/internal/typst"
)

// ses1Gone is what a path with no file reads as.
const ses1Gone = "(no file)"

// ses1Told records each notice with what the file at rel held when it was told.
type ses1Told struct {
	a   *arrival
	rel string
	mu  sync.Mutex
	saw []string // the file at rel, at each notice
	of  []string // the path each notice names
}

func (l *ses1Told) disk() string {
	b, err := l.a.base.ReadFile(l.a.proj.Dir() + "/" + l.rel)
	if errors.Is(err, fs.ErrNotExist) {
		return ses1Gone
	}
	return string(b)
}

func (l *ses1Told) told(rel string) {
	_ = l.a.proj.PendingClaims() // takes the project's lock: a notice told under it never returns
	now := l.disk()
	l.mu.Lock()
	l.saw, l.of = append(l.saw, now), append(l.of, rel)
	l.mu.Unlock()
}

// take returns the notices told since the last call.
func (l *ses1Told) take() (saw, of []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	saw, of = l.saw, l.of
	l.saw, l.of = nil, nil
	return saw, of
}

func ses1Text(rel string) project.TreeEntry {
	url := "automerge:" + strings.NewReplacer(".", "", " ", "").Replace(rel)
	return project.TreeEntry{Path: rel, Type: project.NodeText, URL: url}
}

func ses1Must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

var ses1Point = []byte(`["genesis"]`)

// Each row changes the file rel; setup brings the folder to the state before it. The change must be told after the
// bytes are on the disk (a notice that comes before them compiles the old ones), and want is every path told.
func TestSES1EveryChangeIsTold(t *testing.T) {
	sum := func(b string) [sha256.Size]byte { return sha256.Sum256([]byte(b)) }
	blobThere := func(t *testing.T, a *arrival) {
		a.setTree(t, a.stored(t, "pic.png", theirPicture))
		a.pass(t)
	}
	claimed := func(t *testing.T, a *arrival) {
		a.writeFile(t, "ch.typ", []byte("one\n"))
		ses1Must(t, a.files.ClaimText("ch.typ", sum("one\n"), ses1Point, "d1", true))
		ses1Must(t, a.files.MarkNodeWritten("ch.typ", "d1"))
	}
	for _, c := range []struct {
		name, rel string
		want      []string // sorted
		setup     func(*testing.T, *arrival)
		change    func(*testing.T, *arrival)
	}{
		{"arrival of an image", "pic.png", []string{"pic.png"}, func(*testing.T, *arrival) {}, blobThere},
		{"arrival of a new version", "pic.png", []string{"pic.png"}, blobThere, func(t *testing.T, a *arrival) {
			a.setTree(t, a.stored(t, "pic.png", []byte("the next version")))
			a.pass(t)
		}},
		{"take theirs", "pic.png", []string{"pic (ma version).png", "pic.png", "pic.png"}, func(t *testing.T, a *arrival) {
			a.hersClaimed(t)
			a.pass(t)
		}, func(t *testing.T, a *arrival) {
			out, _, err := a.files.SetAside("pic.png", "ma version", sha256.Sum256(herPicture))
			if err != nil || out != project.AsideMoved {
				t.Fatal(out, err)
			}
			a.pass(t)
		}},
		{"copy deleted outside, written again", "pic.png", []string{"pic.png"}, func(t *testing.T, a *arrival) {
			blobThere(t, a)
			ses1Must(t, a.base.Remove(a.proj.Dir()+"/pic.png"))
		}, func(t *testing.T, a *arrival) {
			_, _, _, err := a.files.BlobState("pic.png")
			ses1Must(t, err)
			a.pass(t)
		}},
		{"undo aside", "pic.png", []string{"pic (ma version).png", "pic.png"}, func(t *testing.T, a *arrival) {
			a.writeFile(t, "pic.png", herPicture)
			h, size, err := a.files.PutBlob("pic.png")
			ses1Must(t, err)
			a.setTree(t, project.TreeEntry{Path: "pic.png", Type: project.NodeBlob, Hash: h, Size: size})
			a.settle(t, "pic.png", h, size)
			a.pass(t)
		}, func(t *testing.T, a *arrival) {
			out, _, err := a.files.UndoAside("pic.png", "ma version", sha256.Sum256(herPicture))
			if err != nil || out != project.AsideMoved {
				t.Fatal(out, err)
			}
		}},
		{
			"write back", "ch.typ",
			[]string{"ch.typ"},
			func(t *testing.T, a *arrival) { a.writeFile(t, "ch.typ", []byte("one\n")) },
			func(t *testing.T, a *arrival) {
				ses1Must(t, a.files.WriteBack("ch.typ", sum("one\n"), []byte("two\n")))
			},
		},
		{
			"set aside of a text", "ch.typ",
			[]string{"ch (ma version).typ", "ch.typ"},
			func(t *testing.T, a *arrival) { a.writeFile(t, "ch.typ", []byte("one\n")) },
			func(t *testing.T, a *arrival) {
				out, _, err := a.files.SetAside("ch.typ", "ma version", sum("one\n"))
				if err != nil || out != project.AsideMoved {
					t.Fatal(out, err)
				}
			},
		},
		{"claim released", "ch.typ", []string{"ch.typ"}, claimed, func(t *testing.T, a *arrival) {
			ses1Must(t, a.files.SettleClaim("ch.typ", "d1", project.SettleReleased))
		}},
		{"adopted in place", "ch (Bob).typ", []string{"ch (Bob).typ"}, func(t *testing.T, a *arrival) {
			a.setTree(t, ses1Text("ch (Bob).typ"))
			ses1Must(t, a.files.WriteProjection("ch (Bob).typ", []byte("one\n")))
			a.writeFile(t, "ch.typ", []byte("one\n"))
		}, func(t *testing.T, a *arrival) {
			ses1Must(t, a.files.AdoptInPlace("ch.typ", sum("one\n"), ses1Point, "d1", "ch (Bob).typ", sum("one\n")))
		}},
		{"renamed in the tree", "new.typ", []string{"new.typ", "old.typ"}, func(t *testing.T, a *arrival) {
			a.setTree(t, ses1Text("old.typ"))
			ses1Must(t, a.files.WriteProjection("old.typ", []byte("one\n")))
		}, func(t *testing.T, a *arrival) {
			e := ses1Text("old.typ")
			e.Path = "new.typ"
			a.setTree(t, e)
		}},
		{
			"two renamed in the tree", "new.typ",
			[]string{"autre.typ", "new.typ", "old.typ", "other.typ"},
			func(t *testing.T, a *arrival) {
				a.setTree(t, ses1Text("old.typ"), ses1Text("other.typ"))
				ses1Must(t, a.files.WriteProjection("old.typ", []byte("one\n")))
				ses1Must(t, a.files.WriteProjection("other.typ", []byte("two\n")))
			}, func(t *testing.T, a *arrival) {
				e, o := ses1Text("old.typ"), ses1Text("other.typ")
				e.Path, o.Path = "new.typ", "autre.typ"
				a.setTree(t, e, o)
			},
		},
		{"text projected", "main.typ", []string{"main.typ"}, func(*testing.T, *arrival) {}, func(t *testing.T, a *arrival) {
			ses1Must(t, a.files.WriteProjection("main.typ", []byte("one\n")))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
			l := &ses1Told{a: a, rel: c.rel}
			c.setup(t, a)
			before := l.disk()
			a.files.SetOnWrite(l.told)
			c.change(t, a)
			after := l.disk()
			if before == after {
				t.Fatalf("the change left %s as it was: the row proves nothing", c.rel)
			}
			saw, of := l.take()
			if !slices.Contains(saw, after) {
				t.Errorf("SES1-a %s: %s is changed on the disk and no notice came after it; told %q", c.name, c.rel, of)
			}
			if slices.Sort(of); !slices.Equal(of, c.want) {
				t.Errorf("SES1-a %s: told %q, want %q", c.name, of, c.want)
			}
		})
	}
}

// What changes no byte tells nothing: an adoption, a tree already on the disk, a text the file already holds.
func TestSES1NoChangeIsSilent(t *testing.T) {
	a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
	l := &ses1Told{a: a, rel: "pic.png"}
	w := a.countWrites(nil)
	a.writeFile(t, "pic.png", herPicture)
	h, size, err := a.files.PutBlob("pic.png")
	ses1Must(t, err)
	tree := []project.TreeEntry{{Path: "pic.png", Type: project.NodeBlob, Hash: h, Size: size}, ses1Text("main.typ")}
	a.settle(t, "pic.png", h, size)
	ses1Must(t, a.files.WriteProjection("main.typ", []byte("one\n")))
	for _, c := range []struct {
		name string
		do   func()
	}{
		{"adoption", func() { a.setTree(t, tree...); a.pass(t) }},
		{"the same tree", func() { a.setTree(t, tree...); a.pass(t) }},
		{"the same text", func() { ses1Must(t, a.files.WriteProjection("main.typ", []byte("one\n"))) }},
	} {
		a.files.SetOnWrite(l.told)
		c.do()
		if _, of := l.take(); len(of) != 0 {
			t.Errorf("SES1-a %s: changed nothing and told %q", c.name, of)
		}
	}
	if _, ok := w.count("pic.png"); ok != 1 {
		t.Errorf("the arrival judged pic.png %d times, want 1: the adoption was not tried", ok)
	}
}

// ses1Reader is a compiler that reads the image of the project.
type ses1Reader struct {
	Compiler
	mu   sync.Mutex
	read []string
}

func (c *ses1Reader) Compile(_ context.Context, p typst.Project, _ string, _ ...typst.Option) (*typst.Result, error) {
	b, _ := os.ReadFile(p.Root + "/pic.png")
	c.mu.Lock()
	defer c.mu.Unlock()
	c.read = append(c.read, string(b))
	return &typst.Result{}, nil
}

func (c *ses1Reader) last() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.read) == 0 {
		return "(never compiled)"
	}
	return c.read[len(c.read)-1]
}

// The owner's sequence of 2026-12-31: her image is held against the one received, she takes the received one, and the
// preview reads it with no keystroke.
func TestSES1PreviewReadsTheReceivedImage(t *testing.T) { synctest.Test(t, ses1ReadsTheReceivedImage) }

// The debounce passes on the bubble's clock.
func ses1ReadsTheReceivedImage(t *testing.T) {
	a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
	c := new(ses1Reader)
	pv := NewPreview(PreviewOptions{Engine: c, Root: a.proj.Path()})
	defer pv.Close()
	a.files.SetOnWrite(pv.Changed)
	a.hersClaimed(t)
	a.pass(t)
	pv.Changed("main.typ")
	time.Sleep(time.Second)
	if got := c.last(); got != string(herPicture) {
		t.Fatalf("before the choice the preview read %q, want her picture", got)
	}
	if _, _, err := a.files.SetAside("pic.png", "ma version", sha256.Sum256(herPicture)); err != nil {
		t.Fatal(err)
	}
	a.pass(t)
	time.Sleep(time.Second)
	if got := c.last(); got != string(theirPicture) {
		t.Errorf("SES1-a the received image is on the disk and the preview last read %q", got)
	}
}

// ses1Long is a compiler whose first compilation lasts until the test ends it.
type ses1Long struct {
	Compiler
	started chan context.Context
	end     chan struct{}
}

func (c *ses1Long) Compile(ctx context.Context, _ typst.Project, _ string, _ ...typst.Option) (*typst.Result, error) {
	c.started <- ctx
	select {
	case <-c.end:
		return &typst.Result{}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// AP-3 through the running application ([Start]): an image that lands while the preview compiles leaves that
// compilation alone, and a text that is written cancels it.
func TestSES1WiredImageLetsTheCompilationFinish(t *testing.T) {
	c := &ses1Long{started: make(chan context.Context, 8), end: make(chan struct{})}
	saved := startTypst
	startTypst = func(*slog.Logger) (Compiler, error) { return c, nil }
	t.Cleanup(func() { startTypst = saved })
	base, err := os.OpenRoot(t.TempDir())
	ses1Must(t, err)
	t.Cleanup(func() { _ = base.Close() })
	home, err := os.OpenRoot(t.TempDir())
	ses1Must(t, err)
	t.Cleanup(func() { _ = home.Close() })
	proj, err := project.Create(base, "p", "automerge:root")
	ses1Must(t, err)
	t.Cleanup(func() { _ = proj.Close() })
	rt, err := Start(t.Context(), home, Options{Project: proj, RendezvousURL: NoCodes})
	ses1Must(t, err)
	t.Cleanup(func() { _ = rt.Close() })
	t.Cleanup(func() { close(c.end) })
	rt.Preview.Changed("main.typ")
	running := <-c.started

	h, err := rt.Files.Blobs().PutBytes(theirPicture)
	ses1Must(t, err)
	e := project.TreeEntry{Path: "pic.png", Type: project.NodeBlob, Hash: h, Size: int64(len(theirPicture))}
	if rej, err := rt.Files.SetTree([]project.TreeEntry{e, ses1Text("main.typ")}); err != nil || len(rej) != 0 {
		t.Fatalf("SetTree = %v, %v", rej, err)
	}
	if err := rt.Files.materialize(blob.Ref{Hash: h, Size: e.Size}); err != nil {
		t.Fatal(err)
	}
	if running.Err() != nil {
		t.Error("SES1-a the arrival of an image cancelled the compilation in flight")
	}
	ses1Must(t, rt.Files.WriteProjection("main.typ", []byte("one\n")))
	if running.Err() == nil {
		t.Error("SES1-a a text written left the compilation of the older text running")
	}
}
