package bridge_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/project"
)

// fm1a5Wire is testdata/fm1a5_wire.json, which the webview's tests read too.
type fm1a5Wire struct {
	FileList struct {
		Files []struct {
			Path       string `json:"path"`
			Size       int64  `json:"size"`
			Main       bool   `json:"main"`
			Owned      bool   `json:"owned"`
			OptOut     bool   `json:"optOut"`
			Liftable   bool   `json:"liftable"`
			RuleFolder string `json:"ruleFolder"`
		} `json:"files"`
		WireHex string   `json:"wireHex"`
		Invalid []string `json:"invalid"`
	} `json:"filelist"`
	LiftPreview struct {
		Op      bridge.StoreOp `json:"op"`
		File    string         `json:"file"`
		Folder  string         `json:"folder"`
		Invalid []string       `json:"invalid"`
	} `json:"liftPreview"`
	LiftPlans []struct {
		Folder  string   `json:"folder"`
		Freed   []string `json:"freed"`
		WireHex string   `json:"wireHex"`
	} `json:"liftPlans"`
}

func readFM1A5Wire(t testing.TB) fm1a5Wire {
	t.Helper()
	raw, err := os.ReadFile("testdata/fm1a5_wire.json")
	if err != nil {
		t.Fatal(err)
	}
	var v fm1a5Wire
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// The file list version 3: flag bit 4 (her rules alone keep the file private, never without the opt-out flag) and,
// after the path, the length in UTF-8 bytes of its prefix that is the outermost ruled folder.
func TestFM1A5FileListWire(t *testing.T) {
	v := readFM1A5Wire(t).FileList
	files := make([]project.File, len(v.Files))
	for i, f := range v.Files {
		files[i] = project.File{
			Path: f.Path, Size: f.Size, Main: f.Main, Owned: f.Owned, OptOut: f.OptOut,
			Liftable: f.Liftable, RuleFolder: f.RuleFolder,
		}
	}
	got, err := bridge.EncodeFileList(files)
	if err != nil {
		t.Fatal(err)
	}
	if want := mustHex(t, v.WireHex); !bytes.Equal(got, want) {
		t.Errorf("EncodeFileList = %x, want %x", got, want)
	}
	if _, err := bridge.DecodeFileList(mustHex(t, v.WireHex)); err != nil {
		t.Errorf("DecodeFileList of the vector = %v", err)
	}
	for _, data := range v.Invalid {
		if _, err := bridge.DecodeFileList(mustHex(t, data)); !errors.Is(err, bridge.ErrMalformed) {
			t.Errorf("DecodeFileList(%s) = %v, want ErrMalformed", data, err)
		}
	}
	liftable := []project.File{{Path: "a.md", Liftable: true}}
	if _, err := bridge.EncodeFileList(liftable); !errors.Is(err, bridge.ErrMalformed) {
		t.Errorf("EncodeFileList of a liftable file that is not opted out = %v, want ErrMalformed", err)
	}
	for _, folder := range []string{"other", "priv", "prive/a.md"} {
		bad := []project.File{{Path: "prive/a.md", RuleFolder: folder}}
		if _, err := bridge.EncodeFileList(bad); !errors.Is(err, bridge.ErrMalformed) {
			t.Errorf("EncodeFileList with rule folder %q = %v, want ErrMalformed", folder, err)
		}
	}
}

func TestFM1A5LiftPlanWire(t *testing.T) {
	for _, v := range readFM1A5Wire(t).LiftPlans {
		got, err := bridge.EncodeLiftPlan(project.LiftPlan{Folder: v.Folder, Freed: v.Freed})
		if err != nil {
			t.Fatal(err)
		}
		if want := mustHex(t, v.WireHex); !bytes.Equal(got, want) {
			t.Errorf("EncodeLiftPlan = %x, want %x", got, want)
		}
	}
}

func TestFM1A5LiftPreviewData(t *testing.T) {
	v := readFM1A5Wire(t).LiftPreview
	if bridge.OpLiftPreview != v.Op {
		t.Errorf("OpLiftPreview = %d, want %d", bridge.OpLiftPreview, v.Op)
	}
	for data, want := range map[string]bool{v.File: false, v.Folder: true} {
		got, err := bridge.DecodeLiftPreview(mustHex(t, data))
		if err != nil || got != want {
			t.Errorf("DecodeLiftPreview(%s) = %t, %v; want %t", data, got, err, want)
		}
	}
	for _, data := range v.Invalid {
		if _, err := bridge.DecodeLiftPreview(mustHex(t, data)); !errors.Is(err, bridge.ErrMalformed) {
			t.Errorf("DecodeLiftPreview(%q) = %v, want ErrMalformed", data, err)
		}
	}
}

// The request decoder takes exactly one byte, the folder bit alone.
func FuzzDecodeLiftPreview(f *testing.F) {
	v := readFM1A5Wire(f).LiftPreview
	for _, data := range append(v.Invalid, v.File, v.Folder) {
		f.Add(mustHex(f, data))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		folder, err := bridge.DecodeLiftPreview(data)
		if err != nil {
			if !errors.Is(err, bridge.ErrMalformed) {
				t.Fatalf("DecodeLiftPreview error %v does not wrap ErrMalformed", err)
			}
			return
		}
		if len(data) != 1 || folder != (data[0] == 2) || (!folder && data[0] != 0) {
			t.Fatalf("DecodeLiftPreview(%x) = %t", data, folder)
		}
	})
}
