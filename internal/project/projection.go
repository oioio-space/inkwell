package project

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"os"
	"path"
	"strings"

	"github.com/oioio-space/inkwell/internal/store"
)

// The projection write (spec §14 point 8, BN-10, ED-7): the one way a text or a blob reaches the
// person's folder. Her editor is another process: p.mu does not stop it, and no file system
// compares a content at the time of a rename. So the bytes are prepared in Inkwell's own swap
// folder, the path is checked again just before the publication, the publication keeps the file it
// replaces (an exchange, or a rename without replacement), and that file is judged: Inkwell's
// previous bytes are removed, anything else is hers and goes to a visible, opted-out name. A
// write-ahead mark in the path's record names what is in flight, so that a crash at any step is
// settled at the next open or before the next write of the path.

var (
	// ErrNoSafeReplace is returned when the file system can neither exchange two names, nor rename
	// without replacing, nor link: nothing is published and the file stays in place. It is never an
	// outside edit (the writer would merge and write again, forever).
	ErrNoSafeReplace = errors.New("project: the folder cannot be written without risking an outside edit")
	// ErrProjectBusy is returned by [Open] and [Create] when another open project, in this process or
	// another, holds the folder's lease: nothing was read or written.
	ErrProjectBusy = errors.New("project: the folder is open elsewhere")
	// ErrLeaseLost is returned by a write once the project's lease file is no longer the one at
	// .inkwell/lease (another program replaced it): the project writes nothing more.
	ErrLeaseLost = errors.New("project: the project's lease file was replaced")
)

const (
	// swapDir is the folder of .inkwell/ that holds the temporaries and the displaced files of
	// projection writes: never one of her folders, on the file system of the project.
	swapDir = "swap"
	// swapPath is swapDir from the project folder.
	swapPath = inkwellDir + "/" + swapDir
	// keptTag labels the name a displaced file of hers is kept under: the label of a set-aside
	// (« Prendre la leur »), since both are her version moved aside.
	keptTag = "ma version"
	// keptPrefix starts the fallback name of a kept file, when no suffixed name fits or is free.
	keptPrefix = "inkwell-kept-"
	// keptLabelLen is the length of the random label of a kept name.
	keptLabelLen = 8
	// keptTries bounds the draws of a random kept name.
	keptTries = 16
)

// wantFile says what the file at a path must be for Inkwell to replace it: absent, or a regular file
// with one name whose SHA-256 is sum (hex).
type wantFile struct {
	absent bool
	sum    string
}

// errUnsettled says a write reached a path whose swap mark is not settled.
var errUnsettled = errors.New("a swap mark is not settled")

// projHooks are the test-only points of the projection write and of the lease; a nil *projHooks,
// and any nil field, changes nothing. At each, a test acts as the person's editor or another
// process, or ends the process.
type projHooks struct {
	afterPrepare, afterMark, beforePublish, afterPublish, beforeKept func(rel string)
	// random replaces the random label of a kept name.
	random func() string
	// beforeLease runs before the lease file is opened, leaseOpened between its open and its lock,
	// beforeLoad once the lease is held, before any record is read or written.
	beforeLease, leaseOpened, beforeLoad func()
}

// sysCalls are the system calls of the projection write and of the lease. [newProject] sets the
// native ones; a test replaces one to force a system answer.
type sysCalls struct {
	// exchange swaps two names in one call, rename moves without replacing, link adds a name; all
	// on names relative to the project folder.
	exchange, rename, link func(src, dst string) error
	// replaceFile publishes with ReplaceFileW where the system has it, and says whether it did.
	replaceFile func(replaceNames) (recovery, bool, error)
	// lock is [filelock.TryLock].
	lock func(*os.File) error
}

func (h *projHooks) at(f func(*projHooks) func(string), rel string) {
	if h != nil {
		if fn := f(h); fn != nil {
			fn(rel)
		}
	}
}

