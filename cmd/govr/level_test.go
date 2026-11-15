package main

import (
	"math"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"govr/internal/scene"
)

// TestLevelGapsAreJumpable checks the level layout against the jump physics:
// every gap between consecutive platforms must fit inside the horizontal
// distance covered by one hop, including the rise to the next platform.
func TestLevelGapsAreJumpable(t *testing.T) {
	platforms := scene.Plaza().Platforms
	if len(platforms) < 2 {
		t.Fatalf("level has %d platforms", len(platforms))
	}

	for i := 1; i < len(platforms); i++ {
		from, to := platforms[i-1], platforms[i]
		dx := float64(to.Center[0] - from.Center[0])
		dz := float64(to.Center[1] - from.Center[1])
		dist := math.Hypot(dx, dz)
		ux, uz := dx/dist, dz/dist // unit vector between centres

		// Extent of each axis-aligned slab along that direction.
		extFrom := float64(from.Half[0])*math.Abs(ux) + float64(from.Half[1])*math.Abs(uz)
		extTo := float64(to.Half[0])*math.Abs(ux) + float64(to.Half[1])*math.Abs(uz)
		gap := dist - extFrom - extTo

		rise := float64(to.Top - from.Top)
		v, g, speed := float64(jumpSpeed), float64(gravity), float64(walkSpeed)
		var airtime float64
		if rise > 0 {
			disc := v*v - 2*g*rise
			if disc <= 0 {
				t.Fatalf("platform %d is %.2fm higher than the jump apex", i, rise)
			}
			airtime = (v + math.Sqrt(disc)) / g
		} else {
			airtime = 2 * v / g
		}
		reach := speed * airtime
		if reach < gap+0.2 {
			t.Errorf("platform %d -> %d: gap %.2fm but jump covers only %.2fm (rise %.2fm)",
				i-1, i, gap, reach, rise)
		}
	}
}

// TestEverySlabIsReachableByJumping simulates a hop from each platform edge
// straight at the next one and checks that the player lands on it.
func TestEverySlabIsReachableByJumping(t *testing.T) {
	platforms := scene.Plaza().Platforms
	const dt = 1.0 / 120

	for i := 1; i < len(platforms); i++ {
		from, to := platforms[i-1], platforms[i]
		dx := float64(to.Center[0] - from.Center[0])
		dz := float64(to.Center[1] - from.Center[1])
		dist := math.Hypot(dx, dz)
		ux, uz := float32(dx/dist), float32(dz/dist)

		// Stand just inside the edge of the source slab facing the target.
		ext := float64(from.Half[0])*math.Abs(float64(ux)) + float64(from.Half[1])*math.Abs(float64(uz))
		start := float32(ext) - 0.12
		a := testApp()
		a.rigPos = mgl32.Vec3{from.Center[0] + ux*start, 0, from.Center[1] + uz*start}
		a.rigY = from.Top
		a.grounded = true

		a.tryJump()
		landed := false
		for step := 0; step < 600; step++ {
			a.moveRig(mgl32.Vec3{ux * walkSpeed * dt, 0, uz * walkSpeed * dt})
			a.updatePhysics(dt)
			if a.grounded {
				landed = true
				break
			}
		}
		if !landed {
			t.Fatalf("platform %d -> %d: still airborne after 5s", i-1, i)
		}
		if absf(a.rigY-to.Top) > 0.02 {
			t.Fatalf("platform %d -> %d: landed at y=%.2f, want %.2f", i-1, i, a.rigY, to.Top)
		}
		if absf(a.rigPos[0]-to.Center[0]) > to.Half[0]+0.15 ||
			absf(a.rigPos[2]-to.Center[1]) > to.Half[1]+0.15 {
			t.Fatalf("platform %d -> %d: landed at (%.2f, %.2f) outside the target",
				i-1, i, a.rigPos[0], a.rigPos[2])
		}
	}
}

func testApp() *app {
	return &app{
		platforms: scene.Plaza().Platforms,
		grounded:  true,
	}
}

