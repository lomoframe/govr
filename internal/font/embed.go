package font

import (
	_ "embed"
	"os"
	"path/filepath"
	"sync"
)

// The signboards need a CJK face at runtime. A 14 KB glyph subset of Source Han
// Sans CN is bundled so the game stays a single executable; regenerate it with
// `make font` after changing the sign text.
//
//go:embed SourceHanSansCN-Signs.otf
var embeddedFace []byte

var (
	embeddedOnce sync.Once
	embeddedPath string
	embeddedErr  error
)

// Embedded returns a filesystem path to the bundled sign font. FreeType opens
// faces by path, so the bytes are written to a temp file on first use.
func Embedded() (string, error) {
	embeddedOnce.Do(func() {
		dir, err := os.MkdirTemp("", "govr-font-")
		if err != nil {
			embeddedErr = err
			return
		}
		embeddedPath = filepath.Join(dir, "SourceHanSansCN-Signs.otf")
		embeddedErr = os.WriteFile(embeddedPath, embeddedFace, 0o644)
	})
	return embeddedPath, embeddedErr
}
