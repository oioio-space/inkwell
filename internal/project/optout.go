package project

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	pathpkg "path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/oioio-space/inkwell/internal/store"
)

// The per-device opt-out store (FM1a, FD-6): « Ne pas synchroniser » is this device's, kept in
// .inkwell/optout as anchored gitignore lines, one record per rule, never sent to a peer. One
// predicate, [Project.excluded], holds the store and IG-4's built-ins; [Project.List], the free claim
// and [Project.ApplyTree] ask it, the last two under p.mu.

const (
	// optOutDir is the folder of .inkwell/ that holds the rules, in a store of its own like ownedDir.
	optOutDir = "optout"
	// optOutPrefix is the first component of the key of every rule.
	optOutPrefix = "r"
	// maxRuleLine bounds a stored line: an anchored path and a slash.
	maxRuleLine = MaxPathLen + 8
)

var (
	// ErrShared refuses an opt-out of a file Go owns: it is shared already (IG-5), and its new
	// changes keep syncing.
	ErrShared = errors.New("project: file already shared")
	// ErrOptedOut is the person's opt-out rule covering a path (FD-4, FD-6): a claim of it is refused, and the
	// [Rejection] of a tree entry Go will not write there wraps it (« Projection »). One fact, one sentinel (FM1b-4f2).
	ErrOptedOut = errors.New("project: path opted out on this device")
)

// builtinLines are IG-4's defaults that need no rule: what the system litters and the version
// control folders. Declared output folders join them when a project setting declares one (none
// today: compilation writes outside the project).
var builtinLines = []string{".DS_Store", "Thumbs.db", "desktop.ini", "*~", "*.swp", ".git/", ".jj/"}

// builtinPatterns are builtinLines, compiled once.
var builtinPatterns = compileLines(builtinLines)

// linePattern is one gitignore line, read for a file path.
type linePattern struct {
	// parts are the line's components, each a glob of path.Match for one name.
	parts []string
	// anchored is true for a line that has a slash at its start or in its middle: it matches from the
	// project folder. Without one, it matches a name at any depth.
	anchored bool
	// dirOnly is true for a line that ends with a slash: it matches folders, so a file only by a
	// folder above it.
	dirOnly bool
}

// parseLine reads a line. It holds no negation, no escape but a class, and no **, none of which
// FM1a writes.
func parseLine(line string) linePattern {
	var lp linePattern
	if strings.HasSuffix(line, "/") {
		lp.dirOnly = true
		line = line[:len(line)-1]
	}
	lp.anchored = strings.Contains(line, "/")
	lp.parts = strings.Split(strings.TrimPrefix(line, "/"), "/")
	return lp
}

// matches reports whether the pattern covers the file whose folded components are parts: the file
// itself, or a folder above it (what a folder covers, its files are covered with it).
func (lp linePattern) matches(parts []string) bool {
	if lp.anchored {
		if len(parts) < len(lp.parts) {
			return false
		}
		for i, pat := range lp.parts {
			if ok, err := pathpkg.Match(pat, parts[i]); err != nil || !ok {
				return false
			}
		}
		return !lp.dirOnly || len(parts) > len(lp.parts)
	}
	for i, name := range parts {
		if ok, err := pathpkg.Match(lp.parts[0], name); err == nil && ok && (!lp.dirOnly || i < len(parts)-1) {
			return true
		}
	}
	return false
}

// optOutSet is the rules of one device, in memory. The caller holds p.mu.
type optOutSet struct {
	// lines maps the folded line, which identifies a rule, to the line as it was spelled.
	lines map[string]string
	// pats is the compiled form of the folded lines.
	pats []linePattern
}

// rebuild compiles lines in the order of their keys, so that a rule's place never depends on the
// order a map yields.
func (s *optOutSet) rebuild() {
	s.pats = compileLines(slices.Sorted(maps.Keys(s.lines)))
}

// compileLines compiles gitignore lines, after folding them like the paths they are matched with.
func compileLines(lines []string) []linePattern {
	pats := make([]linePattern, 0, len(lines))
	for _, l := range lines {
		pats = append(pats, parseLine(foldLine(l)))
	}
	return pats
}

// foldLine is the form a line is matched in: case folded and normalized (CollisionKey). A line
// holds no separator but /.
func foldLine(line string) string { return CollisionKey(line) }

