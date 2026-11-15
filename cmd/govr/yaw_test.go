package main

import (
	"math"
	"testing"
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
