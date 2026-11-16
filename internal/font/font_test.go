package font

import "testing"

// TestEmbeddedFontRenders checks the bundled subset unpacks and produces ink for
// Chinese text, so the single-file build can draw the signboards.
func TestEmbeddedFontRenders(t *testing.T) {
	path, err := Embedded()
	if err != nil {
		t.Fatalf("Embedded: %v", err)
	}
	for _, text := range []string{"跳跃", "作者", "lomoalbert@gmail.com"} {
		line, err := RenderLine(path, text, 24)
		if err != nil {
			t.Fatalf("RenderLine(%q): %v", text, err)
		}
		if line.W <= 0 || line.H <= 0 {
			t.Fatalf("%q: empty mask %dx%d", text, line.W, line.H)
		}
		lit := 0
		for _, v := range line.Mask {
			if v > 32 {
				lit++
			}
		}
		// A missing glyph renders as blank, so this also pins the subset to the
		// text the signs actually use (e.g. the author credit's e-mail).
		if lit < 20 {
			t.Fatalf("%q: mask has almost no ink: %d lit pixels", text, lit)
		}
	}
}
