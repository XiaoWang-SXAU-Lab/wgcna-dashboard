package project

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ownerFile records which machine currently has the project open. OS file locks
// do not cross machines on network and sync-client volumes, so a second machine
// could otherwise open the same project and overwrite the first one's manifest.
// The record is refreshed on every commit and expires, so a crashed session
// does not block the project forever.
const ownerFile = "owner.json"

const ownerStale = 30 * time.Minute

type ownerRecord struct {
	Host    string    `json:"host"`
	PID     int       `json:"pid"`
	Updated time.Time `json:"updated_at"`
}

func localHost() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return "unknown"
}

// claimOwner refuses if another host holds a fresh claim, then takes it.
func claimOwner(root string) error {
	path := filepath.Join(root, ownerFile)
	host := localHost()
	if b, err := os.ReadFile(path); err == nil {
		var o ownerRecord
		if json.Unmarshal(b, &o) == nil && o.Host != host && time.Since(o.Updated) < ownerStale {
			return fmt.Errorf("project is open on %s (last activity %s); close it there first",
				o.Host, o.Updated.Local().Format("2006-01-02 15:04"))
		}
	}
	data, err := json.Marshal(ownerRecord{Host: host, PID: os.Getpid(), Updated: time.Now().UTC()})
	if err != nil {
		return err
	}
	return atomicWrite(path, data)
}

// releaseOwner removes the claim if this process made it.
func releaseOwner(root string) {
	path := filepath.Join(root, ownerFile)
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var o ownerRecord
	if json.Unmarshal(b, &o) == nil && o.Host == localHost() && o.PID == os.Getpid() {
		_ = os.Remove(path)
	}
}