func (h *projHooks) run(f func(*projHooks) func()) {
	if h != nil {
		if fn := f(h); fn != nil {
			fn()
		}
	}
}

// swapName is the name of the swap file name from the project folder.
func swapName(name string) string { return swapPath + "/" + name }

// projectionWrite is what a public writer asks [Project.writeEntry] to write: the new bytes, what
// the path must be for Inkwell to replace it (what the writer found there under p.mu), the check
// run on the drained bytes, and the sync point.
type projectionWrite struct {
	src   io.Reader
	want  wantFile
	check func(int64) error
	point []byte
	// base is the hex `content` a blob copy puts at the path (BN-11): the record takes it with the new bytes.
	base string
}

// writeEntry runs a public writer of rel, the one road to the projection write: under p.mu, it
// checks the lease, settles the mark a crash or a failed put-back left on rel (§14 point 8, step
// 0), then asks plan what to write once it has read rel (nil: nothing more to write), and writes
// it with [Project.writeProjectionLocked]. The queued reports are delivered once p.mu is released.
func (p *Project) writeEntry(rel string, plan func() (*projectionWrite, error)) error {
	defer p.deliverDisplaced() // after p.mu is released: the sink may call back
	defer p.deliverChanged()   // after p.mu is released: the sink may call back
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.checkLeaseLocked(); err != nil {
		return err
	}
	if err := p.settleSwapLocked(rel, p.recordedLocked(rel)); err != nil {
		return err
	}
	w, err := plan()
	if err != nil || w == nil {
		return err
	}
	return p.writeProjectionLocked(rel, w.src, w.want, w.check, w.point, w.base)
}

// writeProjectionLocked writes src to the file rel of the project folder (§14 point 8). want is
// what rel must be for Inkwell to replace it, as the caller found it under p.mu (step 1's check);
// check, if not nil, runs on the drained bytes before anything is published (a blob's own hash).
// The record of rel takes the SHA-256 of the new bytes, point and base (a blob copy's `content`, BN-11, hex; "" for
// none) when Go owns rel. It returns
// [ErrExternalEdit] when rel is no longer what want says (nothing published) and
// [ErrNoSafeReplace] when the file system cannot publish without risk. The caller,
// [Project.writeEntry], holds p.mu, checked the lease and delivers the queued reports.
func (p *Project) writeProjectionLocked(rel string, src io.Reader, want wantFile, check func(int64) error, point []byte, base string) error {
	// 0. A mark left on rel by an earlier write was settled by writeEntry, before the writer read rel.
	if _, marked := p.swaps[rel]; marked {
		return fmt.Errorf("project: write %s: %w", rel, errUnsettled)
	}
	// 1. Prepare the new bytes in the swap folder.
	if err := p.mkdir(path.Dir(rel)); err != nil {
		return err
	}
	m := swapMark{Temp: rand.Text(), Aside: rand.Text(), Point: point, Base: base}
	sum := sha256.New()
	if err := store.Prepare(p.swap, m.Temp, io.TeeReader(src, sum), store.WriteOptions{Perm: 0o600, Check: check}); err != nil {
		return fmt.Errorf("project: write %s: %w", rel, err)
	}
	m.Next = hex.EncodeToString(sum.Sum(nil))
	p.hooks.at(func(h *projHooks) func(string) { return h.afterPrepare }, rel)
	if want.absent {
		return p.publishAbsentLocked(rel, m)
	}
	// The mark is durable before the publication: a displaced file is always named by it.
	if err := p.markLocked(rel, m); err != nil {
		_ = p.swap.Remove(m.Temp)
		return err
	}
	p.hooks.at(func(h *projHooks) func(string) { return h.afterMark }, rel)
	// 2. Check again, just before the publication.
	if err := p.matchLocked(rel, want); err != nil {
		return errors.Join(err, p.settleSwapLocked(rel, want.sum))
	}
	p.hooks.at(func(h *projHooks) func(string) { return h.beforePublish }, rel)
	// 3. Publish, keeping the displaced file in the swap folder.
	displaced, err := p.publishOverLocked(rel, m, want.sum)
	if err != nil {
		return errors.Join(err, p.settleSwapLocked(rel, want.sum))
	}
	return p.completeLocked(rel, m, displaced, want.sum)
}

