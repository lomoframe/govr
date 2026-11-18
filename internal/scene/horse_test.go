package scene

import (
	"math"
	"testing"
)

// TestHorseMeshHasFourLegs guards the horse's authoring: four separate legs
// hinged at the hips, with the hooves on the ground when the hips sit at their
// authored height.
func TestHorseMeshHasFourLegs(t *testing.T) {
	c := HorseMesh()
	if len(c.Body.Vertices) == 0 || len(c.Head.Vertices) == 0 {
		t.Fatalf("horse is missing a body or head")
	}
	for i, leg := range c.Legs {
		if len(leg.Vertices) == 0 {
			t.Fatalf("leg %d is empty", i)
		}
		minY := float32(math.Inf(1))
		for _, v := range leg.Vertices {
			if v.Pos[1] < minY {
				minY = v.Pos[1]
			}
		}
		if minY > -1.0 {
			t.Fatalf("leg %d is only %.2f m long", i, -minY)
		}
		hoof := c.Hips[i][1] + minY
		if hoof < -0.06 || hoof > 0.2 {
			t.Fatalf("leg %d hoof sits at y=%.2f, want the ground", i, hoof)
		}
	}
	if c.Hips[0][2] >= c.Hips[2][2] {
		t.Fatalf("front and rear hips are not apart")
	}
}
