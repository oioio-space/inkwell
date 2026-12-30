package project

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
)

// File is an entry of the project's file list.
type File struct {
	// Path is relative to the project folder, with forward slashes.
	Path string
	// Size is its length in bytes.
	Size int64
	// Main is true for the project's main document, [MainFile].
	Main bool
	// Owned is true when Go owns the file: Inkwell wrote it, a claim took it, or the person brought it
	// in. It is read once the list is made, so a file projected meanwhile may still read false (FD-1:
	// the claim re-checks under p.mu).
	Owned bool
	// OptOut is true when this device does not share the file: a rule of the person's, or one of
	// IG-4's built-ins, covers it (FD-6), and Go does not own it (a file shared before the rule stays
	// shared). The file is listed all the same, with its mark.
	OptOut bool
	// Retired is true when Go retired the path and the file still has the size and modification time it had when
	// its bytes were last verified to be the ones Go kept: a claim of it would be refused with [ErrRetired], so the
	// interface does not offer it again, and no byte of it is read (FD-1 condition 9, see
	// [Project.RetiredUnchanged]). False after a restart, until a claim has verified it once.
	Retired bool
	// Liftable is true when this device's rules alone keep the file private, no built-in of IG-4 does: a lift
	// ([Project.LiftOptOut]) can share it. False whenever OptOut is.
	Liftable bool
	// RuleFolder is the outermost folder above the file that a rule of this device names, a prefix of Path, "" for
	// none. It is set for a file Go owns too: the folder is ruled all the same.
	RuleFolder string
}

// listed is a [File] with the modification time its listing saw, which decides [File.Retired].
type listed struct {
	File
	info fs.FileInfo // the stat the listing took, for [Project.retiredUnchangedLocked]
}

const (
	// maxListDepth bounds the recursion of [Project.List].
	maxListDepth = 64
	tmpSuffix    = ".tmp" // temporary files of store.WriteAtomic
)