// foldPath is the form a path is matched in: native separators become /, then [CollisionKey]
// (FD-6 « Correspondance »): go-git's matcher is case sensitive, so a rule on Private/secret.txt
// would otherwise miss private/secret.txt on APFS or NTFS.
func foldPath(rel string) string { return CollisionKey(strings.ReplaceAll(rel, `\`, "/")) }

// ruleLine is the anchored gitignore line that covers rel (a folder, with all it holds, when
// folder). A [ is spelled [[], a class of its own, so that no matcher reads it as the start of a
// class (Windows has no backslash escape in go-git's); the other characters a pattern reads (* ? \)
// are refused in names ([ValidateName]).
func ruleLine(rel string, folder bool) string {
	line := "/" + strings.ReplaceAll(rel, "[", "[[]")
	if folder {
		line += "/"
	}
	return line
}

// excluded reports whether the path rel is not shared by this device: a rule of the store covers
// it, or IG-4 does. It is the one predicate (FD-6). The caller holds p.mu.
func (p *Project) excluded(rel string) bool {
	parts := strings.Split(foldPath(rel), "/")
	return matchesAny(builtinPatterns, parts) || matchesAny(p.optout.pats, parts)
}

// builtinExcluded reports whether IG-4's built-ins cover rel, whatever the store holds.
func builtinExcluded(rel string) bool {
	return matchesAny(builtinPatterns, strings.Split(foldPath(rel), "/"))
}

// matchesAny reports whether one of pats covers the file whose folded components are parts.
func matchesAny(pats []linePattern, parts []string) bool {
	return slices.ContainsFunc(pats, func(lp linePattern) bool { return lp.matches(parts) })
}

// OptedOut reports whether this device does not share rel (see excluded).
func (p *Project) OptedOut(rel string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.excluded(rel)
}

// OptOutLines returns the stored rules, as gitignore lines in order.
func (p *Project) OptOutLines() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Sorted(maps.Values(p.optout.lines))
}

// SetOptOut records that this device does not share the file rel, or, with folder, the folder rel
// with every file under it that is not shared yet and every file created there later (FD-6). It
// refuses a file Go owns with [ErrShared]: opting out never withdraws a document already admitted
// (IG-5), where a folder rule leaves the files shared before it as they are. It refuses a path
// [ValidatePath] or the list refuses. Setting a rule twice is setting it once.
func (p *Project) SetOptOut(rel string, folder bool) error {
	rel, err := optOutPath(rel)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !folder && p.ownsFolded(rel) {
		return fmt.Errorf("%w: %q", ErrShared, rel)
	}
	return p.addRuleLocked(ruleLine(rel, folder))
}

// LiftOptOut removes every rule of this device that covers rel, a folder when folder (« Resynchroniser »,
// FD-6): the rule SetOptOut made for rel itself and the rule of each folder above it, a file's rule included when
// its name has since become a folder. A rule that does not cover rel stays, one below a lifted folder included,
// and the ordinary rules apply from then on. It removes the rule of rel first, then the folders from inner to
// outer, and stops at the first error: the outermost rule goes last, so a failure under a folder rule shares
// nothing.
func (p *Project) LiftOptOut(rel string, folder bool) error {
	rel, err := optOutPath(rel)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, line := range coveringLines(rel, folder) {
		if err := p.removeRuleLocked(line); err != nil {
			return err
		}
	}
	return nil
}

// LiftPlan is what [Project.LiftOptOut] would do, for the question asked before it shares.
type LiftPlan struct {
	// Folder is the outermost ruled folder it would lift, spelled as the path asked about spells it, "" for none.
	Folder string
	// Freed is the listed files that would stop being excluded, in the listing's order.
	Freed []string
}

// LiftPreview is the dry run of [Project.LiftOptOut] on rel and folder: it changes no rule. It returns an error
// for a path LiftOptOut refuses, or when the folder cannot be listed.
func (p *Project) LiftPreview(rel string, folder bool) (LiftPlan, error) {
	rel, err := optOutPath(rel)
	if err != nil {
		return LiftPlan{}, err
	}
	var all []listed
	if err := p.listDir(p.root, "", 0, &all); err != nil {
		return LiftPlan{}, fmt.Errorf("project: list: %w", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	left := maps.Clone(p.optout.lines)
	for _, line := range coveringLines(rel, folder) {
		delete(left, foldLine(line))
	}
	stay := compileLines(slices.Collect(maps.Keys(left)))
	plan := LiftPlan{Folder: p.ruleFolderLocked(rel, folder)}
	for _, f := range p.classifyLocked(all) {
		// Liftable leaves out what a built-in keeps private: no lift frees it.
		if f.Liftable && !matchesAny(stay, strings.Split(foldPath(f.Path), "/")) {
			plan.Freed = append(plan.Freed, f.Path)
		}
	}
	return plan, nil
}

// coveringFolders returns the folders whose rule covers rel, outermost first: each folder above rel, and rel
// itself when it is a folder. Each is a prefix of rel.
func coveringFolders(rel string, folder bool) []string {
	var out []string
	for i, c := range rel {
		if c == '/' {
			out = append(out, rel[:i])
		}
	}
	if folder {
		out = append(out, rel)
	}
	return out
}

// coveringLines returns the lines of the rules that can cover rel, in the order they are lifted: its own, then
// each folder above it from inner to outer.
func coveringLines(rel string, folder bool) []string {
	lines := []string{ruleLine(rel, false)}
	if folder {
		lines = folderLines(rel)
	}
	for _, above := range slices.Backward(coveringFolders(rel, false)) {
		lines = append(lines, folderLines(above)...)
	}
	return lines
}

// folderLines returns the lines of the rules that cover the folder rel: its folder rule, and the rule of a file
// of that name, which holds once the name has become a folder.
func folderLines(rel string) []string {
	return []string{ruleLine(rel, true), ruleLine(rel, false)}
}

// ruleFolderLocked returns the outermost of the [coveringFolders] of rel that a rule of the store names, spelled
// as rel spells it, "" for none. The caller holds p.mu.
func (p *Project) ruleFolderLocked(rel string, folder bool) string {
	if len(p.optout.lines) == 0 {
		return "" // the usual project: a listing of 10000 files folds no prefix
	}
	for _, f := range coveringFolders(rel, folder) {
		if slices.ContainsFunc(folderLines(f), p.ruleStoredLocked) {
			return f
		}
	}
	return ""
}

// ruleStoredLocked reports whether the store holds the rule line. The caller holds p.mu.
func (p *Project) ruleStoredLocked(line string) bool {
	_, ok := p.optout.lines[foldLine(line)]
	return ok
}

// optOutPath checks the path of a rule: a valid, listed one, with / for separators.
func optOutPath(rel string) (string, error) {
	rel = strings.ReplaceAll(rel, `\`, "/")
	if err := ValidatePath(rel); err != nil {
		return "", err
	}
	if !listedPath(rel) {
		return "", fmt.Errorf("project: %s: %w", rel, fs.ErrNotExist)
	}
	return rel, nil
}

// ownsFolded reports whether Go owns a file whose folded path is that of rel. The caller holds p.mu.
func (p *Project) ownsFolded(rel string) bool {
	key := foldPath(rel)
	for f := range p.m.Files {
		if foldPath(f) == key {
			return true
		}
	}
	return false
}

// addRuleLocked stores line. The caller holds p.mu. The record is written before the rule applies,
// so that a crash never leaves a rule in memory that the disk does not have, and the reverse
// (a rule on disk only) is the safe side.
func (p *Project) addRuleLocked(line string) error {
	key := foldLine(line)
	if _, ok := p.optout.lines[key]; ok {
		return nil
	}
	data, err := json.Marshal(optOutRec{Line: line})
	if err != nil {
		return fmt.Errorf("project: encode a rule: %w", err)
	}
	if err := p.optoutKV.Save(optOutKey(key), data); err != nil {
		return fmt.Errorf("project: save a rule: %w", err)
	}
	p.optout.lines[key] = line
	p.optout.rebuild()
	return nil
}

// removeRuleLocked deletes line, if it is stored. The caller holds p.mu. The rule leaves memory
// first only once the record is gone.
func (p *Project) removeRuleLocked(line string) error {
	key := foldLine(line)
	if _, ok := p.optout.lines[key]; !ok {
		return nil
	}
	if err := p.optoutKV.Remove(optOutKey(key)); err != nil && !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("project: remove a rule: %w", err)
	}
	delete(p.optout.lines, key)
	p.optout.rebuild()
	return nil
}

// optOutRec is the record of one rule.
type optOutRec struct {
	// Line is the anchored gitignore line, as it was spelled.
	Line string `json:"line"`
}

// decodeOptOutRec parses a record and refuses a line Go never writes: not anchored, not UTF-8,
// over [maxRuleLine] bytes, or holding a control character.
func decodeOptOutRec(data []byte) (string, error) {
	var r optOutRec
	if err := json.Unmarshal(data, &r); err != nil {
		return "", fmt.Errorf("project: invalid rule: %w", err)
	}
	if !strings.HasPrefix(r.Line, "/") || len(r.Line) > maxRuleLine || !utf8.ValidString(r.Line) ||
		strings.ContainsFunc(r.Line, func(c rune) bool { return c < ' ' || c == 0x7f }) {
		return "", errors.New("project: invalid rule")
	}
	return r.Line, nil
}

// optOutKey is the key of the record of the rule whose folded line is key.
func optOutKey(key string) []string {
	sum := sha256.Sum256([]byte(key))
	return []string{optOutPrefix, hex.EncodeToString(sum[:])}
}

// openOptOut opens the store of the rules under .inkwell/optout and loads them. A record that
// cannot be read is left out: a rule is lost then, which a restart cannot tell from none; the
// store checks every value, so only damage it could not recover loses one.
func (p *Project) openOptOut() error {
	if err := p.inkwell.MkdirAll(optOutDir, 0o700); err != nil {
		return fmt.Errorf("project: create %s: %w", optOutDir, err)
	}
	root, err := p.inkwell.OpenRoot(optOutDir)
	if err != nil {
		return fmt.Errorf("project: open %s: %w", optOutDir, err)
	}
	kv, err := store.Open(root)
	if err != nil {
		_ = root.Close()
		return err
	}
	p.optoutRoot, p.optoutKV = root, kv
	entries, err := kv.LoadRange([]string{optOutPrefix})
	if err != nil && !errors.Is(err, store.ErrCorrupt) {
		return fmt.Errorf("project: read the rules: %w", err)
	}
	for _, e := range entries {
		if line, err := decodeOptOutRec(e.Data); err == nil {
			p.optout.lines[foldLine(line)] = line
		}
	}
	p.optout.rebuild()
	return nil
}

// closeOptOut releases the store of the rules.
func (p *Project) closeOptOut() error {
	if p.optoutRoot == nil {
		return nil
	}
	return p.optoutRoot.Close()
}
