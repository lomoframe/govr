package main

import (
	"math"
	"testing"

	"github.com/go-gl/mathgl/mgl32"
)

// TestWrapAngleKeepsYawBounded pins the turn loop to a bounded yaw: the right
// stick only subtracts, so without folding the value grows forever.
func TestWrapAngleKeepsYawBounded(t *testing.T) {
	const deg = math.Pi / 180
	cases := []struct {
		in, want float32
	}{
		{0, 0},
		{90 * deg, 90 * deg},
		{-735.6 * deg, -15.6 * deg},
		{1080 * deg, 0},
		{190 * deg, -170 * deg},
		{-190 * deg, 170 * deg},
		{3 * math.Pi, math.Pi},
	}
	for _, c := range cases {
		got := wrapAngle(c.in)
		// Compare as angles: +π and -π are the same heading.
		if diff := math.Abs(float64(wrapAngle(got - c.want))); diff > 1e-5 {
			t.Errorf("wrapAngle(%v) = %v, want %v", c.in, got, c.want)
		}
		if got < -math.Pi || got > math.Pi {
			t.Errorf("wrapAngle(%v) = %v is outside [-π, π]", c.in, got)
		}
	}
}

// TestTurnPivotsAroundTheHead keeps the snap turn from swinging the player
// sideways: after any rotation the head must still be exactly where it was, so
// the only thing that moves is the view direction.
func TestTurnPivotsAroundTheHead(t *testing.T) {
	head := mgl32.Vec3{0.55, 0, -0.35}
	for _, start := range []float32{0, 0.4, -2.1} {
		for _, step := range []float32{snapTurn, -snapTurn, math.Pi} {
			a := testApp()
			a.rigPos = mgl32.Vec3{3, 0, -5}
			a.rigYaw = start
			before := a.player().Mul4x1(mgl32.Vec4{head[0], 0, head[2], 1}).Vec3()

			a.turnByPivot(head, step)

			after := a.player().Mul4x1(mgl32.Vec4{head[0], 0, head[2], 1}).Vec3()
			if d := before.Sub(after).Len(); d > 1e-4 {
				t.Fatalf("yaw %.2f step %.2f: head moved %.4f m", start, step, d)
			}
			if want := wrapAngle(start + step); absf(a.rigYaw-want) > 1e-5 {
				t.Fatalf("yaw %.2f step %.2f: rig yaw is %.3f, want %.3f", start, step, a.rigYaw, want)
			}
			if a.prevZ != a.rigPos[2] {
				t.Fatalf("prevZ %.3f does not follow the rig z %.3f", a.prevZ, a.rigPos[2])
			}
		}
	}
}

// TestTurnWithoutAHeadsetDoesNotDrift leaves the rig where it is on the desktop,
// where there is no tracked head to pivot around.
func TestTurnWithoutAHeadsetDoesNotDrift(t *testing.T) {
	a := testApp()
	a.rigPos = mgl32.Vec3{1, 0, 2}
	a.turnBy(snapTurn)
	if a.rigPos != (mgl32.Vec3{1, 0, 2}) {
		t.Fatalf("desktop rig drifted to %v", a.rigPos)
	}
	if absf(a.rigYaw-snapTurn) > 1e-6 {
		t.Fatalf("yaw is %.3f, want %.3f", a.rigYaw, snapTurn)
	}
}
