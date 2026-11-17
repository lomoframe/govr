package scene

import "testing"

// TestSignBoardsShareTheLetteringBatch guards the readability fix: the board
// and its dark lettering must both be in the emissive batch. If the board falls
// back to the lit batch, signs facing away from the sun turn dark and the text
// disappears.
func TestSignBoardsShareTheLetteringBatch(t *testing.T) {
	var rock, glow builder
	addSign(&rock, &glow, 0, 0, 0, 0, []string{"A"})

	const boxVerts = 6 * 6 // six faces, two triangles each
	if got := len(rock.verts); got != boxVerts {
		t.Fatalf("lit sign geometry has %d vertices, want only the %d-vertex post", got, boxVerts)
	}
	if got := len(glow.verts); got < 2*boxVerts {
		t.Fatalf("emissive sign geometry has %d vertices, want at least the board's %d", got, 2*boxVerts)
	}
}
