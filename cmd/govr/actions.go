package main

import (
	"fmt"
	"os"
	"path/filepath"

	"govr/config"
)

// unpackActions writes the embedded SteamVR manifest and its default binding
// to a temp directory and returns the manifest path. SetActionManifestPath
// needs an absolute path on disk, so unpacking keeps the game to a single
// executable with no side files next to it.
func unpackActions() (string, error) {
	dir, err := os.MkdirTemp("", "govr-actions-")
	if err != nil {
		return "", err
	}
	for _, name := range []string{"actions.json", "govr_frame_controller.json"} {
		data, err := config.FS.ReadFile(name)
		if err != nil {
			return "", fmt.Errorf("embedded %s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return "", fmt.Errorf("write %s: %w", name, err)
		}
	}
	return filepath.Join(dir, "actions.json"), nil
}
