package trust_test

import (
	"os"
	"testing"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/trust"
	ptrust "github.com/oioio-space/inkwell/protocol/trust"
)

// TestHybridFollowsTheGenesis (spec §4.11.1): a list is hybrid exactly when its genesis is a version 3 genesis that
// verifies under the key it carries; a classical genesis, a tampered one, an op that is not a genesis and a list
// without a genesis are not.
func TestHybridFollowsTheGenesis(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatalf("os.OpenRoot() = %v", err)
	}
	t.Cleanup(func() { _ = root.Close() })
	dev, err := identity.LoadOrCreate(root)
	if err != nil {
		t.Fatalf("LoadOrCreate() = %v", err)
	}

	g3, id3, err := ptrust.GenesisV3(dev, "book", "automerge:abc")
	if err != nil {
		t.Fatalf("GenesisV3(device) = %v", err)
	}
	if !trust.IsHybridGenesis(g3) {
		t.Error("IsHybridGenesis(a version 3 genesis) = false")
	}
	hybrid := trust.NewV3(id3)
	if err := hybrid.Apply(g3); err != nil {
		t.Fatalf("Apply(version 3 genesis) = %v", err)
	}
	if !trust.Hybrid(hybrid) {
		t.Error("Hybrid(a list started by a version 3 genesis) = false")
	}

	tampered := g3
	tampered.Name = "another book"
	if trust.IsHybridGenesis(tampered) {
		t.Error("IsHybridGenesis(a version 3 genesis altered after signing) = true")
	}

	g1, id1 := trust.Genesis(dev, "book", "automerge:abc")
	if trust.IsHybridGenesis(g1) {
		t.Error("IsHybridGenesis(a classical genesis) = true")
	}
	classical := trust.New(id1)
	if err := classical.Apply(g1); err != nil {
		t.Fatalf("Apply(classical genesis) = %v", err)
	}
	if trust.Hybrid(classical) {
		t.Error("Hybrid(a classical list) = true")
	}

	notGenesis := g3
	notGenesis.Kind = trust.OpAdd
	if trust.IsHybridGenesis(notGenesis) {
		t.Error("IsHybridGenesis(an op that is not a genesis) = true")
	}
	if trust.Hybrid(trust.NewV3(id3)) {
		t.Error("Hybrid(a list without a genesis) = true")
	}
}
