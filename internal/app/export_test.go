package app

import (
	"fmt"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/bridge"
	pblob "github.com/oioio-space/inkwell/protocol/blob"
)

// PutBlob publishes rel at rank 1 in one call, for tests: the two requests of FO-6, the id derived here as the webview
// would.
func (f *Files) PutBlob(rel string) ([bridge.HashSize]byte, int64, error) {
	var none [bridge.HashSize]byte
	h, size, err := f.StoreBlob(rel)
	if err != nil {
		return none, 0, err
	}
	content := pblob.Content{Hash: h, Size: size}
	id, err := pblob.NodeID(f.project, content, rel)
	if err != nil {
		return none, 0, fmt.Errorf("blob node id of %q: %w", rel, err)
	}
	if err := f.ClaimStoredBlob(rel, id, content); err != nil {
		return none, 0, err
	}
	return h, size, nil
}

// claimIdentity is the identity of the claim of the file rel with the hash h and the size, at rank 1 (BN-2, BN-3).
func (f *Files) claimIdentity(rel string, h blob.Hash, size int64) (string, error) {
	content := pblob.Content{Hash: h, Size: size}
	id, err := pblob.NodeID(f.project, content, rel)
	if err != nil {
		return "", fmt.Errorf("blob node id of %q: %w", rel, err)
	}
	return pblob.ClaimIdentity(id, content), nil
}
