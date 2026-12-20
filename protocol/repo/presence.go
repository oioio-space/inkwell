// SPDX-License-Identifier: MPL-2.0

package repo

import (
	"slices"
	"strings"
	"unicode/utf8"
)

//go:generate go run genpresence.go

// The PF-5 reasons of spec §9.5, stable: they are the expect.reason of the vectors.
const (
	reasonPresenceType    = "presence.type"
	reasonPresenceKey     = "presence.key"
	reasonPresenceChannel = "presence.channel"
	reasonPresenceState   = "presence.state"
	reasonPresenceName    = "presence.name"
	reasonPresenceNameLen = "presence.name.len"
	reasonPresenceNameH   = "presence.name.h"
	reasonPresenceFile    = "presence.file"
	reasonPresenceAnchor  = "presence.anchor"
	reasonPresenceHead    = "presence.head"
)

const (
	presenceNameMax = 128 // bytes of UTF-8 (PF-4)
	presenceCursor  = 64  // bytes of UTF-8 of an anchor or a head
	nodeIDLen       = 32  // lowercase hexadecimal characters of a G node id (PF-1)
)

// presenceChannels lists the four channels, in the order PF-5 judges the values of a snapshot.
var presenceChannels = []string{"name", "file", "anchor", "head"}

// inH reports whether r is in the set H of spec §9.5 PF-4: presenceH, generated from protocol/testdata/presence-h.json.
func inH(r rune) bool {
	for _, rg := range presenceH {
		if r < rg[0] {
			return false
		}
		if r <= rg[1] {
			return true
		}
	}
	return false
}

// PresenceName is what a sender announces for the name s (spec §9.5 PF-4): s without any code point of H, cut to at
// most 128 bytes of UTF-8 at a code point boundary. The receiver refuses nothing of what it returns.
func PresenceName(s string) string {
	s = strings.Map(func(r rune) rune {
		if inH(r) {
			return -1
		}
		return r
	}, s)
	if len(s) <= presenceNameMax {
		return s
	}
	cut := presenceNameMax
	for !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// hasUnknownKey reports whether m has a key outside allowed.
func hasUnknownKey(m map[string]any, allowed ...string) bool {
	for k := range m {
		if !slices.Contains(allowed, k) {
			return true
		}
	}
	return false
}

// nodeID reports whether s is the 32 lowercase hexadecimal characters of a G node id (spec §9.5 PF-1).
func nodeID(s string) bool {
	if len(s) != nodeIDLen {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// channelReason is the PF-5 reason why value is not a valid value of the channel key, or "" when it is.
func channelReason(key string, value any) string {
	s, isText := value.(string)
	switch key {
	case "name":
		switch {
		case !isText:
			return reasonPresenceName
		case len(s) > presenceNameMax:
			return reasonPresenceNameLen
		case strings.IndexFunc(s, inH) >= 0:
			return reasonPresenceNameH
		}
	case "file":
		if !isText || !nodeID(s) {
			return reasonPresenceFile
		}
	case "anchor":
		if !isText || len(s) > presenceCursor {
			return reasonPresenceAnchor
		}
	case "head":
		if !isText || len(s) > presenceCursor {
			return reasonPresenceHead
		}
	default:
		return reasonPresenceChannel
	}
	return ""
}

// presenceReason is the PF-5 reason why the __presence payload p is refused, or "" when it is valid: the four
// messages are closed maps; the first reason of the table's order wins, the values in the order of presenceChannels.
func presenceReason(p map[string]any) string {
	switch t, _ := p["type"].(string); t {
	case "heartbeat", "goodbye":
		if hasUnknownKey(p, "type") {
			return reasonPresenceKey
		}
	case "update":
		if hasUnknownKey(p, "type", "channel", "value") {
			return reasonPresenceKey
		}
		ch, _ := p["channel"].(string)
		if !slices.Contains(presenceChannels, ch) {
			return reasonPresenceChannel
		}
		return channelReason(ch, p["value"])
	case "snapshot":
		state, isMap := p["state"].(map[string]any)
		if hasUnknownKey(p, "type", "state") || isMap && hasUnknownKey(state, presenceChannels...) {
			return reasonPresenceKey
		}
		if !isMap {
			return reasonPresenceState
		}
		for _, ch := range presenceChannels {
			if v, ok := state[ch]; ok {
				if reason := channelReason(ch, v); reason != "" {
					return reason
				}
			}
		}
	default:
		return reasonPresenceType
	}
	return ""
}