// List returns the files of the project folder, not the folders: the main
// document, the user's own files and nothing of Inkwell's (.inkwell/, files
// and folders starting with a dot, temporary files). Symbolic links are
// followed only when they stay inside the project and lead to a file. In each
// folder the sub-folders come first, then the files, each in natural order
// ("ch2" before "ch10").
//
// Listing reads no file content: an entry is its path, its size, whether it is the main
// document, whether Go owns it and whether this device does not share it. What a file is, is the interface's to decide.
func (p *Project) List() ([]File, error) {
	var all []listed
	if err := p.listDir(p.root, "", 0, &all); err != nil {
		return nil, fmt.Errorf("project: list: %w", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.classifyLocked(all), nil
}

// classifyLocked is [Project.List]'s reading of the listed entries all: whether Go owns each, whether this device
// does not share it, and whether a retired path is unchanged. The caller holds p.mu.
func (p *Project) classifyLocked(all []listed) []File {
	var seen map[string]bool // the retired paths with a cached stat that are still listed
	out := make([]File, len(all))
	for i := range all {
		f := &out[i]
		*f = all[i].File
		_, f.Owned = p.m.Files[f.Path]
		f.OptOut = !f.Owned && p.excluded(f.Path)
		f.Liftable = f.OptOut && !builtinExcluded(f.Path)
		f.RuleFolder = p.ruleFolderLocked(f.Path, false)
		if _, cached := p.retiredStats[f.Path]; cached { // few: only the verified retired paths
			if seen == nil {
				seen = map[string]bool{}
			}
			seen[f.Path] = true
			f.Retired = p.retiredUnchangedLocked(f.Path, all[i].info)
		}
	}
	maps.DeleteFunc(p.retiredStats, func(rel string, _ retiredStat) bool { return !seen[rel] })
	return out
}

// listDir appends the files under dir, a root opened on the folder whose path
// from the project folder is prefix ("" for the project folder itself).
// Looking up each entry from its own folder keeps every path lookup to one
// component, which is what makes a 10000-file project list quickly.
func (p *Project) listDir(dir *os.Root, prefix string, depth int, out *[]listed) error {
	if depth > maxListDepth {
		return nil
	}
	entries, err := readDirEntries(dir)
	if err != nil {
		return err
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int {
		switch {
		case naturalLess(a.Name(), b.Name()):
			return -1
		case naturalLess(b.Name(), a.Name()):
			return 1
		}
		return 0
	})
	var files []listed
	for _, e := range entries {
		name := e.Name()
		if !listedName(name) {
			continue
		}
		rel := prefix + name
		if e.IsDir() {
			if err := p.listSub(dir, name, rel+"/", depth, out); err != nil {
				return err
			}
			continue
		}
		// Stat follows a link, but only inside the root: one that leaves it
		// (or dangles) fails and is left out, like a link to a folder.
		info, err := dir.Stat(name)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, listed{File{Path: rel, Size: info.Size(), Main: rel == MainFile}, info})
	}
	*out = append(*out, files...)
	return nil
}

// readDirEntries reads the entries of the folder dir is opened on.
func readDirEntries(dir *os.Root) ([]fs.DirEntry, error) {
	d, err := dir.Open(".")
	if err != nil {
		return nil, err
	}
	entries, err := d.ReadDir(-1)
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return entries, err
}

// listedName reports whether [Project.List] shows an entry (file or folder)
// with this name: not Inkwell's, not hidden, not a temporary file.
func listedName(name string) bool {
	return !strings.HasPrefix(name, ".") && !strings.HasSuffix(name, tmpSuffix)
}

// listedPath reports whether [Project.List] can show the file rel (a
// [ValidatePath] path): every component is listed and the folder depth is
// within maxListDepth. The readers of the user's files accept no other path.
func listedPath(rel string) bool {
	depth := strings.Count(rel, "/")
	if depth > maxListDepth {
		return false
	}
	for part := range strings.SplitSeq(rel, "/") {
		if !listedName(part) {
			return false
		}
	}
	return true
}

// Version identifies the content of the listed file rel without reading it:
// its size and modification time. It changes when the file is edited outside
// Inkwell, and fails with [fs.ErrNotExist] once the file is deleted or
// renamed. The rules of the readers ([Project.ReadProjectText],
// [Project.ReadImage]) apply: a valid, listed, regular file.
func (p *Project) Version(rel string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ValidatePath(rel); err != nil {
		return "", err
	}
	if !listedPath(rel) {
		return "", fmt.Errorf("project: %s: %w", rel, fs.ErrNotExist)
	}
	info, err := p.lstatPath(rel)
	switch {
	case err != nil:
		return "", fmt.Errorf("project: %s: %w", rel, err)
	case !info.Mode().IsRegular():
		return "", fmt.Errorf("%w: %q", ErrNotRegular, rel)
	case hardLinks(info) > 1:
		return "", fmt.Errorf("%w: %q", ErrHardLink, rel)
	}
	return strconv.FormatInt(info.Size(), 10) + "-" + strconv.FormatInt(info.ModTime().UnixNano(), 10), nil
}

// listSub lists the folder name of dir.
func (p *Project) listSub(dir *os.Root, name, prefix string, depth int, out *[]listed) error {
	sub, err := dir.OpenRoot(name)
	if err != nil {
		return err
	}
	err = p.listDir(sub, prefix, depth+1, out)
	return errors.Join(err, sub.Close())
}

// naturalLess orders names with numbers inside by value ("ch2" < "ch10") and
// ignores case, falling back to plain byte order so the order is total.
func naturalLess(a, b string) bool {
	for i, j := 0, 0; i < len(a) && j < len(b); {
		if isDigit(a[i]) && isDigit(b[j]) {
			ie, je := digitsEnd(a, i), digitsEnd(b, j)
			na, nb := strings.TrimLeft(a[i:ie], "0"), strings.TrimLeft(b[j:je], "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c < 0
			}
			i, j = ie, je
			continue
		}
		if ca, cb := lower(a[i]), lower(b[j]); ca != cb {
			return ca < cb
		}
		i++
		j++
	}
	// One name is a prefix of the other, or they are equal up to case and
	// leading zeros: shorter first, then byte order.
	if c := cmp.Compare(len(a), len(b)); c != 0 {
		return c < 0
	}
	return a < b
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

func digitsEnd(s string, from int) int {
	for from < len(s) && isDigit(s[from]) {
		from++
	}
	return from
}

// ReadImage returns a bounded projection of the file rel, which the caller has
// checked is an image by its name. Access stays inside os.Root and
// excludes symlinks and private application files just like ReadText.
func (p *Project) ReadImage(rel string) ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ValidatePath(rel); err != nil {
		return nil, err
	}
	if !listedPath(rel) {
		return nil, fmt.Errorf("project: %s: %w", rel, fs.ErrNotExist)
	}
	if exists, err := p.regular(rel); err != nil {
		return nil, err
	} else if !exists {
		return nil, fs.ErrNotExist
	}
	return readLimited(p.root, rel, 64<<20)
}
