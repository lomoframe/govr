package font

import "testing"

// TestEmbeddedFontRenders checks the bundled subset parses and produces ink for
// Chinese text, so the single-file build can draw the signboards.
func TestEmbeddedFontRenders(t *testing.T) {
	for _, text := range []string{
		"跳跃(A)", "跳床", "二段跳", "二段跳+冲刺(X)", "滑翔(长按A)", "加速环",
		"作者", "lomoalbert@gmail.com", "稍等传送到下一关",
	} {
		line, err := Render(Embedded(), text, 24)
		if err != nil {
			t.Fatalf("Render(%q): %v", text, err)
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

// TestEmbeddedFontCoversEverySignGlyph checks each new sign character on its
// own: a missing glyph is silently blank, while the line-level test above can
// still pass because the other characters supply ink.
func TestEmbeddedFontCoversEverySignGlyph(t *testing.T) {
	for _, r := range "跳跃(A)跳床二段跳+冲刺(X)滑翔(长按A)加速环稍等传送到下一关" {
		line, err := Render(Embedded(), string(r), 24)
		if err != nil {
			t.Fatalf("Render(%q): %v", r, err)
		}
		lit := 0
		for _, v := range line.Mask {
			if v > 32 {
				lit++
			}
		}
		if lit < 3 {
			t.Fatalf("glyph %q is missing from the embedded subset (only %d lit pixels)", r, lit)
		}
	}
}

// TestRenderSize pins the line metrics the signboards scale their quads from.
func TestRenderSize(t *testing.T) {
	line, err := Render(Embedded(), "跳跃", 24)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if line.W != 48 || line.H != 35 {
		t.Fatalf("size %dx%d, want 48x35", line.W, line.H)
	}
}
