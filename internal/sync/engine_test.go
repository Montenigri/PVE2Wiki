package sync

import (
	"strings"
	"testing"

	"github.com/Montenigri/pve2wiki/internal"
)

func TestHashEntityStable(t *testing.T) {
	entity := internal.PVEEntity{ID: "vm-100", Name: "web", Type: internal.TypeVM, Status: "running", Cores: 4, MemoryMB: 2048}
	if hashEntity(entity) != hashEntity(entity) {
		t.Fatal("hashEntity is not deterministic")
	}
}

func TestHashEntityChangesWhenMappedFieldsChange(t *testing.T) {
	base := internal.PVEEntity{ID: "vm-100", Name: "web", Type: internal.TypeVM, Status: "running", Cores: 4, MemoryMB: 2048}
	base.Hash = hashEntity(base)

	changed := base
	changed.MemoryMB = 4096
	if hashEntity(changed) == base.Hash {
		t.Fatal("expected hash to change when memory changes")
	}
}

func TestComputeDiffReportsChanges(t *testing.T) {
	oldEntity := internal.PVEEntity{Status: "running", Cores: 2, MemoryMB: 1024, IPAddress: "10.0.0.1", Node: "pve1"}
	newEntity := internal.PVEEntity{Status: "stopped", Cores: 4, MemoryMB: 2048, IPAddress: "10.0.0.2", Node: "pve2"}

	diff := computeDiff(oldEntity, newEntity)
	for _, want := range []string{"status: running → stopped", "cores: 2 → 4", "RAM: 1024MB → 2048MB", "IP: 10.0.0.1 → 10.0.0.2", "node: pve1 → pve2"} {
		if !strings.Contains(diff, want) {
			t.Errorf("diff %q does not contain %q", diff, want)
		}
	}
}

func TestComputeDiffWithoutChanges(t *testing.T) {
	entity := internal.PVEEntity{Status: "running", Cores: 2}
	if got := computeDiff(entity, entity); got != "Updated wiki page" {
		t.Fatalf("unexpected diff: %q", got)
	}
}
