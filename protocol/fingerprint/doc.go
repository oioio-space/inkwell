// SPDX-License-Identifier: MPL-2.0

// Package fingerprint derives the four words two people compare aloud before one lets the other into a document
// (spec §8.9.6, « Mise en mots »): the SHA-256 digest of an Ed25519 identity and its ML-DSA-65 key, an Argon2id tag of
// that digest, its top 44 bits as four 11-bit indices, and the entry of the English BIP-39 list at each index. The
// words are English whatever the interface language (decision W105); no other list is used.
//
// The package is pure (no I/O) and goes by the vectors of fingerprint.json; Argon2id costs 64 MiB and tens of
// milliseconds per call, so a caller that asks often caches by digest (internal/identity does).
package fingerprint
