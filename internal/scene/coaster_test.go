package scene

import (
	"math"
	"testing"
)

// TestCoasterLapsTheValley pins the layout: a long closed lap with a big height
// span, ground-hugging sections and a station at the south gate.
func TestCoasterLapsTheValley(t *testing.T) {
	p := Coaster()
	if p.Length() < 5000 {
		t.Fatalf("lap is only %.0f m; the route should be about three laps long", p.Length())
	}
	minY, maxY, maxR := float32(1e9), float32(-1e9), float32(0)
	for s := float32(0); s < p.Length(); s += 1 {
		pose := p.At(s)
		if math.IsNaN(float64(pose.Pos[0])) || math.IsNaN(float64(pose.Pos[1])) {
			t.Fatalf("NaN track position at s=%.1f", s)
		}
		if pose.Pos[1] < minY {
			minY = pose.Pos[1]
		}
		if pose.Pos[1] > maxY {
			maxY = pose.Pos[1]
		}
		if r := float32(math.Hypot(float64(pose.Pos[0]), float64(pose.Pos[2]-8))); r > maxR {
			maxR = r
		}
		if math.Abs(float64(vDot(pose.Tangent, pose.Up))) > 0.02 ||
			math.Abs(float64(vDot(pose.Tangent, pose.Right))) > 0.02 ||
			math.Abs(float64(vDot(pose.Up, pose.Right))) > 0.02 {
			t.Fatalf("frame at s=%.1f is not orthogonal", s)
		}
		if d := vLen(pose.Tangent); math.Abs(float64(d-1)) > 0.01 {
			t.Fatalf("tangent at s=%.1f has length %.3f", s, d)
		}
	}
	if span := maxY - minY; span < 200 {
		t.Fatalf("height span %.0f m, want at least 200", span)
	}
	if minY > -20 {
		t.Fatalf("lowest point %.1f m, want a ground-hugging dive", minY)
	}
	if maxY < 170 {
		t.Fatalf("highest point %.1f m, want the stacked top layer", maxY)
	}
	if maxR > 300 {
		t.Fatalf("track reaches %.0f m from the plaza; the valley is smaller", maxR)
	}
	if dist := vLen(vSub(CoasterStationPoint(), [3]float32{0, 0.8, 8})); dist > 0.5 {
		t.Fatalf("boarding point is %.1f m from the south gate", dist)
	}
}

// TestCoasterStaysUpright pins the user requirement that there is no long
// inverted stretch: the deck's up vector never flips below the horizon.
func TestCoasterStaysUpright(t *testing.T) {
	p := Coaster()
	minUp := float32(1)
	for s := float32(0); s < p.Length(); s += 2 {
		if up := p.At(s).Up[1]; up < minUp {
			minUp = up
		}
	}
	if minUp < 0.2 {
		t.Fatalf("deck turns upside down (min up.y %.2f)", minUp)
	}
}

// TestCoasterTrackIsTwoThinTubes keeps the track minimal: two close transparent
// glass pipes with a white top highlight and no station structure.
func TestCoasterTrackIsTwoThinTubes(t *testing.T) {
	glass, glow, platforms := CoasterParts()
	if !glass.Transparent {
		t.Fatal("coaster deck is not marked transparent")
	}
	if a := glass.Tint[3]; a < 0.15 || a > 0.5 {
		t.Fatalf("glass alpha %.2f, want a see-through deck", a)
	}
	// The deck colour is a cool cyan; a red-tinted deck would not read as glass.
	if len(glass.Vertices) == 0 || glass.Vertices[0].Color[2] <= glass.Vertices[0].Color[0] {
		t.Fatal("coaster deck is not glass-coloured")
	}
	if len(glass.Vertices) == 0 || len(glow.Vertices) == 0 {
		t.Fatal("coaster track is missing glass or guide lines")
	}
	if len(platforms) == 0 || platforms[0].Top != 0 {
		t.Fatal("coaster doorstep is not walkable")
	}
	// The doorstep must reach back over the plaza tile edge (z ~= 5.2) so
	// there is no gap to fall through when walking out of the south gate.
	if near := platforms[0].Center[1] - platforms[0].Half[1]; near > 5.2 {
		t.Fatalf("doorstep starts at z=%.2f; it leaves a gap after the plaza tiles", near)
	}
	if len(glass.Vertices) > 160000 {
		t.Fatalf("glass deck has %d vertices; it should stay two thin tubes", len(glass.Vertices))
	}
}

