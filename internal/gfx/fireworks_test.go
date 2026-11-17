package gfx

import (
	"math"
	"math/rand"
	"testing"

	"github.com/go-gl/mathgl/mgl32"
)

// TestFireworksCoverFourSides pins the visibility fix: a show must not put
// every shell on the same side of the goal. Eight launches are two full turns
// of the four-direction cycle.
func TestFireworksCoverFourSides(t *testing.T) {
	origin := mgl32.Vec3{12, 5, -30}
	f := &Fireworks{rng: rand.New(rand.NewSource(3)), origin: origin}
	for i := 0; i < 8; i++ {
		f.launch()
	}
	if len(f.shells) != 8 {
		t.Fatalf("launched %d shells, want 8", len(f.shells))
	}

	var seen [4]bool
	for _, s := range f.shells {
		dx, dz := s.pos[0]-origin[0], s.pos[2]-origin[2]
		if math.Hypot(float64(dx), float64(dz)) < 6 {
			t.Errorf("shell at offset (%.1f, %.1f) is too close to the goal", dx, dz)
		}
		switch {
		case math.Abs(float64(dx)) > math.Abs(float64(dz)):
			if dx > 0 {
				seen[1] = true
			} else {
				seen[3] = true
			}
		default:
			if dz > 0 {
				seen[2] = true
			} else {
				seen[0] = true
			}
		}
	}
	for i, ok := range seen {
		if !ok {
			t.Errorf("no firework on side %d; the show is one-sided", i)
		}
	}
}
