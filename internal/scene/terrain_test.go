package scene

import "testing"

// TestValleyStaysClearOfThePlaza guards the layout: the landscape sits far below
// the plaza (it is walkable through scene.ValleyTop, but never a Platform slab),
// so nothing can poke up through the paving.
func TestValleyStaysClearOfThePlaza(t *testing.T) {
	sc := Plaza()

	// The valley floor and its props carry a fog override and sit well under the
	// plaza floor (y=0), so nothing can poke up through the paving.
	found := 0
	for _, p := range sc.Parts {
		if p.FogFar == 0 {
			continue
		}
		found++
		for _, v := range p.Vertices {
			// The landscape must stay under the plaza, but the same batch carries
			// sky scenery (hot-air balloons), so only the band around the plaza
			// floor is forbidden: nothing may sit between the ground and the air.
			if v.Pos[1] > -10 && v.Pos[1] < 20 {
				t.Fatalf("valley vertex at y=%.2f is too close to the plaza floor", v.Pos[1])
			}
		}
	}
	if found == 0 {
		t.Fatal("no valley parts found; the backdrop disappeared")
	}

	// The landscape is exposed through ValleyTop, not through the platform list:
	// every listed platform belongs to the plaza or a course.
	for _, plat := range sc.Platforms {
		if plat.Top < 0 {
			t.Fatalf("platform at (%.1f, %.1f) has top %.2f: the valley must not be a platform",
				plat.Center[0], plat.Center[1], plat.Top)
		}
	}
}

// TestValleyTopMatchesTheGround keeps the collision height and the drawn mesh in
// step, and refuses the empty space past the floor's edge.
func TestValleyTopMatchesTheGround(t *testing.T) {
	for _, p := range [][2]float32{{0, -8}, {40, -60}, {120, 90}, {-80, -40}} {
		top, ok := ValleyTop(p[0], p[1])
		if !ok {
			t.Fatalf("(%v) should be walkable", p)
		}
		if want := valleyGround(p[0], p[1]); want > valleyY-lakeWaterDrop && absf32(top-want) > 0.01 {
			t.Fatalf("(%v): top=%.2f, drawn ground=%.2f", p, top, want)
		}
	}
	if _, ok := ValleyTop(600, 0); ok {
		t.Fatal("past the floor edge there is nothing to stand on")
	}
}

func absf32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

// TestCampsSitOnTheMeadow keeps every camp on walkable ground and well apart from
// the others, so no two of them read as one site.
func TestCampsSitOnTheMeadow(t *testing.T) {
	if len(campSites) < 3 {
		t.Fatalf("only %d camps", len(campSites))
	}
	for i, c := range campSites {
		if _, ok := ValleyTop(c[0], c[1]); !ok {
			t.Fatalf("camp %d at %v is off the valley floor", i, c)
		}
		for j := 0; j < i; j++ {
			if d := hypotf(c[0]-campSites[j][0], c[1]-campSites[j][1]); d < 25 {
				t.Fatalf("camps %d and %d are only %.1f m apart", j, i, d)
			}
		}
	}
}

// TestValleyPathFollowsTheGround makes sure the trail is drawn on the hills it
// crosses instead of floating above or sinking into them.
func TestValleyPathFollowsTheGround(t *testing.T) {
	var path builder
	addValleyPath(&path)
	for _, v := range path.verts {
		want := valleyGround(v.Pos[0], v.Pos[2])
		if d := v.Pos[1] - want; d < 0 || d > 0.5 {
			t.Fatalf("path vertex at (%.1f, %.1f) is %.2f m off the ground", v.Pos[0], v.Pos[2], d)
		}
	}
}

// TestPanoramaCoversTheShell checks the painted horizon is a full equirectangular
// image with an opaque sky above the water line, since the dome samples it
// directly.
func TestPanoramaCoversTheShell(t *testing.T) {
	p := valleyPanorama()
	if p.W != panoW || p.H != panoH {
		t.Fatalf("panorama is %dx%d, want %dx%d", p.W, p.H, panoW, panoH)
	}
	if len(p.Pixels) != p.W*p.H*4 {
		t.Fatalf("pixel buffer is %d bytes, want %d", len(p.Pixels), p.W*p.H*4)
	}
	for y := 0; y < p.H; y++ {
		for x := 0; x < p.W; x += 37 {
			if a := p.Pixels[(y*p.W+x)*4+3]; a != 255 {
				t.Fatalf("pixel (%d, %d) is not opaque", x, y)
			}
		}
	}

	// The zenith has to be sky, not water: that is what tells us the image is not
	// flipped when it lands on the shell.
	zenith := p.Pixels[(4*p.W+4)*4:]
	if zenith[2] <= zenith[0] {
		t.Fatalf("zenith pixel %v is not sky coloured", zenith[:3])
	}
}

// TestCloudsStayAboveTheCourses keeps the puffs overhead and out of the way.
func TestCloudsStayAboveTheCourses(t *testing.T) {
	var clouds builder
	addClouds(&clouds)
	if len(clouds.verts) == 0 {
		t.Fatal("no clouds built")
	}
	for _, v := range clouds.verts {
		if v.Pos[1] < 50 {
			t.Fatalf("cloud vertex at y=%.1f is low enough to hit the courses", v.Pos[1])
		}
	}
}
