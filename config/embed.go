// Package config carries the SteamVR action manifest and its default bindings.
// They are embedded into the binary so the game ships as one executable: at
// startup they are unpacked into a temp directory, because
// SetActionManifestPath needs a real absolute path on disk.
package config

import "embed"

//go:embed actions.json govr_frame_controller.json
var FS embed.FS
