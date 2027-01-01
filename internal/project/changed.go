package project

import "strings"

// This file is the one notice of what Inkwell itself does to the folder (AP-1): each step that writes, puts back, moves
// or removes a visible file notes its path under p.mu, and each method that reaches such a step defers the delivery
// before it locks. What another program does is the watcher's to tell ([WatchOptions.OnDisk], AP-2).

// SetOnWrite sets what receives the path of each visible file Inkwell changes, once the bytes are on the disk and
// outside every lock of the project, so it may call back into it. Nil: nothing is told.
func (p *Project) SetOnWrite(fn func(rel string)) {
	p.dispMu.Lock()
	defer p.dispMu.Unlock()
	p.onWrite = fn
}

// noteChanged queues, of rels, the visible paths whose files Inkwell just changed, for [Project.deliverChanged]. The
// state the watcher last read of them is forgotten: it compares with the record again, and so does not tell our own
// change a second time. The caller holds p.mu.
func (p *Project) noteChanged(rels ...string) {
	p.dispMu.Lock()
	defer p.dispMu.Unlock()
	for _, rel := range rels {
		delete(p.onDisk, rel)
		if p.onWrite != nil && !strings.HasPrefix(rel, swapPath+"/") {
			p.changed = append(p.changed, rel)
		}
	}
}

// deliverChanged hands the queued paths to the sink. The caller does not hold p.mu.
func (p *Project) deliverChanged() {
	p.dispMu.Lock()
	sink, queue := p.onWrite, p.changed
	p.changed = nil
	p.dispMu.Unlock()
	if sink == nil {
		return
	}
	for _, rel := range queue {
		sink(rel)
	}
}

// OwnsText reports whether rel is a text Inkwell writes: the change of one abandons a compilation (AP-3).
func (p *Project) OwnsText(rel string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, owned := p.m.Files[rel]
	_, isBlob := blobRef(p.m.Tree[rel])
	return owned && !isBlob
}