// completeLocked ends the publication of m at rel: the folders synced, then the displaced file at
// the swap name displaced ("" for none) judged against Inkwell's previous bytes old, and only then
// the record and the mark (steps 4 and 5).
func (p *Project) completeLocked(rel string, m swapMark, displaced, old string) error {
	p.noteChanged(rel)
	if err := p.syncPublishedLocked(rel); err != nil {
		return err
	}
	p.hooks.at(func(h *projHooks) func(string) { return h.afterPublish }, rel)
	// 4. Judge the displaced file: Inkwell's previous bytes are removed, anything else is kept.
	if displaced != "" {
		if err := p.disposeLocked(displaced, rel, old); err != nil {
			return err // her file stays in the swap folder, under the mark: the next settlement keeps it
		}
	}
	// 5. Only then the record takes the new bytes, and the mark is cleared, in one record write.
	return p.finishLocked(rel, m)
}

// publishAbsentLocked publishes the prepared bytes at rel, absent at the check, without replacing
// anything that appeared there since. No mark: nothing is displaced.
func (p *Project) publishAbsentLocked(rel string, m swapMark) error {
	err := p.matchLocked(rel, wantFile{absent: true}) // 2. check again
	if err == nil {
		p.hooks.at(func(h *projHooks) func(string) { return h.beforePublish }, rel)
		err = p.publishGoneLocked(replaceNames{rel: rel, tmp: swapName(m.Temp)})
	}
	if err != nil {
		_ = p.swap.Remove(m.Temp)
		return err
	}
	return p.completeLocked(rel, m, "", "")
}

// publishOverLocked puts the temporary of m at rel, which existed at the recheck, and returns the
// swap name of the file it displaced ("" when rel was deleted since: published without
// replacement). On an error nothing it cannot account for is left: the caller settles the mark.
func (p *Project) publishOverLocked(rel string, m swapMark, old string) (string, error) {
	names := replaceNames{rel: rel, tmp: swapName(m.Temp), aside: swapName(m.Aside)}
	ops := projSwapOps{p: p, rel: rel, old: old}
	if rec, ok, cause := p.sys.replaceFile(names); ok { // Windows: ReplaceFileW and its outcomes
		displaced, err := recoverReplace(rec, ops, names, cause)
		if !errors.Is(err, errNoNative) {
			return displaced, err
		}
		return p.fallbackLocked(names, ops)
	}
	err := p.sys.exchange(names.tmp, rel)
	switch {
	case err == nil:
		return names.tmp, nil
	case errors.Is(err, fs.ErrNotExist): // deleted since the recheck (BN-10)
		return "", p.publishGoneLocked(names)
	case errors.Is(err, errNoNative):
		return p.fallbackLocked(names, ops)
	}
	return "", fmt.Errorf("project: publish %s: %w", rel, err)
}

// publishGoneLocked publishes n.tmp at n.rel, absent or deleted since the recheck, without
// replacing what may have appeared since: [ErrExternalEdit] if something did.
func (p *Project) publishGoneLocked(n replaceNames) error {
	err := p.renameNoReplace(n.tmp, n.rel)
	switch {
	case errors.Is(err, fs.ErrExist):
		return fmt.Errorf("%w: %q", ErrExternalEdit, n.rel)
	case err != nil:
		return fmt.Errorf("project: publish %s: %w", n.rel, err)
	}
	return nil
}