// TestJumpReachesFirstSlab hops off the end of the bridge and expects to land
// on the first floating slab.
func TestJumpReachesFirstSlab(t *testing.T) {
	a := testApp()
	a.rigPos = mgl32.Vec3{0, 0, scene.BridgeEndZ + 0.4}
	const dt = 1.0 / 120

	a.tryJump()
	for i := 0; i < 400 && !a.grounded; i++ {
		a.moveRig(mgl32.Vec3{0, 0, -walkSpeed * dt})
		a.updatePhysics(dt)
	}
	if !a.grounded {
		t.Fatal("still airborne after 3.3s")
	}
	if absf(a.rigY) > 0.01 {
		t.Fatalf("landed at y=%.2f, want the slab top 0", a.rigY)
	}
	if a.rigPos[2] >= scene.BridgeEndZ-0.5 {
		t.Fatalf("landed at z=%.2f, expected to be past the bridge end %.2f", a.rigPos[2], scene.BridgeEndZ)
	}
}

// TestGateOpensToBridge walks north from the plaza through the gate.
func TestGateOpensToBridge(t *testing.T) {
	a := testApp()
	a.rigPos = mgl32.Vec3{0, 0, -19}

	for i := 0; i < 300; i++ {
		a.moveRig(mgl32.Vec3{0, 0, -walkSpeed * 0.02})
		a.updatePhysics(0.02)
	}
	if a.rigPos[2] >= scene.GateZ {
		t.Fatalf("stuck at z=%.2f, expected to pass the gate at %.2f", a.rigPos[2], scene.GateZ)
	}
	if !a.grounded || a.rigY != 0 {
		t.Fatalf("left the bridge: grounded=%v y=%.2f", a.grounded, a.rigY)
	}
}

// TestLandingSurfaces checks that the teleport marker can land on the plaza,
// the bridge and an elevated slab, and refuses the void.
func TestLandingSurfaces(t *testing.T) {
	a := testApp()
	cases := []struct {
		name string
		x, z float32
		want float32
		ok   bool
	}{
		{"plaza", 0, 0, 0, true},
		{"bridge", 0, float32((scene.BridgeStartZ + scene.BridgeEndZ) / 2), 0, true},
		{"goal", scene.GoalX, scene.GoalZ, scene.GoalTop, true},
		{"void", 10, -45, 0, false},
	}
	for _, c := range cases {
		got, ok := a.groundAt(c.x, c.z, math.MaxFloat32)
		if ok != c.ok {
			t.Fatalf("%s: hit=%v, want %v", c.name, ok, c.ok)
		}
		if ok && absf(got-c.want) > 0.01 {
			t.Fatalf("%s: top=%.2f, want %.2f", c.name, got, c.want)
		}
	}
}

// TestFallRespawnsOnBridge walks into the void and checks the respawn.
func TestFallRespawnsOnBridge(t *testing.T) {
	a := testApp()
	a.rigPos = mgl32.Vec3{0, 0, -40}
	a.grounded = false

	for i := 0; i < 600; i++ {
		a.updatePhysics(1.0 / 120)
	}
	if !a.grounded || a.rigY != 0 {
		t.Fatalf("after falling: grounded=%v y=%.2f", a.grounded, a.rigY)
	}
	if a.rigPos[2] != scene.RespawnZ {
		t.Fatalf("respawn z=%.2f, want %.2f", a.rigPos[2], scene.RespawnZ)
	}
}

// TestPlazaWallClamp keeps the player inside the walls away from the gate.
func TestPlazaWallClamp(t *testing.T) {
	a := testApp()
	for i := 0; i < 1000; i++ {
		a.moveRig(mgl32.Vec3{walkSpeed * 0.02, 0, 0})
	}
	if d := plazaDistance(a.rigPos[0], a.rigPos[2]); d > plazaRadius+0.01 {
		t.Fatalf("walked to radius %.2f, want <= %.2f", d, plazaRadius)
	}
}
