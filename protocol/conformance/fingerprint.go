// SPDX-License-Identifier: MPL-2.0

package conformance

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/fingerprint"
)

// The decoders of fingerprint.json (spec §8.9.6, §8.9.8): the whole derivation of the four words, its bit window, and the
// English list, through protocol/fingerprint.
func init() {
	decoderTable["fingerprint_v2"] = decoderSpec{hasInput: true, check: (*referenceCase).fingerprintV2}
	decoderTable["fingerprint_indices"] = decoderSpec{hasInput: true, check: (*referenceCase).fingerprintIndices}
	decoderTable["fingerprint_wordlist"] = decoderSpec{check: (*referenceCase).fingerprintWordlist}
	decoderTable["fingerprint_entry"] = decoderSpec{check: (*referenceCase).fingerprintEntry}
}

// fingerprintEntry reads context.entry as a person's typed words (« Saisie des mots », block PQ1d2c6): the four indices
// of an accepted entry, or the one cause of a refused one.
func (c *referenceCase) fingerprintEntry() error {
	ctx, err := c.v2Context()
	if err != nil {
		return err
	}
	idx, perr := fingerprint.ParseEntry(ctx["entry"])
	if err := c.verdictIs(perr == nil); err != nil {
		return err
	}
	if perr == nil {
		return c.matchExpect(map[string]any{"indices": idx})
	}
	return c.matchExpect(map[string]any{"why": fingerprint.EntryWhy(perr)})
}

// fingerprintV2 reads the input as id || key and checks every intermediate value of the derivation.
func (c *referenceCase) fingerprintV2() error {
	if len(c.input) != fingerprint.IdentityBytes+protocol.BoundKeyBytes {
		return fmt.Errorf("input is %d bytes, want %d", len(c.input), fingerprint.IdentityBytes+protocol.BoundKeyBytes)
	}
	digest, derr := fingerprint.Digest(c.input[:fingerprint.IdentityBytes], c.input[fingerprint.IdentityBytes:])
	if err := c.verdictIs(derr == nil); err != nil || derr != nil {
		return err // a refusal the vector expects is a pass
	}
	tag := fingerprint.Tag(digest)
	idx := fingerprint.Indices(tag)
	return c.matchExpect(map[string]any{
		"digest_hex": hex.EncodeToString(digest[:]), "tag_hex": hex.EncodeToString(tag[:]),
		"indices": idx, "words_en": fingerprint.Words(idx),
	})
}

// fingerprintIndices reads the input as a tag and checks its four indices.
func (c *referenceCase) fingerprintIndices() error {
	if len(c.input) != 8 {
		return fmt.Errorf("tag is %d bytes, want 8", len(c.input))
	}
	return c.matchExpect(map[string]any{"indices": fingerprint.Indices([8]byte(c.input))})
}

// fingerprintWordlist checks the English list: the hash of its file, its size and some entries.
func (c *referenceCase) fingerprintWordlist() error {
	ctx, err := c.v2Context()
	if err != nil {
		return err
	}
	if ctx["lang"] != "en" {
		return fmt.Errorf("context lang %q: the comparison has one list, English", ctx["lang"])
	}
	// The list is read through Words, entry by entry: its file is these words, one per line.
	var file strings.Builder
	distinct := map[string]bool{}
	list := make([]string, 2048)
	for i := range list {
		list[i] = fingerprint.Words([4]uint16{uint16(i)})[0]
		file.WriteString(list[i] + "\n")
		distinct[list[i]] = true
	}
	sum := sha256.Sum256([]byte(file.String()))
	samples := map[string]string{}
	for _, i := range []int{0, 1, 1024, 2047} {
		samples[fmt.Sprint(i)] = list[i]
	}
	return c.matchExpect(map[string]any{"sha256_hex": hex.EncodeToString(sum[:]), "count": len(distinct), "samples": samples})
}
