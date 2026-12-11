package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOwnerClaimBlocksOtherHostUntilStale(t *testing.T) {
	root := filepath.Join(t.TempDir(), "owner project")
	p, err := Create(root, "owner test")
	if err != nil {
		t.Fatal(err)
	}
	root = p.root
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}

	write := func(o ownerRecord) {
		b, _ := json.Marshal(o)
		if err := os.WriteFile(filepath.Join(root, ownerFile), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	write(ownerRecord{Host: "other-mac", PID: 1, Updated: time.Now().UTC()})
	if _, err := Open(root); err == nil || !strings.Contains(err.Error(), "other-mac") {
		t.Fatalf("fresh claim from another host should block open, got %v", err)
	}

	write(ownerRecord{Host: "other-mac", PID: 1, Updated: time.Now().Add(-2 * ownerStale).UTC()})
	opened, err := Open(root)
	if err != nil {
		t.Fatalf("stale claim should not block open: %v", err)
	}
	if err := opened.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ownerFile)); !os.IsNotExist(err) {
		t.Fatal("owner record should be removed on close")
	}
}
