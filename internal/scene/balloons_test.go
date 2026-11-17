package scene

import (
	"math"
	"testing"
)

// TestBalloonSpotsDriftClearOfTheCourses keeps the drifting balloons above the
// course band and near their anchors, and makes sure they do not all move in
// lockstep.
func TestBalloonSpotsDriftClearOfTheCourses(t *testing.T) {
	spots := BalloonSpots()
	if len(spots) != 9 {
		t.Fatalf("%d balloon spots, want 9", len(spots))
	}
	phases := map[float32]bool{}
	solids, multis := 0, 0
	for _, b := range spots {
		if len(b.Colors) == 0 {
			t.Fatalf("balloon at (%v,%v) has no palette", b.X, b.Z)
		}
		if len(b.Colors) == 1 {
			solids++
		} else {
			multis++
		}
		for _, c := range b.Colors {
			if c[0] < 0 || c[0] > 1 || c[1] < 0 || c[1] > 1 || c[2] < 0 || c[2] > 1 {
				t.Fatalf("balloon at (%v,%v) has colour %v outside [0,1]", b.X, b.Z, c)
			}
		}
		if b.Y < 50 {
			t.Errorf("balloon at (%v,%v) sits at y=%v: too low", b.X, b.Z, b.Y)
		}
		if b.R < 4 {
			t.Errorf("balloon at (%v,%v) has radius %v: too small to read", b.X, b.Z, b.R)
		}
		phases[b.Phase] = true
		for i := 0; i <= 600; i++ {
			pos, yaw, roll, pitch := b.At(float32(i))
			if pos[1] < 45 {
				t.Fatalf("balloon drops to y=%.2f at t=%d", pos[1], i)
			}
			if d := math.Hypot(float64(pos[0]-b.X), float64(pos[2]-b.Z)); d > 17 {
				t.Fatalf("balloon drifts %.1f m from its anchor at t=%d", d, i)
			}
			if math.Abs(float64(yaw)) > 0.4 || math.Abs(float64(roll)) > 0.05 ||
				math.Abs(float64(pitch)) > 0.05 {
				t.Fatalf("balloon pose out of range at t=%d: yaw=%v roll=%v pitch=%v",
					i, yaw, roll, pitch)
			}
		}
	}
	if len(phases) != len(spots) {
		t.Fatal("balloons share a drift phase; they would move in lockstep")
	}
	if solids == 0 {
		t.Fatal("no solid-colour balloon")
	}
	if multis < 4 {
		t.Fatalf("only %d striped balloons; the sky needs more multi-colour ones", multis)
	}
}

// TestBalloonMeshSitsOnItsOrigin checks the mesh is authored with the basket
// bottom at y=0, so BalloonSpot.At can place it directly.
func TestBalloonMeshSitsOnItsOrigin(t *testing.T) {
	for _, b := range BalloonSpots() {
		part := BalloonMesh(b)
		if len(part.Vertices) == 0 {
			t.Fatal("empty balloon mesh")
		}
		minY, maxY := float32(math.Inf(1)), float32(math.Inf(-1))
		for _, v := range part.Vertices {
			if v.Pos[1] < minY {
				minY = v.Pos[1]
			}
			if v.Pos[1] > maxY {
				maxY = v.Pos[1]
			}
		}
		if minY < -0.01 || minY > 0.01 {
			t.Errorf("basket bottom at y=%.2f, want 0", minY)
		}
		if want := 3.05 + 2*b.R; math.Abs(float64(maxY-want)) > 0.01 {
			t.Errorf("envelope top at y=%.2f, want %.2f", maxY, want)
		}
	}
}