// fallbackLocked publishes where the file system cannot exchange: the old file is renamed into
// the swap folder without replacement, then the new one to rel without replacement. If the second
// rename fails, whatever the error, the old file is put back or judged (recoverReplace's put-back).
func (p *Project) fallbackLocked(n replaceNames, ops swapOps) (string, error) {
	err := p.renameNoReplace(n.rel, n.aside)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", p.publishGoneLocked(n)
	case err != nil:
		return "", fmt.Errorf("project: publish %s: %w", n.rel, err)
	}
	if err := p.renameNoReplace(n.tmp, n.rel); err != nil {
		return recoverReplace(recPutBack, ops, n, err)
	}
	return n.aside, nil
}

// syncPublishedLocked makes the publication durable: the folders of rel and of the swap files.
func (p *Project) syncPublishedLocked(rel string) error {
	if err := store.ActiveSyncer.SyncDir(p.root, path.Dir(rel)); err != nil {
		if !errors.Is(err, fs.ErrNotExist) { // a folder she deleted holds nothing to make durable
			return fmt.Errorf("project: sync the folder of %s: %w", rel, err)
		}
	}
	if err := store.ActiveSyncer.SyncDir(p.root, swapPath); err != nil {
		return fmt.Errorf("project: sync %s: %w", swapPath, err)
	}
	return nil
}

// finishLocked records the new bytes of m as what Go wrote at rel, if Go owns it, and clears the
// mark, in one record write.
func (p *Project) finishLocked(rel string, m swapMark) error {
	_, marked := p.swaps[rel]
	delete(p.swaps, rel)
	if _, owned := p.m.Files[rel]; owned {
		return p.recordWrittenLocked(rel, m)
	}
	if marked {
		return p.saveMarkLocked(rel)
	}
	return nil
}

// markLocked saves m as the swap mark of rel, in its record, synced. It checks the lease first:
// a long Prepare (a big blob) sits between the write's first check and the mark.
func (p *Project) markLocked(rel string, m swapMark) error {
	if err := p.checkLeaseLocked(); err != nil {
		return err
	}
	p.swaps[rel] = m
	if err := p.saveMarkLocked(rel); err != nil {
		delete(p.swaps, rel)
		return err
	}
	return nil
}

// saveMarkLocked writes the record of rel with its swap mark as it is in memory: the owned or the
// retired record, or for a path Go does not own a record of the mark alone, removed once the mark
// is cleared.
func (p *Project) saveMarkLocked(rel string) error {
	if _, owned := p.m.Files[rel]; owned {
		return p.saveOwned(rel)
	}
	if _, retired := p.retired[rel]; retired {
		return p.saveRetired(rel)
	}
	m, ok := p.swaps[rel]
	if !ok {
		if err := p.records.Remove(ownedKey(rel)); err != nil && !errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("project: remove a record: %w", err)
		}
		return nil
	}
	return p.saveRec(ownedRec{Path: rel, Unowned: true, Swap: &m})
}

// recordedLocked is the hash Go recorded for rel: the owned file's, or a retired path's.
func (p *Project) recordedLocked(rel string) string {
	if h, ok := p.m.Files[rel]; ok {
		return h
	}
	return p.retired[rel]
}

// matchLocked checks that rel is what want says: absent, or a regular file with one name whose
// SHA-256 is want.sum. It returns [ErrExternalEdit] otherwise.
func (p *Project) matchLocked(rel string, want wantFile) error {
	sum, exists, err := p.diskHash(rel)
	switch {
	case errors.Is(err, ErrLink), errors.Is(err, ErrHardLink), errors.Is(err, ErrNotRegular):
		return fmt.Errorf("%w: %q: %w", ErrExternalEdit, rel, err)
	case err != nil:
		return err
	case exists == want.absent, exists && sum != want.sum:
		return fmt.Errorf("%w: %q", ErrExternalEdit, rel)
	}
	return nil
}

// swapClass is what a name holds, read without following links.
type swapClass int

