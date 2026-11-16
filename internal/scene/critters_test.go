package scene

import "testing"

// TestSheepIsNotATurtle guards the shape that was wrong the first time: a single
// ball with stubby legs read as a turtle. A sheep has to be longer than it is
// tall, stand on the ground and carry its head up at the front.
func TestSheepIsNotATurtle(t *testing.T) {
	c := SheepMesh()
	if len(c.Body.Vertices) < 100 || len(c.Head.Vertices) < 30 {
		t.Fatalf("meshes are too coarse: body %d verts, head %d",
			len(c.Body.Vertices), len(c.Head.Vertices))
	}

	min := c.Body.Vertices[0].Pos
	max := min
	for _, v := range c.Body.Vertices {
		for i := 0; i < 3; i++ {
			if v.Pos[i] < min[i] {
				min[i] = v.Pos[i]
			}
			if v.Pos[i] > max[i] {
				max[i] = v.Pos[i]
			}
		}
	}
	length := max[2] - min[2]
	height := max[1] - min[1]
	if length <= height {
		t.Fatalf("body is %.2f long and %.2f tall: that is a ball, not a sheep", length, height)
	}
	if min[1] > 0.06 {
		t.Fatalf("her legs float %.2f m off the ground", min[1])
	}
	if height < 0.9 {
		t.Fatalf("body is only %.2f m tall", height)
	}
	if c.Pivot[1] < 0.6 || c.Pivot[2] > -0.3 {
		t.Fatalf("head pivot %v is not up at the front of the body", c.Pivot)
	}
}

// TestSquirrelHasATail keeps the squirrel recognisable: a small body with a tail
// that climbs well above the head.
func TestSquirrelHasATail(t *testing.T) {
	c := SquirrelMesh()
	if len(c.Body.Vertices) < 60 {
		t.Fatalf("body is too coarse: %d verts", len(c.Body.Vertices))
	}
	maxY := float32(-1000)
	for _, v := range c.Body.Vertices {
		if v.Pos[1] > maxY {
			maxY = v.Pos[1]
		}
	}
	if maxY < 0.8 {
		t.Fatalf("tail tops out at %.2f m, too low to read", maxY)
	}
}
