package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestUnpackActions checks the embedded SteamVR manifest is unpacked with its
// binding next to it, so the binary runs without a config/ directory.
func TestUnpackActions(t *testing.T) {
	path, err := unpackActions()
	if err != nil {
		t.Fatalf("unpackActions: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("manifest is not JSON: %v", err)
	}
	if _, ok := doc["actions"]; !ok {
		t.Fatal("manifest has no actions array")
	}

	binding := filepath.Join(filepath.Dir(path), "govr_frame_controller.json")
	if _, err := os.Stat(binding); err != nil {
		t.Fatalf("binding not unpacked next to the manifest: %v", err)
	}
}