const (
	classAbsent swapClass = iota
	classNext             // the new bytes of the mark
	classOld              // the bytes Inkwell may replace (the recorded or checked ones)
	classHers             // anything else: other bytes, a link, a fifo, a file with two names, a folder
)

// classify says what name of r holds, info being its Lstat: it is read only if it is a regular
// file with one name, opened without following a link and checked to be the file found
// ([hashRegular]).
func classify(r *os.Root, name string, info fs.FileInfo, old, next string) (swapClass, error) {
	h := sha256.New()
	same, err := hashRegular(r, name, info, h)
	switch {
	case !same:
		return classHers, nil //nolint:nilerr // not a regular file with one name, or not the one found: not Inkwell's
	case err != nil:
		return 0, err
	}
	switch sum := hex.EncodeToString(h.Sum(nil)); {
	case next != "" && sum == next:
		return classNext, nil
	case old != "" && sum == old:
		return classOld, nil
	}
	return classHers, nil
}

// classifySwapLocked is [classify] for the swap file name.
func (p *Project) classifySwapLocked(name, old, next string) (swapClass, error) {
	info, err := p.swap.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return classAbsent, nil
	case err != nil:
		return 0, err
	}
	return classify(p.swap, name, info, old, next)
}

// classifyPathLocked is [classify] for rel in the project folder, reached through no link.
func (p *Project) classifyPathLocked(rel, old, next string) (swapClass, error) {
	info, err := p.lstatPath(rel)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return classAbsent, nil
	case err != nil:
		return classHers, nil //nolint:nilerr // a link on the way: not Inkwell's file
	}
	return classify(p.root, rel, info, old, next)
}

// disposeLocked judges the displaced file at the swap name name (relative to the project folder):
// Inkwell's previous bytes (old) are removed; anything else is hers, kept at a visible name beside
// rel and reported. On an error her file stays in the swap folder, under the mark.
func (p *Project) disposeLocked(name, rel, old string) error {
	base := strings.TrimPrefix(name, swapPath+"/")
	class, err := p.classifySwapLocked(base, old, "")
	if err != nil {
		return fmt.Errorf("project: judge the file displaced from %s: %w", rel, err)
	}
	switch class {
	case classAbsent:
		return nil
	case classOld:
		if err := p.swap.Remove(base); err != nil {
			return fmt.Errorf("project: remove the file displaced from %s: %w", rel, err)
		}
		return nil
	}
	_, err = p.keepLocked(name, rel)
	return err
}

// keepLocked moves the file at the swap name name to the first free of [Project.keptNames], opted
// out (FD-7), and queues the report. It returns the name used.
func (p *Project) keepLocked(name, rel string) (string, error) {
	p.hooks.at(func(h *projHooks) func(string) { return h.beforeKept }, rel)
	dst, moved, err := p.moveToFirstFreeAsideLocked(name, p.keptNames(rel))
	if !moved {
		if err != nil {
			return "", err
		}
		return "", fmt.Errorf("project: no free name to keep the file displaced from %s; it stays in %s", rel, name)
	}
	kept, kerr := p.keptLocked(rel, dst)
	return kept, errors.Join(err, kerr) // moved: reported whatever the rule's bookkeeping says
}

// keptNames are the names her file displaced from rel may be kept under, drawn lazily:
// SuffixedName(rel, keptTag, n) for n = 1 to 99, then the suffixed name with a random label, then
// [keptTries] draws of [keptFallbackName] in rel's folder, then as many in each folder above it.
func (p *Project) keptNames(rel string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for dst := range asideNames(rel, keptTag) {
			if !yield(dst) {
				return
			}
		}
		if !yield(SuffixedName(rel, keptTag+" "+p.keptLabel(), 1)) {
			return
		}
		for range keptTries {
			if !yield(keptFallbackName(rel, p.keptLabel())) {
				return
			}
		}
		// rel's folder may be gone (deleted by her): the folders above it, up to the project's.
		for dir := path.Dir(rel); dir != "."; {
			dir = path.Dir(dir)
			for range keptTries {
				if !yield(keptFallbackName(path.Join(dir, path.Base(rel)), p.keptLabel())) {
					return
				}
			}
		}
	}
}

