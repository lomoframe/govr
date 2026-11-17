package main

import "testing"

// TestRideSpeedHasNoCap pins the throttle behaviour: holding forward keeps
// accelerating past the old 34 m/s clamp, and pulling back brakes.
func TestRideSpeedHasNoCap(t *testing.T) {
	v := float32(20)
	for i := 0; i < 600; i++ {
		v = advanceRideSpeed(v, -0.6, 1, 14, 1.0/60)
	}
	if v <= 34 {
		t.Fatalf("holding forward only reached %.1f m/s; speed must be uncapped", v)
	}

	v = 40
	for i := 0; i < 600; i++ {
		v = advanceRideSpeed(v, 0, -1, 4, 1.0/60)
	}
	if v > 5 {
		t.Fatalf("pulling back did not brake: %.1f m/s", v)
	}
}

// TestRideSpeedKeepsMovingWithoutInput guards the lift hill and loop: with the
// stick centred the car must not stall below the minimum.
func TestRideSpeedKeepsMovingWithoutInput(t *testing.T) {
	v := float32(0)
	for i := 0; i < 300; i++ {
		v = advanceRideSpeed(v, 0.4, 0, 18, 1.0/60)
	}
	if v < 17.9 {
		t.Fatalf("car stalled at %.1f m/s on a climb", v)
	}
}

// TestBrakeStopsSmoothly pins the final approach: the speed target is
// monotonic and reaches zero exactly at the gate.
func TestBrakeStopsSmoothly(t *testing.T) {
	v := float32(90)
	last := v
	for rem := float32(2000); rem > 0; rem -= 5 {
		v = brakeSpeed(v, rem, 2.2)
		if v > last+0.001 {
			t.Fatalf("braking accelerated at remaining %.0f: %.2f -> %.2f", rem, last, v)
		}
		last = v
	}
	if v = brakeSpeed(v, 0, 2.2); v != 0 {
		t.Fatalf("did not stop at the gate: %.2f", v)
	}
}
