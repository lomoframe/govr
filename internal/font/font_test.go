package font

import "testing"

// TestEmbeddedFontRenders checks the bundled subset unpacks and produces ink for
// Chinese text, so the single-file build can draw the signboards.
func TestEmbeddedFontRenders(t *testing.T) {
	path, err := Embedded()
	if err != nil {
		t.Fatalf("Embedded: %v", err)
	}
	line, err := RenderLine(path, "跳跃", 24)
	if err != nil {
		t.Fatalf("RenderLine: %v", err)
	}
	if line.W <= 0 || line.H <= 0 {
		t.Fatalf("empty mask %dx%d", line.W, line.H)
	}
	lit := 0
	for _, v := range line.Mask {
		if v > 32 {
			lit++
		}
	}
	if lit < 20 {
		t.Fatalf("mask has almost no ink: %d lit pixels", lit)
	}
}
