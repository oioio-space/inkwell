// SPDX-License-Identifier: MPL-2.0

package invite

import (
	"errors"
	"fmt"

	"github.com/oioio-space/inkwell/protocol/fingerprint"
)

// The refusals of [AskCheck] (spec §8.9.6, AV-1 and AV-2; vectors lobby_ask_check, `why`).
var (
	// ErrEntryIllegible says that what the person typed is not four words of the list (« Saisie des mots »): nothing is
	// connected and nothing is sent. It wraps the reason ([fingerprint.ErrNotAZ], [fingerprint.ErrNotAWord] or
	// [fingerprint.ErrEntryCount]).
	ErrEntryIllegible = errors.New("invite: the entry is not four words of the list")
	// ErrWordsDiffer says that the words of the connection's identity and proven key are not those the person typed: the
	// Ask is not written and the request ends without a new attempt (§8.2.3, IV-5).
	ErrWordsDiffer = errors.New("invite: the words are not those of the device that was reached")
)

// CheckEntry reports whether entry reads as four words of the list: nil, or [ErrEntryIllegible].
func CheckEntry(entry string) error {
	_, err := readEntry(entry)
	return err
}

func readEntry(entry string) ([4]uint16, error) {
	idx, err := fingerprint.ParseEntry(entry)
	if err != nil {
		return idx, fmt.Errorf("%w: %w", ErrEntryIllegible, err)
	}
	return idx, nil
}

// AskCheck is the comparison the device that joins makes before it writes an Ask (spec §8.9.6, AV-1): host is the
// Ed25519 identity the TLS handshake of the connection authenticated, provenKey the ML-DSA-65 key proven on that same
// connection, entry what the person typed from the host's screen. It returns nil when the four words of host and
// provenKey are the person's, [ErrEntryIllegible] when the entry does not read (decided first, before any key is
// hashed), and [ErrWordsDiffer] otherwise, a key or an identity of the wrong size included: there are no words for it, so
// it never matches. It is pure; the caller writes the Ask only on nil.
func AskCheck(host, provenKey []byte, entry string) error {
	want, err := readEntry(entry)
	if err != nil {
		return err
	}
	d, err := fingerprint.Digest(host, provenKey)
	if err != nil || fingerprint.Indices(fingerprint.Tag(d)) != want {
		return ErrWordsDiffer
	}
	return nil
}