// keptFallbackName is « inkwell-kept-<label><ext> » for her file displaced from rel, when no
// suffixed name fits: in rel's folder, or else in the nearest folder above it where the name fits
// [MaxPathLen] (the project folder always does); rel's extension ext is kept where it fits.
func keptFallbackName(rel, label string) string {
	dir, base := path.Split(rel)
	ext := ""
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		ext = base[i:]
	}
	for {
		for _, name := range []string{keptPrefix + label + ext, keptPrefix + label} {
			if len(name) <= MaxNameLen && len(dir)+len(name) <= MaxPathLen {
				return dir + name
			}
		}
		if dir == "" {
			return "" // a label too long for any folder: not a name
		}
		parent, _, ok := strings.CutLast(strings.TrimSuffix(dir, "/"), "/")
		dir = ""
		if ok {
			dir = parent + "/"
		}
	}
}

// keptLocked syncs the folder of the kept file dst and queues its report.
func (p *Project) keptLocked(rel, dst string) (string, error) {
	if err := store.ActiveSyncer.SyncDir(p.root, path.Dir(dst)); err != nil {
		return dst, fmt.Errorf("project: sync the folder of %s: %w", dst, err)
	}
	p.queueDisplaced(rel, dst)
	return dst, nil
}

// keptLabel is a random label of [keptLabelLen] base32 characters.
func (p *Project) keptLabel() string {
	if p.hooks != nil && p.hooks.random != nil {
		return p.hooks.random()
	}
	return rand.Text()[:keptLabelLen]
}

