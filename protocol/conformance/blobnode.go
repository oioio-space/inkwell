// SPDX-License-Identifier: MPL-2.0

package conformance

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/oioio-space/inkwell/protocol/blob"
)

func init() {
	decoderTable["blob_content"] = decoderSpec{check: (*referenceCase).blobContent}
	decoderTable["blob_node_id"] = decoderSpec{check: (*referenceCase).blobNodeID}
}

// blobFileLimit is the file bound of the reference implementation (100 MiB, `blob.DefaultMaxFile` of
// internal/blob), against which a vector's `over_file_limit` is read (spec §4.10.2, BN-4).
const blobFileLimit = 100 << 20

// blobContent checks the `content` of a blob node of G (spec §4.10.2, BN-1, BN-4, BN-9): a scalar string by the
// grammar of BN-1, a verdict with its reason, and the decoded hash and size with the faults of the node.
func (c *referenceCase) blobContent() error {
	var in struct {
		Kind    string          `json:"kind"`
		Content json.RawMessage `json:"content"`
	}
	if err := c.vector.Decode("context", &in); err != nil {
		return fmt.Errorf("context: %w", err)
	}
	var text string
	scalar := in.Kind == "scalar" && bytes.HasPrefix(in.Content, []byte(`"`)) && json.Unmarshal(in.Content, &text) == nil
	if !scalar { // a text object, an absent key, null or a number: the webview's type check (BN-4)
		return c.blobRefusal(blob.ReasonContentType)
	}
	parsed, err := blob.ParseContent(text)
	if err != nil {
		ce, ok := errors.AsType[*blob.ContentError](err)
		if !ok {
			return err
		}
		return c.blobRefusal(ce.Reason)
	}
	if err := c.verdictIs(true); err != nil {
		return err
	}
	if parsed.String() != text {
		return errors.New("content round trip mismatch")
	}
	actual := map[string]any{"hash_hex": hex.EncodeToString(parsed.Hash[:]), "size": parsed.Size}
	if _, ok := c.expect["over_file_limit"]; ok {
		actual["over_file_limit"] = parsed.Size > blobFileLimit
	}
	_, expectsFault := c.expect["fault"]
	if parsed.SizeFault() != expectsFault {
		return fmt.Errorf("size fault: got %t, expectations say %t", parsed.SizeFault(), expectsFault)
	}
	if expectsFault {
		actual["fault"] = "node"
		if err := c.expectReason(blob.ReasonForgedSize); err != nil {
			return err
		}
	}
	return c.matchExpect(actual)
}

// blobNodeID checks the identifier of a blob node (spec §4.10.2, BN-2) from the inputs of a decoded `content`.
func (c *referenceCase) blobNodeID() error {
	var in struct {
		ProjectIDHex string  `json:"project_id_hex"`
		HashHex      string  `json:"hash_hex"`
		Size         int64   `json:"size"`
		Path         string  `json:"path"`
		Rank         *uint32 `json:"rank"`
	}
	if err := c.vector.Decode("context", &in); err != nil {
		return fmt.Errorf("context: %w", err)
	}
	var project [32]byte
	if len(in.ProjectIDHex) != 2*len(project) {
		return c.blobRefusal("#blob-node-id-project")
	}
	if _, err := hex.Decode(project[:], []byte(in.ProjectIDHex)); err != nil {
		return c.blobRefusal("#blob-node-id-project")
	}
	hash, err := blob.ParseHash(blob.HashPrefix + in.HashHex)
	if err != nil {
		return c.blobRefusal("#blob-node-id-hash")
	}
	id, err := blob.NodeIDAt(project, blob.Content{Hash: hash, Size: in.Size}, in.Path, rankOf(in.Rank))
	if err != nil {
		ce, ok := errors.AsType[*blob.ContentError](err)
		if !ok {
			return err
		}
		return c.blobRefusal(ce.Reason)
	}
	if err := c.verdictIs(true); err != nil {
		return err
	}
	return c.matchExpect(map[string]any{"node_id": id})
}

// blobRefusal records that the decoder refused the input for reason: the verdict must be reject and the vector's
// reason the same.
func (c *referenceCase) blobRefusal(reason string) error {
	if err := c.verdictIs(false); err != nil {
		return fmt.Errorf("refused as %s: %w", reason, err)
	}
	return c.expectReason(reason)
}

// expectReason checks the vector's registered reason; matchExpect leaves it out.
func (c *referenceCase) expectReason(reason string) error {
	var want string
	if err := json.Unmarshal(c.expect["reason"], &want); err != nil {
		return fmt.Errorf("expectation reason: %w", err)
	}
	if want != reason {
		return fmt.Errorf("expectation reason: got %s, want %s", reason, want)
	}
	return nil
}

// rankOf reads the context « rank » of a case: 1 when the case has none (FO-1).
func rankOf(r *uint32) uint32 {
	if r == nil {
		return 1
	}
	return *r
}
