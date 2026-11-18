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

// TestBikeBrakeActionIsBound guards the motorcycle's left-trigger brake: the
// action has to exist as an analog and the default binding has to map the left
// trigger onto it. Without this the bike can only accelerate on the real
// controller, and the mistake would only show up in the headset.
func TestBikeBrakeActionIsBound(t *testing.T) {
	path, err := unpackActions()
	if err != nil {
		t.Fatalf("unpackActions: %v", err)
	}
	var manifest struct {
		Actions []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"actions"`
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("manifest is not JSON: %v", err)
	}
	found := false
	for _, a := range manifest.Actions {
		if a.Name == "/actions/govr/in/brake" {
			found = true
			if a.Type != "vector1" {
				t.Fatalf("brake action type %q, want vector1", a.Type)
			}
		}
	}
	if !found {
		t.Fatalf("manifest has no brake action")
	}

	var binding struct {
		Bindings map[string]struct {
			Sources []struct {
				Path   string `json:"path"`
				Inputs map[string]struct {
					Output string `json:"output"`
				} `json:"inputs"`
			} `json:"sources"`
		} `json:"bindings"`
	}
	bdata, err := os.ReadFile(filepath.Join(filepath.Dir(path), "govr_frame_controller.json"))
	if err != nil {
		t.Fatalf("read binding: %v", err)
	}
	if err := json.Unmarshal(bdata, &binding); err != nil {
		t.Fatalf("binding is not JSON: %v", err)
	}
	bound := false
	for _, src := range binding.Bindings["/actions/govr"].Sources {
		if src.Path != "/user/hand/left/input/trigger" {
			continue
		}
		for _, in := range src.Inputs {
			if in.Output == "/actions/govr/in/brake" {
				bound = true
			}
		}
	}
	if !bound {
		t.Fatalf("left trigger is not bound to the brake action")
	}
}