// TestCoasterStationIsLevel pins the boarding strip: right by the south gate
// the track runs horizontally, with no station deck.
func TestCoasterStationIsLevel(t *testing.T) {
	p := Coaster()
	st := CoasterStationPoint()
	if vLen(vSub(st, [3]float32{0, 0.8, 8})) > 0.5 {
		t.Fatalf("boarding point %v is not at the south gate", st)
	}
	for _, r := range [][2]float32{{0, 15}, {p.Length() - 15, p.Length()}} {
		for s := r[0]; s <= r[1]; s += 1 {
			q := p.At(s)
			if math.Abs(float64(q.Pos[1]-0.8)) > 0.08 || math.Abs(float64(q.Tangent[1])) > 0.06 {
				t.Fatalf("boarding strip at s=%.0f is not level: y=%.2f ty=%.2f", s, q.Pos[1], q.Tangent[1])
			}
		}
	}
}

// TestCoasterAvoidsTheCourses keeps the track from cutting through any course
// platform: where it overlaps a platform footprint it must pass clearly above
// or below the deck.
func TestCoasterAvoidsTheCourses(t *testing.T) {
	p := Coaster()
	sc := Plaza()
	for s := float32(0); s < p.Length(); s += 1 {
		pose := p.At(s)
		for _, plat := range sc.Platforms {
			if plat.Top == 0 && absf32(plat.Center[0]) < 1 && absf32(plat.Center[1]-8) < 3 {
				continue // the boarding doorstep
			}
			if absf32(pose.Pos[0]-plat.Center[0]) > plat.Half[0]+1.5 ||
				absf32(pose.Pos[2]-plat.Center[1]) > plat.Half[1]+1.5 {
				continue
			}
			if dy := pose.Pos[1] - plat.Top; dy > -1.6 && dy < 2.2 {
				t.Fatalf("track at s=%.0f (%.1f,%.1f,%.1f) clips platform (%.1f,%.1f) top %.1f",
					s, pose.Pos[0], pose.Pos[1], pose.Pos[2],
					plat.Center[0], plat.Center[1], plat.Top)
			}
		}
	}
}

func turnAt(p *CoasterPath, s float32) float32 {
	a, b := p.At(s-1), p.At(s+1)
	ha := float32(math.Atan2(float64(a.Tangent[0]), float64(a.Tangent[2])))
	hb := float32(math.Atan2(float64(b.Tangent[0]), float64(b.Tangent[2])))
	return wrapPi(hb-ha) / 2
}

