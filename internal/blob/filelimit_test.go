package blob

import (
	"encoding/json"
	"testing"

	"github.com/oioio-space/inkwell/protocol/vectors"
)

// BN-4 (spec §4.10.2): a `content` whose size is over the file limit is a valid node this device never asks for. The
// limit of blobnode.json (100 MiB, the last size under it and the first over) is the store's DefaultMaxFile.
func TestDefaultMaxFileMatchesVectors(t *testing.T) {
	raw, err := vectors.FS.ReadFile("blobnode.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []struct {
			ID     string `json:"id"`
			Expect struct {
				Size int64 `json:"size"`
				Over *bool `json:"over_file_limit"`
			} `json:"expect"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	var under, over int64 = -1, -1
	for _, v := range file.Vectors {
		switch v.ID {
		case "blob-content-file-limit":
			under = v.Expect.Size
			if v.Expect.Over == nil || *v.Expect.Over {
				t.Errorf("%s: over_file_limit = %v, want false", v.ID, v.Expect.Over)
			}
		case "blob-content-file-limit-plus-one":
			over = v.Expect.Size
			if v.Expect.Over == nil || !*v.Expect.Over {
				t.Errorf("%s: over_file_limit = %v, want true", v.ID, v.Expect.Over)
			}
		}
	}
	if under != DefaultMaxFile || over != DefaultMaxFile+1 {
		t.Errorf("the vectors' file limit is %d (then %d), DefaultMaxFile is %d", under, over, DefaultMaxFile)
	}
}
