// SPDX-License-Identifier: MPL-2.0

// Package sig verifies the signatures of protocol objects: Ed25519 keys and
// signatures with the exact verdict of spec §3.2-§3.3, and the composite
// ML-DSA-65 + Ed25519 signatures of §3.5 (sigalg 2, RFC 10073).
package sig