// TestCoasterBanksWithCurvature checks the riding attitude: the bank is
// proportional to the turn size and always leans towards the inside, while a
// straight keeps the flat top level.
func TestCoasterBanksWithCurvature(t *testing.T) {
	p := Coaster()
	level, banked := 0, 0
	for s := float32(2); s < p.Length()-2; s += 1 {
		// Skip the neighbourhood of a vertical loop: its frame must roll to
		// follow the inversion, so it is not a normal banked turn.
		nearLoop := false
		for d := float32(-40); d <= 40; d += 5 {
			q := p.At(s + d)
			if math.Abs(float64(q.Tangent[1])) > 0.8 || q.Up[1] < 0.2 {
				nearLoop = true
				break
			}
		}
		if nearLoop {
			continue
		}
		turn := turnAt(p, s) // radians per metre
		// A bank cannot reverse instantly. Skip the short S-curve transition
		// where the previous or next straight is already turning the other way;
		// steady turns must still lean inward.
		if t := turnAt(p, s-10); t*turn < 0 {
			continue
		}
		if t := turnAt(p, s+10); t*turn < 0 {
			continue
		}
		pose := p.At(s)

		up := [3]float32{0, 1, 0}
		levelUp := vSub(up, vScale(pose.Tangent, vDot(up, pose.Tangent)))
		// Only judge attitude where the track is roughly horizontal: on a steep
		// climb the perpendicular plane itself is tilted, which is pitch, not bank.
		if math.Abs(float64(pose.Tangent[1])) > 0.35 || vLen(levelUp) < 0.75 || pose.Up[1] < 0.5 {
			continue
		}
		levelUp = vNorm(levelUp)
		levelRight := vNorm(vCross(pose.Tangent, levelUp))
		tilt := vDot(pose.Up, levelRight) // positive: top rolls right

		switch {
		case math.Abs(float64(turn)) < 0.0005:
			if math.Abs(float64(tilt)) < 0.01 {
				level++
			}
		case math.Abs(float64(turn)) > 0.004:
			banked++
			if turn < 0 && tilt < 0.005 {
				t.Fatalf("right-hand turn at s=%.0f does not bank inward (tilt %.2f)", s, tilt)
			}
			if turn > 0 && tilt > -0.005 {
				t.Fatalf("left-hand turn at s=%.0f does not bank inward (tilt %.2f)", s, tilt)
			}
			if math.Abs(float64(tilt)) < 0.005 {
				t.Fatalf("turn at s=%.0f has no bank (tilt %.3f)", s, tilt)
			}
			if math.Abs(float64(turn)) > 0.03 && math.Abs(float64(tilt)) < 0.4 {
				t.Fatalf("tight turn at s=%.0f banks too little (curvature %.3f, tilt %.2f)", s, turn, tilt)
			}
		}
	}
	if level < 10 {
		t.Fatalf("only %d truly level samples; real straights should stay flat", level)
	}
	if banked < 50 {
		t.Fatalf("only %d banked samples found", banked)
	}
}

// TestCoasterHasADescendingHelix pins the spiral: a continuous stretch above
// the plaza at a roughly constant radius must wind at least 1.5 turns.
func TestCoasterHasADescendingHelix(t *testing.T) {
	p := Coaster()
	havePrev := false
	prevHeading := float32(0)
	total := float32(0)
	for s := float32(0); s < p.Length(); s += 1 {
		q := p.At(s)
		r := float32(math.Hypot(float64(q.Pos[0]), float64(q.Pos[2]+8)))
		if q.Pos[1] < 55 || q.Pos[1] > 145 || r < 50 || r > 70 ||
			math.Abs(float64(q.Tangent[1])) > 0.5 {
			havePrev = false
			continue
		}
		h := float32(math.Atan2(float64(q.Tangent[0]), float64(q.Tangent[2])))
		if havePrev {
			total += wrapPi(h - prevHeading)
		}
		prevHeading, havePrev = h, true
	}
	if math.Abs(float64(total)) < 3*math.Pi {
		t.Fatalf("helix only winds %.1f rad; want at least 1.5 turns", total)
	}
}

// TestCoasterHasNoDeadEnds checks that every sharp heading change outside the
// vertical loops is spread over several metres, not a sudden kink.
func TestCoasterHasNoDeadEnds(t *testing.T) {
	p := Coaster()
	for s := float32(5); s < p.Length()-5; s += 1 {
		nearLoop := false
		for d := float32(-40); d <= 40; d += 5 {
			q := p.At(s + d)
			if math.Abs(float64(q.Tangent[1])) > 0.8 || q.Up[1] < 0.2 {
				nearLoop = true
				break
			}
		}
		if nearLoop {
			continue
		}
		a, b := p.At(s-3), p.At(s+3)
		d := vDot(a.Tangent, b.Tangent)
		if d > 1 {
			d = 1
		}
		if ang := float32(math.Acos(float64(d)) * 180 / math.Pi); ang > 100 {
			t.Fatalf("dead end at s=%.0f: %.0f degrees over 6 m", s, ang)
		}
	}
}
