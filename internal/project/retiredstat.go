package project

import (
	"io/fs"
	"time"
)

// racyMargin is how far behind the time of a check a modification time must lie for the stat to be trusted: a
// file written again within the same timestamp tick keeps its stat, and FAT, exFAT and some network shares tick
// every 2 s (the "racy git" trap, https://git-scm.com/docs/racy-git).
const racyMargin = 2 * time.Second

// retiredStat is what [Project.rememberRetired] saw of a retired path whose bytes it had just verified: the
// size, modification time and, where known (see [changeTime]), change time of the file that held the bytes Go
// kept. The change time catches a restored modification time (cp -p, touch -r, unzip). An entry exists only while the path is
// retired with those bytes: whoever sets or deletes p.retired[rel] clears it ([Project.unretireLocked]).
type retiredStat struct {
	size int64
	mod  time.Time
	ctim time.Time // zero when unknown
	hasC bool      // ctim is known
}

// newRetiredStat returns the stat of info.
func newRetiredStat(info fs.FileInfo) retiredStat {
	c, ok := changeTime(info)
	return retiredStat{size: info.Size(), mod: info.ModTime(), ctim: c, hasC: ok}
}

// matches reports whether info is the stat s was taken from. A change time known on one side only differs.
func (s retiredStat) matches(info fs.FileInfo) bool {
	o := newRetiredStat(info)
	return s.size == o.size && s.mod.Equal(o.mod) && s.hasC == o.hasC && s.ctim.Equal(o.ctim)
}

// sameChange reports whether a and b have the same change time, or none is known for either.
func sameChange(a, b fs.FileInfo) bool {
	ca, oka := changeTime(a)
	cb, okb := changeTime(b)
	return oka == okb && ca.Equal(cb)
}

// statOf returns the stat of rel, or nil if it cannot be taken. The caller holds p.mu or does not need it.
func (p *Project) statOf(rel string) fs.FileInfo {
	info, err := p.root.Stat(rel)
	if err != nil {
		return nil
	}
	return info
}

// rememberRetired records that the bytes at the retired path rel are still the ones Go kept, for the stat
// before, taken before they were hashed. It records nothing if the file's stat changed meanwhile (the hash
// may then describe other bytes), or if its modification time is not strictly older than the time of this check
// minus [racyMargin], statTime being the time just before before was taken (a later write could then leave the stat as it is): the next pass hashes once more. Nothing is persisted: after a restart the first pass hashes once. The
// caller holds p.mu.
func (p *Project) rememberRetired(rel string, before fs.FileInfo, statTime time.Time) {
	after := p.statOf(rel)
	if !sameStat(before, after) || !after.ModTime().Before(statTime.Add(-racyMargin)) {
		delete(p.retiredStats, rel)
		return
	}
	p.retiredStats[rel] = newRetiredStat(after)
}

// RetiredUnchanged reports whether Go retired rel and the file still has the size, modification time and change time it had
// when its bytes were last verified to be the ones Go kept (the refusal of a claim with [ErrRetired]): it
// needs no read to know that a claim would be refused again. False for a path never verified, which is the
// case after a restart, or whose stat differs.
func (p *Project) RetiredUnchanged(rel string, info fs.FileInfo) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.retiredUnchangedLocked(rel, info)
}

// unretireLocked makes rel a path Go no longer retires, with the cache of its verified stat. The caller holds p.mu.
func (p *Project) unretireLocked(rel string) {
	delete(p.retired, rel)
	delete(p.retiredStats, rel)
}

// retiredUnchangedLocked is [Project.RetiredUnchanged]. It drops a cache entry that no longer applies: the stat differs. The caller holds p.mu.
func (p *Project) retiredUnchangedLocked(rel string, info fs.FileInfo) bool {
	s, cached := p.retiredStats[rel]
	if !cached {
		return false
	}
	if !s.matches(info) {
		delete(p.retiredStats, rel)
		return false
	}
	return true
}

// statAt is a stat tagged with the time just before it was taken.
type statAt struct {
	fs.FileInfo
	at time.Time
}

// StatAt tags info with at, the time read just before the stat was taken, which is what the racy margin is measured
// from (https://git-scm.com/docs/racy-git: "older than the time the stat was taken minus the margin"). [Project.OpenFile]
// returns its stat so tagged; [Project.ClaimBlob] trusts a read stat only when it is.
func StatAt(info fs.FileInfo, at time.Time) fs.FileInfo { return statAt{FileInfo: info, at: at} }

// statTimeOf returns the time tagged on info by [StatAt], zero when it has none (then no stat is old enough).
func statTimeOf(info fs.FileInfo) time.Time {
	if s, ok := info.(statAt); ok {
		return s.at
	}
	return time.Time{}
}
