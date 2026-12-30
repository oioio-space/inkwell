package bridge

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"

	"github.com/oioio-space/inkwell/internal/project"
)

// The first byte of the OpListFiles and OpFileInfo payloads. A layout change
// bumps the constant of that payload alone, so a webview and a Go side of
// different ages fail cleanly instead of misreading each other.
const (
	// fileListVersion is 3: version 1 carried a kind byte per entry, dropped
	// when the interface took over classifying file names. FM1a added the Owned and OptOut flag
	// bits, FM1b the Retired one to an entry: the layout stayed, so did the version (ADR 0027 rule 10).
	// FM1a5 appended the ruled folder's length to an entry, hence version 3.
	fileListVersion = 3
	fileInfoVersion = 1
	liftPlanVersion = 1
)

// Flags of a file list entry and of a file info payload.
const (
	flagMain        = 1 << 0 // list entry: the project's main document
	flagListOwned   = 1 << 1 // list entry: Go owns the file
	flagListOptOut  = 1 << 2 // list entry: this device does not share the file (FD-6)
	flagListRetired = 1 << 3 // list entry: Go retired the file and its bytes are unchanged (FD-1 condition 9)
	// list entry: this device's rules alone keep the file private; never without flagListOptOut (FM1a5).
	flagListLiftable = 1 << 4
	flagBOM          = 1 << 0 // info: the file starts with a byte order mark
	flagMixed        = 1 << 1 // info: the file mixed line endings
	flagOwned        = 1 << 2 // info: Go owns the file (Inkwell wrote it, or the person claimed it)
)

// EncodeFileList serializes files as the payload of an OpListFiles response:
//
//	version u8 | count u32 | count × (flags u8 | size u64 | len u16 | path | rule u16)
//
// flags bit 0 is Main, bit 1 Owned, bit 2 OptOut, bit 3 Retired, bit 4 Liftable; rule is the length in bytes of the
// prefix of path that is RuleFolder, 0 for none. It returns an error wrapping [ErrMalformed] if a file is invalid or
// the result would not fit a frame.
func EncodeFileList(files []project.File) ([]byte, error) {
	size := 1 + 4
	for _, f := range files {
		if f.Size < 0 || f.Path == "" || len(f.Path) > math.MaxUint16 {
			return nil, fmt.Errorf("%w: file entry %q", ErrMalformed, f.Path)
		}
		if f.Liftable && !f.OptOut {
			return nil, fmt.Errorf("%w: file entry %q is liftable but not opted out", ErrMalformed, f.Path)
		}
		if f.RuleFolder != "" {
			if below, ok := strings.CutPrefix(f.Path, f.RuleFolder); !ok || !strings.HasPrefix(below, "/") {
				return nil, fmt.Errorf("%w: %q is no folder of %q", ErrMalformed, f.RuleFolder, f.Path)
			}
		}
		size += 1 + 8 + 2 + len(f.Path) + 2
	}
	if size > maxStoreWire-respHeaderLen {
		return nil, fmt.Errorf("%w: file list of %d bytes", ErrMalformed, size)
	}
	b := make([]byte, 0, size)
	b = append(b, fileListVersion)
	b = binary.BigEndian.AppendUint32(b, uint32(len(files))) // #nosec G115 -- size bounds the count.
	for _, f := range files {
		var flags byte
		if f.Main {
			flags |= flagMain
		}
		if f.Owned {
			flags |= flagListOwned
		}
		if f.OptOut {
			flags |= flagListOptOut
		}
		if f.Retired {
			flags |= flagListRetired
		}
		if f.Liftable {
			flags |= flagListLiftable
		}
		b = append(b, flags)
		b = binary.BigEndian.AppendUint64(b, uint64(f.Size))      // #nosec G115 -- checked ≥ 0.
		b = binary.BigEndian.AppendUint16(b, uint16(len(f.Path))) // #nosec G115 -- checked ≤ MaxUint16.
		b = append(b, f.Path...)
		b = binary.BigEndian.AppendUint16(b, uint16(len(f.RuleFolder))) // #nosec G115 -- a shorter prefix of Path.
	}
	return b, nil
}

// EncodeLiftPlan serializes p as the payload of an OpLiftPreview response:
//
//	version u8 (1) | len u16 | folder | count u32 | count × (len u16 | path)
//
// It returns an error wrapping [ErrMalformed] if a path is too long or the result would not fit a frame.
func EncodeLiftPlan(p project.LiftPlan) ([]byte, error) {
	size := 1 + 2 + len(p.Folder) + 4
	fits := len(p.Folder) <= math.MaxUint16
	for _, path := range p.Freed {
		fits = fits && len(path) <= math.MaxUint16
		size += 2 + len(path)
	}
	if !fits || size > maxStoreWire-respHeaderLen {
		return nil, fmt.Errorf("%w: lift plan of %d bytes", ErrMalformed, size)
	}
	b := make([]byte, 0, size)
	b = append(b, liftPlanVersion)
	b = binary.BigEndian.AppendUint16(b, uint16(len(p.Folder))) // #nosec G115 -- checked ≤ MaxUint16.
	b = append(b, p.Folder...)
	b = binary.BigEndian.AppendUint32(b, uint32(len(p.Freed))) // #nosec G115 -- size bounds the count.
	for _, path := range p.Freed {
		b = binary.BigEndian.AppendUint16(b, uint16(len(path))) // #nosec G115 -- checked ≤ MaxUint16.
		b = append(b, path...)
	}
	return b, nil
}

// FileInfo says how a text file is stored on disk, for the banner and the
// conversion offer. The webview itself always sees UTF-8 with LF.
type FileInfo struct {
	// Encoding is one of the project.Encoding constants.
	Encoding string
	// EOL is the line ending Inkwell writes back: LF, CRLF or CR, never Mixed.
	EOL project.EOL
	// BOM is true if the file starts with a byte order mark.
	BOM bool
	// Mixed is true if the file mixed line endings, which saving unifies
	// into EOL.
	Mixed bool
	// Owned is true if Go owns the file: Inkwell wrote it, or the person claimed it
	// (ED1). A file of the person's that Inkwell never took is not owned.
	Owned bool
}

// InfoOf describes how t is stored.
func InfoOf(t project.Text) FileInfo {
	return FileInfo{Encoding: t.Encoding, EOL: t.LineEnding(), BOM: t.BOM, Mixed: t.MixedEOL()}
}

// EncodeFileInfo serializes i as the payload of an OpFileInfo response:
//
//	version u8 | flags u8 | eol u8 | len u8 | encoding
//
// flags bit 0 is BOM, bit 1 Mixed and bit 2 Owned; eol is 0 LF, 1 CRLF or 2 CR.
func EncodeFileInfo(i FileInfo) []byte {
	var flags byte
	if i.BOM {
		flags |= flagBOM
	}
	if i.Mixed {
		flags |= flagMixed
	}
	if i.Owned {
		flags |= flagOwned
	}
	b := []byte{fileInfoVersion, flags, byte(i.EOL), byte(len(i.Encoding))} // #nosec G115 -- the encoding names are short.
	return append(b, i.Encoding...)
}