// settleSwapLocked settles the swap mark of rel, if any (§14 point 8, « Reprise après une
// panne »): rel holding the mark's new bytes is recorded as Inkwell's, and only then; each swap file
// holding the new bytes is removed; Inkwell's previous bytes (old) are put back at rel if it is
// absent, else removed; anything else is put back at rel if it is absent, else kept at a visible
// name and reported. The mark is cleared last, only once the swap files are gone, so that a crash
// during the settlement settles again, to the same end.
func (p *Project) settleSwapLocked(rel, old string) error {
	m, ok := p.swaps[rel]
	if !ok {
		return nil
	}
	if err := p.checkLeaseLocked(); err != nil {
		return err
	}
	at, err := p.classifyPathLocked(rel, old, m.Next)
	if err != nil {
		return fmt.Errorf("project: settle %s: %w", rel, err)
	}
	rollForward := at == classNext
	var errs []error
	for _, name := range []string{m.Temp, m.Aside} {
		class, err := p.classifySwapLocked(name, old, m.Next)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		switch {
		case class == classAbsent:
		case class == classNext:
			errs = append(errs, p.swap.Remove(name))
		case at == classAbsent:
			err := p.renameNoReplace(swapName(name), rel)
			switch {
			case err == nil:
				p.noteChanged(rel)
				at = class
				continue
			case errors.Is(err, fs.ErrExist):
				at = classHers // taken meanwhile
			case !errors.Is(err, fs.ErrNotExist):
				errs = append(errs, fmt.Errorf("project: put %s back at %s: %w", swapName(name), rel, err))
				continue
			}
			// Taken, or rel's folder deleted since: judged and kept, never left to fail forever.
			errs = append(errs, p.disposeLocked(swapName(name), rel, old))
		default:
			errs = append(errs, p.disposeLocked(swapName(name), rel, old))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("project: settle %s: %w", rel, err)
	}
	if err := p.syncPublishedLocked(rel); err != nil {
		return err
	}
	delete(p.swaps, rel)
	if _, owned := p.m.Files[rel]; owned && rollForward {
		return p.recordWrittenLocked(rel, m)
	}
	return p.saveMarkLocked(rel)
}

// settleAllLocked settles every mark, then removes the swap files no mark names: a temporary
// written before its mark holds Inkwell's bytes only. When a record could not be read, its mark
// may have named one of them, of hers: they are then all kept ([Project.keepUnnamedLocked]). It
// runs at open, before anything else writes.
func (p *Project) settleAllLocked() error {
	var errs []error
	for rel := range p.swaps {
		errs = append(errs, p.settleSwapLocked(rel, p.recordedLocked(rel)))
	}
	named := map[string]bool{}
	for _, m := range p.swaps {
		named[m.Temp], named[m.Aside] = true, true
	}
	entries, err := readDirEntries(p.swap)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, e := range entries {
		switch {
		case named[e.Name()]:
		case p.recordsSkipped:
			errs = append(errs, p.keepUnnamedLocked(e.Name()))
		default:
			errs = append(errs, p.swap.RemoveAll(e.Name()))
		}
	}
	return errors.Join(errs...)
}

// keepUnnamedLocked moves the swap file name, which no readable mark names, to a fallback kept
// name in the project folder, opted out: a temporary of Inkwell's bytes kept by mistake is a
// harmless duplicate, a loss of hers is not. No report: no path is known to raise the banner on.
func (p *Project) keepUnnamedLocked(name string) error {
	names := func(yield func(string) bool) {
		for range keptTries {
			if !yield(keptFallbackName("", p.keptLabel())) {
				return
			}
		}
	}
	dst, moved, err := p.moveToFirstFreeAsideLocked(swapName(name), names)
	if !moved {
		return errors.Join(err, fmt.Errorf("project: no free name to keep %s", swapName(name)))
	}
	if serr := store.ActiveSyncer.SyncDir(p.root, path.Dir(dst)); serr != nil {
		err = errors.Join(err, fmt.Errorf("project: sync the folder of %s: %w", dst, serr))
	}
	return err // moved: whatever the rule's bookkeeping says
}

// displaced is the report of her file displaced from rel and kept at kept.
type displaced struct{ rel, kept string }

// queueDisplaced queues the report of her file displaced from rel and kept at kept; it is
// delivered once p.mu is released ([Project.deliverDisplaced]).
func (p *Project) queueDisplaced(rel, kept string) {
	p.dispMu.Lock()
	p.displaced = append(p.displaced, displaced{rel, kept})
	p.dispMu.Unlock()
}

// deliverDisplaced hands the queued reports to the sink [WatchOptions.OnDisplaced] gave, outside
// every lock of the project (the sink may call back into it); without a sink they stay queued.
func (p *Project) deliverDisplaced() {
	p.dispMu.Lock()
	sink, queue := p.onDisplaced, p.displaced
	if sink != nil {
		p.displaced = nil
	}
	p.dispMu.Unlock()
	if sink == nil {
		return
	}
	for _, d := range queue {
		sink(d.rel, d.kept)
	}
}

// setDisplacedSink sets the sink of the reports and delivers those queued.
func (p *Project) setDisplacedSink(sink func(rel, kept string)) {
	p.dispMu.Lock()
	p.onDisplaced = sink
	p.dispMu.Unlock()
	p.deliverDisplaced()
}

// projSwapOps are the file operations of [recoverReplace] on the project.
type projSwapOps struct {
	p        *Project
	rel, old string
}

func (o projSwapOps) renameNoReplace(src, dst string) error { return o.p.renameNoReplace(src, dst) }
func (o projSwapOps) remove(name string) error {
	return o.p.swap.Remove(strings.TrimPrefix(name, swapPath+"/"))
}
func (o projSwapOps) judge(name string) error { return o.p.disposeLocked(name, o.rel, o.old) }
func (o projSwapOps) lstat(name string) (bool, error) {
	_, err := o.p.lstatPath(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
