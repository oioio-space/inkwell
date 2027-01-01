package project

import (
	"fmt"
)

// AdoptInPlace is « Resynchroniser » on her file rel when the published document doc, whose genesis
// her bytes are, is already projected at the suffixed path aside (FD-6, ED-15): in one operation
// under p.mu it claims rel for doc (as a free [Project.ClaimText] does, the claim pending until
// [Project.SettleClaim]), unbinds aside (Go stops owning it) and deletes the copy there.
//
// The two checks come first, so a refusal changes nothing: her file at rel is the text whose
// SHA-256 is sum (else [ErrExternalEdit], the webview reads again), and the copy at aside is the
// text whose SHA-256 is asideSum, the one the webview read and merged (ED-7: an edit of the copy
// made since stays, and [ErrExternalEdit] is returned). Go must own aside ([ErrNotOwned] otherwise:
// a copy it did not write is hers and is never removed). The claim's own refusals apply
// ([ErrOptedOut], [ErrOwned], [ErrRetired], [ErrClaimInFlight]).
func (p *Project) AdoptInPlace(rel string, sum [32]byte, point []byte, doc, aside string, asideSum [32]byte) error {
	if err := checkClaimArgs(point, doc); err != nil {
		return err
	}
	for _, name := range []string{rel, aside} {
		if err := listedValid(name); err != nil {
			return err
		}
	}
	if rel == aside {
		return fmt.Errorf("%w: %q is both the path and its copy", ErrNotOwned, rel)
	}
	defer p.deliverChanged() // after p.mu is released: the sink may call back
	p.mu.Lock()
	defer p.mu.Unlock()
	if refused := p.excluded(rel); refused { // first, whatever the copy: the reason the webview acts on
		return fmt.Errorf("%w: %q", ErrOptedOut, rel)
	}
	if _, owned := p.m.Files[aside]; !owned {
		return fmt.Errorf("%w: %q", ErrNotOwned, aside)
	}
	exists, err := p.regular(aside)
	if err != nil {
		return err
	}
	if exists {
		if _, _, err := p.checkTextSum(aside, asideSum); err != nil {
			return err
		}
	}
	if err := p.claimLocked(rel, sum, point, doc, true); err != nil {
		return err
	}
	return p.dropFileLocked(aside, exists)
}
