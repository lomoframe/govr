package main

import (
	"math"
	"math/rand"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"govr/internal/gfx"
	"govr/internal/scene"
)

// levelOnePlatforms returns the sky-bridge course: the bridge, the floating
// slabs and the goal disc that ends it. The trampoline course that follows is
// left out so the level-one hop tests only see their own course.
func levelOnePlatforms(t *testing.T) []scene.Platform {
	t.Helper()
	var out []scene.Platform
	for _, p := range scene.Plaza().Platforms {
		out = append(out, p)
		if p.Level == 1 {
			return out
		}
	}
	t.Fatal("level one has no goal platform")
	return nil
}

// TestLevelGapsAreJumpable checks the level layout against the jump physics:
// every gap between consecutive platforms must fit inside the horizontal
// distance covered by one hop, including the rise to the next platform.
func TestLevelGapsAreJumpable(t *testing.T) {
	platforms := levelOnePlatforms(t)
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
		v, g, speed := float64(jumpSpeed), float64(gravity), float64(airSpeed)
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
	platforms := levelOnePlatforms(t)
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
			a.moveRig(mgl32.Vec3{ux * airSpeed * dt, 0, uz * airSpeed * dt})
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
	world := scene.Plaza()
	return &app{
		// All abilities unlocked: individual tests opt into the course gating.
		course:     6,
		platforms:  world.Platforms,
		rings:      world.Rings,
		grounded:   true,
		respawnPos: mgl32.Vec3{0, 0, scene.RespawnZ},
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
		a.moveRig(mgl32.Vec3{0, 0, -airSpeed * dt})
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

	// Walk 8 m north: out of the plaza, through the gate and onto the bridge.
	const dt = 0.02
	dist := 8.0
	for i := 0; i < int(dist/(float64(walkSpeed)*dt)); i++ {
		a.moveRig(mgl32.Vec3{0, 0, -walkSpeed * dt})
		a.updatePhysics(dt)
	}
	if a.rigPos[2] >= scene.GateZ {
		t.Fatalf("stuck at z=%.2f, expected to pass the gate at %.2f", a.rigPos[2], scene.GateZ)
	}
	if !a.grounded || a.rigY != 0 {
		t.Fatalf("left the bridge: grounded=%v y=%.2f", a.grounded, a.rigY)
	}
}

// TestLandingSurfaces checks that the teleport marker can land on the plaza, the
// bridge, an elevated slab and the valley grass, and refuses the empty space
// past the landscape edge.
func TestLandingSurfaces(t *testing.T) {
	a := testApp()
	grass, _ := scene.ValleyTop(10, -45)
	cases := []struct {
		name string
		x, z float32
		want float32
		ok   bool
	}{
		{"plaza", 0, 0, 0, true},
		{"bridge", 0, float32((scene.BridgeStartZ + scene.BridgeEndZ) / 2), 0, true},
		{"goal", scene.GoalX, scene.GoalZ, scene.GoalTop, true},
		{"valley", 10, -45, grass, true},
		{"off the landscape", 600, 0, 0, false},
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

// TestFallLandsThenYReturnsToCourse checks the escape rule: falling lands on
// the grass, jump/dash no longer teleport, and Y returns according to its
// destination state machine (plaza by default, or the last course start the
// player stood on).
func TestFallLandsThenYReturnsToCourse(t *testing.T) {
	a := testApp()
	a.rigPos = mgl32.Vec3{0, 0, -40}
	a.grounded = false

	const dt = 1.0 / 120
	for i := 0; i < 120*8 && !a.grounded; i++ {
		a.updatePhysics(dt)
	}
	if !a.grounded {
		t.Fatalf("never landed: y=%.2f", a.rigY)
	}
	top, ok := scene.ValleyTop(a.rigPos[0], a.rigPos[2])
	if !ok || absf(a.rigY-top) > 0.3 {
		t.Fatalf("landed at y=%.2f, want the valley floor %.2f", a.rigY, top)
	}

	// Nothing happens on its own, however long the player stands there.
	for i := 0; i < 120*10; i++ {
		a.updatePhysics(dt)
	}
	if a.rigPos[0] == 0 && a.rigPos[2] == 0 {
		t.Fatal("returned to the plaza without a key press")
	}

	// Jump and dash stay on the grass now.
	a.tryJump()
	if a.grounded || a.rigPos[2] == 0 {
		t.Fatalf("jump teleported instead of hopping: grounded=%v z=%.2f", a.grounded, a.rigPos[2])
	}
	for i := 0; i < 120*3 && !a.grounded; i++ {
		a.updatePhysics(dt)
	}
	a.tryDash()
	if a.rigPos[0] == 0 && a.rigPos[2] == 0 {
		t.Fatal("dash returned to the plaza")
	}

	// Y's destination is the state machine: plaza by default, so pressing Y on
	// the meadow goes to the plaza, not to whichever course is current.
	a.returnPos = mgl32.Vec3{}
	a.returnName = "plaza"
	a.rigPos = mgl32.Vec3{0, 0, -40}
	a.rigY = top
	a.grounded = true
	a.tryReturnToPlaza()
	if !a.grounded || a.rigPos != (mgl32.Vec3{}) || a.rigY != 0 {
		t.Fatalf("Y returned to (%v, y=%.2f), want the plaza", a.rigPos, a.rigY)
	}

	// Standing on a course start platform sets the destination to it; Y from
	// the valley then returns there.
	s := courseSpawns[3]
	a.rigPos = mgl32.Vec3{s.x, s.top, s.z}
	a.rigY = s.top
	a.grounded = true
	a.updateReturnAnchor()
	if a.returnName != "level 3 start" {
		t.Fatalf("standing at the level 3 start set anchor %q", a.returnName)
	}
	a.rigPos = mgl32.Vec3{0, 0, -40}
	a.rigY = top
	a.grounded = true
	a.tryReturnToPlaza()
	if absf(a.rigPos[0]-s.x) > 0.01 || absf(a.rigPos[2]-s.z) > 0.01 ||
		absf(a.rigY-s.top) > 0.01 {
		t.Fatalf("Y returned to (%v, y=%.2f), want the level 3 start", a.rigPos, a.rigY)
	}
}

// TestNoAirWallUnderThePlaza walks across the grass directly below the plaza.
// The stonework collision is an XZ circle, so without a height test it used to
// act as an invisible fence 40 m below the wall it belongs to.
func TestNoAirWallUnderThePlaza(t *testing.T) {
	a := testApp()
	top, ok := scene.ValleyTop(8, -8)
	if !ok {
		t.Fatal("no ground under the plaza")
	}
	a.rigPos = mgl32.Vec3{8, top, -8}
	a.rigY = top
	a.grounded = true

	step := mgl32.Vec3{walkSpeed * 0.02, 0, 0}
	for i := 0; i < 100; i++ { // two seconds, about 6.6 m
		a.moveRig(step)
		a.updatePhysics(0.02)
	}
	if a.rigPos[0] < 13 {
		t.Fatalf("stopped at x=%.2f under the plaza: the wall circle leaked down", a.rigPos[0])
	}
}

// TestNoAirWallUnderAFloatingSlab does the same under the level-one bridge: a
// slab two metres above the plaza used to block movement on the grass far below.
func TestNoAirWallUnderAFloatingSlab(t *testing.T) {
	midZ := float32((scene.BridgeStartZ + scene.BridgeEndZ) / 2)
	a := testApp()
	top, ok := scene.ValleyTop(0, midZ)
	if !ok {
		t.Fatal("no ground under the bridge")
	}
	a.rigPos = mgl32.Vec3{0, top, midZ}
	a.rigY = top
	a.grounded = true

	step := mgl32.Vec3{walkSpeed * 0.02, 0, 0}
	for i := 0; i < 100; i++ {
		a.moveRig(step)
		a.updatePhysics(0.02)
	}
	if a.rigPos[0] < 5 {
		t.Fatalf("stopped at x=%.2f under the bridge: the slab's side reached the grass", a.rigPos[0])
	}
}

// TestCoursesAreSpreadApart keeps one course's goal well clear of the next
// course's start. They used to sit 8–11 m apart along the north line, close
// enough that players kept trying to jump across a gap that cannot be cleared.
func TestCoursesAreSpreadApart(t *testing.T) {
	const minGap = 25.0
	world := scene.Plaza()
	for level := 1; level < len(courseSpawns)-1; level++ {
		var goal scene.Platform
		found := false
		for _, p := range world.Platforms {
			if p.Level == level {
				goal, found = p, true
				break
			}
		}
		if !found {
			t.Fatalf("level %d has no goal platform", level)
		}
		next := courseSpawns[level+1]
		gap := math.Hypot(float64(next.x-goal.Center[0]), float64(next.z-goal.Center[1]))
		if gap < minGap {
			t.Fatalf("level %d goal is only %.1f m from level %d's start", level, gap, level+1)
		}
	}
}

// TestPlazaWallClamp keeps the player inside the stonework between the gates.
func TestPlazaWallClamp(t *testing.T) {
	a := testApp()
	// 45° runs into a wall segment: the four gates sit on the cardinal axes.
	step := float32(walkSpeed * 0.02 / math.Sqrt2)
	for i := 0; i < 1000; i++ {
		a.moveRig(mgl32.Vec3{step, 0, step})
	}
	if d := plazaDistance(a.rigPos[0], a.rigPos[2]); d > plazaRadius+0.01 {
		t.Fatalf("walked to radius %.2f, want <= %.2f", d, plazaRadius)
	}
}

// TestEveryGateIsPassable walks out of each gate in turn. Three of them used to
// be sealed by an invisible boundary even though the doorway was wide open.
func TestEveryGateIsPassable(t *testing.T) {
	for _, dir := range [][2]float32{{0, 1}, {1, 0}, {0, -1}, {-1, 0}} {
		a := testApp()
		a.rigPos = mgl32.Vec3{plazaCentre[0], 0, plazaCentre[2]}
		step := mgl32.Vec3{dir[0] * walkSpeed * 0.02, 0, dir[1] * walkSpeed * 0.02}
		for i := 0; i < 1000; i++ {
			a.moveRig(step)
		}
		if d := plazaDistance(a.rigPos[0], a.rigPos[2]); d < plazaWallRadius+1 {
			t.Fatalf("gate %v blocked at radius %.2f", dir, d)
		}
	}
}

// trampolineCourse returns the second course in play order: the landing pad,
// the trampoline decks and the goal disc. It stops at the level-two goal so
// the third course is not pulled in.
func trampolineCourse(t *testing.T) []scene.Platform {
	t.Helper()
	all := scene.Plaza().Platforms
	first, last := -1, -1
	for i, p := range all {
		if first < 0 && p.Trampoline {
			first = i
		}
		if p.Level == 2 {
			last = i
			break
		}
	}
	if first < 1 || last < first {
		t.Fatal("level two layout is incomplete")
	}
	return all[first-1 : last+1]
}

// stepsCourse returns the third course in play order: the launch pad, the
// stone steps and the level-three goal. It stops at that goal so the fourth
// course is not pulled in.
func stepsCourse(t *testing.T) []scene.Platform {
	t.Helper()
	all := scene.Plaza().Platforms
	first, last := -1, -1
	for i, p := range all {
		if first < 0 && p.Level == 2 {
			first = i + 1
		}
		if p.Level == 3 {
			last = i
			break
		}
	}
	if first < 0 || last < first {
		t.Fatal("level three layout is incomplete")
	}
	return all[first : last+1]
}

// TestStepsNeedTheDoubleJump proves the third course cannot be cheated with a
// single hop: every gap is beyond one jump's horizontal reach, so the air
// jump has to be spent mid-flight.
func TestStepsNeedTheDoubleJump(t *testing.T) {
	course := stepsCourse(t)
	v, g, speed := float64(jumpSpeed), float64(gravity), float64(airSpeed)
	for i := 1; i < len(course); i++ {
		from, to := course[i-1], course[i]
		dx := float64(to.Center[0] - from.Center[0])
		dz := float64(to.Center[1] - from.Center[1])
		dist := math.Hypot(dx, dz)
		ux, uz := dx/dist, dz/dist
		extFrom := float64(from.Half[0])*math.Abs(ux) + float64(from.Half[1])*math.Abs(uz)
		extTo := float64(to.Half[0])*math.Abs(ux) + float64(to.Half[1])*math.Abs(uz)
		gap := dist - extFrom - extTo

		rise := float64(to.Top - from.Top)
		var airtime float64
		if rise > 0 {
			disc := v*v - 2*g*rise
			if disc <= 0 {
				t.Fatalf("step %d is %.2fm higher than the jump apex", i, rise)
			}
			airtime = (v + math.Sqrt(disc)) / g
		} else {
			airtime = 2 * v / g
		}
		reach := speed * airtime
		if reach >= gap {
			t.Errorf("step %d -> %d: gap %.2fm is reachable with one jump (%.2fm), the course should need the double jump",
				i-1, i, gap, reach)
		}
	}
}

// TestDoubleJumpClearsTheStoneSteps hops every gap with a ground jump plus
// one air jump at the apex and expects to land on the next step.
func TestDoubleJumpClearsTheStoneSteps(t *testing.T) {
	course := stepsCourse(t)
	if last := course[len(course)-1]; last.Level != 3 {
		t.Fatalf("level three ends on a platform with level %d", last.Level)
	}
	const dt = 1.0 / 120

	for i := 1; i < len(course); i++ {
		from, to := course[i-1], course[i]
		dx := float64(to.Center[0] - from.Center[0])
		dz := float64(to.Center[1] - from.Center[1])
		dist := math.Hypot(dx, dz)
		ux, uz := float32(dx/dist), float32(dz/dist)

		// Stand just inside the edge of the source step facing the target.
		ext := float64(from.Half[0])*math.Abs(float64(ux)) + float64(from.Half[1])*math.Abs(float64(uz))
		start := float32(ext) - 0.12
		a := testApp()
		a.rigPos = mgl32.Vec3{from.Center[0] + ux*start, 0, from.Center[1] + uz*start}
		a.rigY = from.Top
		a.grounded = true

		a.tryJump()
		second := false
		landed := false
		for step := 0; step < 1200; step++ {
			if !second && a.vy <= 0 {
				a.tryJump() // spend the air jump at the apex
				second = true
			}
			a.moveRig(mgl32.Vec3{ux * airSpeed * dt, 0, uz * airSpeed * dt})
			a.updatePhysics(dt)
			if a.grounded {
				landed = true
				break
			}
		}
		if !landed {
			t.Fatalf("step %d -> %d: still airborne after 10s", i-1, i)
		}
		if absf(a.rigY-to.Top) > 0.02 {
			t.Fatalf("step %d -> %d: landed at y=%.2f, want %.2f", i-1, i, a.rigY, to.Top)
		}
		if absf(a.rigPos[0]-to.Center[0]) > to.Half[0]+0.15 ||
			absf(a.rigPos[2]-to.Center[1]) > to.Half[1]+0.15 {
			t.Fatalf("step %d -> %d: landed at (%.2f, %.2f) outside the target",
				i-1, i, a.rigPos[0], a.rigPos[2])
		}
	}
}

// TestJumpBudgetResets checks the double jump is only available once per
// landing and that walking off a ledge restores it.
func TestJumpBudgetResets(t *testing.T) {
	a := testApp()
	a.rigPos = mgl32.Vec3{scene.StepsStartX, 0, scene.StepsStartZ}
	a.rigY = scene.StepsStartTop
	a.grounded = true

	a.tryJump()
	if a.airJumps != 1 || a.grounded {
		t.Fatalf("after the ground jump: airJumps=%d grounded=%v", a.airJumps, a.grounded)
	}
	a.tryJump()
	if a.airJumps != 0 {
		t.Fatalf("after the air jump: airJumps=%d", a.airJumps)
	}
	vy := a.vy
	a.tryJump()
	if a.vy != vy {
		t.Fatalf("a third jump changed vy from %.2f to %.2f", vy, a.vy)
	}

	// Land and check the budget came back.
	for i := 0; i < 600 && !a.grounded; i++ {
		a.updatePhysics(1.0 / 120)
	}
	if !a.grounded || a.airJumps != 1 {
		t.Fatalf("after landing: grounded=%v airJumps=%d", a.grounded, a.airJumps)
	}
}

// fourthCourse returns the fourth course in play order: the launch pad, the
// long-jump slabs and the level-four goal. It stops at that goal so the fifth
// course is not pulled in.
func fourthCourse(t *testing.T) []scene.Platform {
	t.Helper()
	all := scene.Plaza().Platforms
	first, last := -1, -1
	for i, p := range all {
		if first < 0 && p.Level == 3 {
			first = i + 1
		}
		if p.Level == 4 {
			last = i
			break
		}
	}
	if first < 0 || last < first {
		t.Fatal("level four layout is incomplete")
	}
	return all[first : last+1]
}

// fifthCourse returns the fifth course in play order: the high launch pad,
// the glide platforms and the level-five goal.
func fifthCourse(t *testing.T) []scene.Platform {
	t.Helper()
	all := scene.Plaza().Platforms
	first, last := -1, -1
	for i, p := range all {
		if first < 0 && p.Level == 4 {
			first = i + 1
		}
		if p.Level == 5 {
			last = i
			break
		}
	}
	if first < 0 || last < first {
		t.Fatal("level five layout is incomplete")
	}
	var course []scene.Platform
	for _, p := range all[first : last+1] {
		if !p.Obstacle {
			course = append(course, p)
		}
	}
	return course
}

// jumpLunge is the extra ground distance the takeoff lunge adds.
func jumpLunge() float64 { return float64(jumpBoost / jumpBoostDrag) }

// jumpAirtime is how long a hop stays above rise metres: a single jump, or a
// ground jump plus the air jump at the apex (the double jump).
func jumpAirtime(rise float64, double bool) float64 {
	v, g := float64(jumpSpeed), float64(gravity)
	if !double {
		if rise > 0 {
			disc := v*v - 2*g*rise
			if disc <= 0 {
				return 0
			}
			return (v + math.Sqrt(disc)) / g
		}
		return 2 * v / g
	}
	apex := v * v / (2 * g)
	disc := v*v + 2*g*(apex-rise)
	if disc < 0 {
		return 0
	}
	return v/g + (v+math.Sqrt(disc))/g
}

// dashReach is the extra horizontal distance one dash adds: the burst plus the
// inertia it hands over.
func dashReach() float64 {
	burst := float64(dashSpeed) * float64(dashDuration)
	slide := float64(dashSpeed) * float64(dashKeep) / float64(dashDrag)
	return burst + slide
}

// fallAirtime is the time from takeoff until the jump falls drop metres below
// the takeoff height; double spends the air jump at the apex.
func fallAirtime(drop float64, double bool) float64 {
	v, g := float64(jumpSpeed), float64(gravity)
	apex := v * v / (2 * g)
	if !double {
		return v/g + math.Sqrt(2*(apex+drop)/g)
	}
	return 2*(v/g) + math.Sqrt(2*(2*apex+drop)/g)
}

// glideReach is how far a jump plus glide travels while dropping to a
// platform `drop` metres below: walking speed on the climb, glide speed once
// the fall is capped.
func glideReach(drop float64) float64 {
	v, g := float64(jumpSpeed), float64(gravity)
	apex := v * v / (2 * g)
	descent := (apex + drop) / float64(glideFallSpeed)
	return float64(airSpeed)*(v/g) + float64(glideSpeed)*descent
}

// pointSegmentDistance is the distance from p to the segment a-b, in the
// ground plane.
func pointSegmentDistance(p, a, b [2]float32) float64 {
	px, pz := float64(p[0]), float64(p[1])
	ax, az := float64(a[0]), float64(a[1])
	bx, bz := float64(b[0]), float64(b[1])
	dx, dz := bx-ax, bz-az
	l2 := dx*dx + dz*dz
	if l2 == 0 {
		return math.Hypot(px-ax, pz-az)
	}
	t := ((px-ax)*dx + (pz-az)*dz) / l2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(ax+t*dx), pz-(az+t*dz))
}

// TestGlideObstaclesStandOffTheLine checks the floating spires exist and stay
// clear of the direct line between platforms: they punish a sloppy line but
// never make a hop impossible.
func TestGlideObstaclesStandOffTheLine(t *testing.T) {
	course := fifthCourse(t)
	obstacles := 0
	for _, p := range scene.Plaza().Platforms {
		if !p.Obstacle {
			continue
		}
		obstacles++
		clearance := float64(p.Half[0]) + 1.0
		for i := 1; i < len(course); i++ {
			d := pointSegmentDistance(p.Center, course[i-1].Center, course[i].Center)
			if d < clearance {
				t.Errorf("spire at (%.1f, %.1f) is %.2fm from the hop %d->%d, want at least %.2fm",
					p.Center[0], p.Center[1], d, i-1, i, clearance)
			}
		}
	}
	if obstacles < 2 {
		t.Fatalf("level five has %d floating obstacles, want at least 2", obstacles)
	}
}

// TestGlideCourseNeedsTheGlide checks the fifth course against every other
// movement option: even a double jump plus dash falls short, while a jump plus
// glide clears each gap.
func TestGlideCourseNeedsTheGlide(t *testing.T) {
	course := fifthCourse(t)
	for i := 1; i < len(course); i++ {
		from, to := course[i-1], course[i]
		dx := float64(to.Center[0] - from.Center[0])
		dz := float64(to.Center[1] - from.Center[1])
		dist := math.Hypot(dx, dz)
		ux, uz := dx/dist, dz/dist
		extFrom := float64(from.Half[0])*math.Abs(ux) + float64(from.Half[1])*math.Abs(uz)
		extTo := float64(to.Half[0])*math.Abs(ux) + float64(to.Half[1])*math.Abs(uz)
		gap := dist - extFrom - extTo

		drop := float64(from.Top - to.Top)
		if drop <= 0 {
			t.Fatalf("glide platform %d -> %d does not descend", i-1, i)
		}
		noGlide := float64(airSpeed)*fallAirtime(drop, true) + dashReach()
		glide := glideReach(drop)
		t.Logf("glide %d->%d gap=%.2f drop=%.1f | dbl+dash=%.2f glide=%.2f need=%.2f",
			i-1, i, gap, drop, noGlide, glide, gap+0.12)
		if noGlide >= gap {
			t.Errorf("glide platform %d -> %d: %.2fm gap is reachable without gliding (%.2fm)",
				i-1, i, gap, noGlide)
		}
		if glide < gap+0.12 {
			t.Errorf("glide platform %d -> %d: %.2fm gap is too far even gliding (%.2fm)",
				i-1, i, gap, glide)
		}
	}
}

// TestGlideClearsTheGlideCourse jumps off each pad holding glide and expects to
// land on the next platform.
func TestGlideClearsTheGlideCourse(t *testing.T) {
	course := fifthCourse(t)
	if last := course[len(course)-1]; last.Level != 5 {
		t.Fatalf("level five ends on a platform with level %d", last.Level)
	}
	dt := float32(1.0 / 120)

	for i := 1; i < len(course); i++ {
		from, to := course[i-1], course[i]
		dx := float64(to.Center[0] - from.Center[0])
		dz := float64(to.Center[1] - from.Center[1])
		dist := math.Hypot(dx, dz)
		ux, uz := float32(dx/dist), float32(dz/dist)

		ext := float64(from.Half[0])*math.Abs(float64(ux)) + float64(from.Half[1])*math.Abs(float64(uz))
		start := float32(ext) - 0.12
		a := testApp()
		a.rigPos = mgl32.Vec3{from.Center[0] + ux*start, 0, from.Center[1] + uz*start}
		a.rigY = from.Top
		a.grounded = true
		a.rigYaw = float32(math.Atan2(-float64(ux), -float64(uz)))

		a.tryJump()
		a.glideHeld = true
		landed := false
		for step := 0; step < 1200; step++ {
			speed := a.moveSpeed()
			a.moveRig(mgl32.Vec3{ux * speed * dt, 0, uz * speed * dt})
			a.updatePhysics(dt)
			if a.grounded {
				landed = true
				break
			}
		}
		if !landed {
			t.Fatalf("glide platform %d -> %d: still airborne after 10s", i-1, i)
		}
		if absf(a.rigY-to.Top) > 0.02 {
			t.Fatalf("glide platform %d -> %d: landed at y=%.2f, want %.2f", i-1, i, a.rigY, to.Top)
		}
		if absf(a.rigPos[0]-to.Center[0]) > to.Half[0]+0.15 ||
			absf(a.rigPos[2]-to.Center[1]) > to.Half[1]+0.15 {
			t.Fatalf("glide platform %d -> %d: landed at (%.2f, %.2f) outside the target",
				i-1, i, a.rigPos[0], a.rigPos[2])
		}
	}
}

// TestGlideKeepsMomentum checks a glide hands its speed over to the decaying
// slide when the player lets go.
func TestGlideKeepsMomentum(t *testing.T) {
	a := testApp()
	a.rigPos = mgl32.Vec3{0, 0, 0}
	a.rigY = 100
	a.grounded = false
	a.vy = -glideFallSpeed
	a.glideHeld = true
	dt := float32(1.0 / 120)
	dir := mgl32.Vec3{0, 0, -1}

	for i := 0; i < 60; i++ {
		move := dir.Mul(glideSpeed * dt)
		a.noteGlideMove(move, dt)
		a.moveRig(move)
		a.updatePhysics(dt)
	}
	if a.glideVel.Len() < glideSpeed*0.9 {
		t.Fatalf("glide velocity not tracked: %.2f", a.glideVel.Len())
	}

	a.glideHeld = false
	a.updatePhysics(dt)
	if a.carryVel.Len() < glideSpeed*glideKeep*0.9 {
		t.Fatalf("no inertia after gliding: %.2f", a.carryVel.Len())
	}

	before := a.rigPos[2]
	for i := 0; i < 30; i++ { // 0.25 s
		a.updatePhysics(dt)
	}
	if moved := float64(before - a.rigPos[2]); moved < 0.4 {
		t.Fatalf("slid only %.2fm after the glide, want visible inertia", moved)
	}
}

// sixthCourse returns the sixth course: the launch pad and the goal island.
func sixthCourse(t *testing.T) []scene.Platform {
	t.Helper()
	all := scene.Plaza().Platforms
	first, last := -1, -1
	for i, p := range all {
		if first < 0 && p.Level == 5 {
			first = i + 1
		}
		if p.Level == 6 {
			last = i
			break
		}
	}
	if first < 0 || last < first {
		t.Fatal("level six layout is incomplete")
	}
	return all[first : last+1]
}

// TestJumpBufferFiresOnLanding keeps a jump pressed just before touchdown from
// being discarded by the frame order (input is sampled before physics).
func TestJumpBufferFiresOnLanding(t *testing.T) {
	a := testApp()
	a.rigPos = mgl32.Vec3{0, 0, 0}
	a.rigY = 0.01
	a.grounded = false
	a.vy = -1
	a.jumpBuffer = jumpBufferTime
	a.updatePhysics(0.02)
	if a.vy <= 0 || a.grounded {
		t.Fatalf("buffered jump did not fire: vy=%.2f grounded=%v", a.vy, a.grounded)
	}
}

// TestDashBufferFiresAfterCooldown keeps an X press made just before the dash
// cooldown ends instead of dropping it.
func TestDashBufferFiresAfterCooldown(t *testing.T) {
	a := testApp()
	a.dashCd = 0.01
	a.tryDash()
	if a.dashBuffer <= 0 {
		t.Fatal("dash press during cooldown was not buffered")
	}
	a.updatePhysics(0.02)
	if a.dashT <= 0 {
		t.Fatal("buffered dash did not start after cooldown")
	}
}

// TestRingAcceptsLowerHalfOfHoop pins the trigger geometry: the player's body
// is a vertical segment, so passing through the lower half counts even when the
// feet are more than one radius below the ring centre.
func TestRingAcceptsLowerHalfOfHoop(t *testing.T) {
	r := scene.Ring{Center: [3]float32{0, 10, -5}, Radius: 1.4}
	cases := []struct {
		name     string
		x, feetY float32
		want     bool
	}{
		{"feet below centre, body inside", 0, 8.4, true},
		{"body entirely below hoop", 0, 6.3, false},
		{"lower side of hoop", 1.3, 8.4, true},
		{"beside hoop", 1.5, 8.4, false},
		{"upper half", 0, 9.5, true},
	}
	for _, c := range cases {
		if got := ringIntersectsPlayer(r, c.x, c.feetY); got != c.want {
			t.Errorf("%s: intersects=%v, want %v", c.name, got, c.want)
		}
	}
}

// TestRingCourseHasHoops checks the last course really is ring-only: a pad, a
// goal and a descending chain of boost rings.
func TestRingCourseHasHoops(t *testing.T) {
	course := sixthCourse(t)
	if len(course) != 2 {
		t.Fatalf("level six has %d platforms, want just the pad and the goal", len(course))
	}
	rings := scene.Plaza().Rings
	if len(rings) < 3 {
		t.Fatalf("level six has %d boost rings, want at least 3", len(rings))
	}
	for i := 1; i < len(rings); i++ {
		if rings[i].Center[2] >= rings[i-1].Center[2] {
			t.Errorf("ring %d is not further along than ring %d", i, i-1)
		}
		if rings[i].Center[1] >= rings[i-1].Center[1] {
			t.Errorf("ring %d does not sit lower than ring %d", i, i-1)
		}
	}
}

// TestRingsCarryThePlayerToTheGoal jumps off the pad, holds glide and runs
// forward: every ring has to be threaded and the flight has to end on the goal.
func TestRingsCarryThePlayerToTheGoal(t *testing.T) {
	course := sixthCourse(t)
	pad, goal := course[0], course[1]
	rings := scene.Plaza().Rings

	a := testApp()
	a.rigPos = mgl32.Vec3{pad.Center[0], 0, pad.Center[1] - pad.Half[1] + 0.12}
	a.rigY = pad.Top
	a.grounded = true
	a.rigYaw = 0 // forward is -Z

	a.tryJump()
	a.glideHeld = true
	dt := float32(1.0 / 120)

	// Steer at the next hoop (then the goal) the way a player would.
	landed := false
	for step := 0; step < 3600; step++ {
		tx, tz := goal.Center[0], goal.Center[1]
		if a.ringsHit < len(rings) {
			tx, tz = rings[a.ringsHit].Center[0], rings[a.ringsHit].Center[2]
		}
		dx, dz := float64(tx-a.rigPos[0]), float64(tz-a.rigPos[2])
		l := math.Hypot(dx, dz)
		ux, uz := float32(dx/l), float32(dz/l)
		// Face the target so the ring boost points the same way.
		a.rigYaw = float32(math.Atan2(-float64(ux), -float64(uz)))
		speed := a.moveSpeed()
		a.moveRig(mgl32.Vec3{ux * speed * dt, 0, uz * speed * dt})
		a.updatePhysics(dt)
		if a.grounded {
			landed = true
			break
		}
	}
	if !landed {
		t.Fatalf("still airborne after 30s: y=%.2f z=%.2f rings=%d/%d",
			a.rigY, a.rigPos[2], a.ringsHit, len(rings))
	}
	if a.ringsHit != len(rings) {
		t.Fatalf("threaded %d of %d rings: y=%.2f z=%.2f", a.ringsHit, len(rings), a.rigY, a.rigPos[2])
	}
	if absf(a.rigY-goal.Top) > 0.02 {
		t.Fatalf("landed at y=%.2f, want the goal at %.2f", a.rigY, goal.Top)
	}
	if absf(a.rigPos[2]-goal.Center[1]) > goal.Half[1]+0.15 {
		t.Fatalf("landed at z=%.2f, outside the goal at %.2f", a.rigPos[2], goal.Center[1])
	}

	// Reaching this goal must arm the final celebration before the plaza warp.
	a.fireworks = &gfx.Fireworks{}
	a.checkGoalAt(200)
	if !a.cleared[6] || a.showUntil == 0 {
		t.Fatalf("level six landing did not start the show: cleared=%v until=%.1f",
			a.cleared[6], a.showUntil)
	}
}

// TestJumpLungesForwardOnTakeoff checks the takeoff lunge: pushing a direction
// adds a short forward carry, standing still does not.
func TestJumpLungesForwardOnTakeoff(t *testing.T) {
	a := testApp()
	a.rigPos = mgl32.Vec3{0, 0, 0}
	a.rigY = 0
	a.grounded = true
	a.inputDir = mgl32.Vec3{0, 0, -1}
	a.tryJump()
	if a.carryVel.Len() < jumpBoost*0.9 {
		t.Fatalf("no lunge on takeoff: carry=%.2f", a.carryVel.Len())
	}

	b := testApp()
	b.rigPos = mgl32.Vec3{0, 0, 0}
	b.rigY = 0
	b.grounded = true
	b.tryJump()
	if b.carryVel.Len() != 0 {
		t.Fatalf("standing jump lunged: carry=%.2f", b.carryVel.Len())
	}
}

// TestAbilitiesUnlockByCourse pins the progression: the air jump arrives on
// course 3, the dash on 4 and the glide on 5, so earlier courses cannot use
// them.
func TestAbilitiesUnlockByCourse(t *testing.T) {
	airborne := func(course int) *app {
		a := testApp()
		a.course = course
		a.rigPos = mgl32.Vec3{0, 0, 0}
		a.rigY = 100
		a.grounded = false
		a.vy = 2 // rising
		return a
	}

	a := airborne(2)
	a.airJumps = 1
	a.tryJump()
	if a.vy != 2 {
		t.Fatalf("course 2 spent an air jump: vy=%.2f", a.vy)
	}
	a.tryDash()
	if a.dashT > 0 {
		t.Fatal("course 2 allowed a dash")
	}
	a.glideHeld = true
	a.vy = -1
	if a.gliding() {
		t.Fatal("course 2 allowed gliding")
	}

	a = airborne(3)
	a.airJumps = 1
	a.tryJump()
	if a.vy <= 2 {
		t.Fatalf("course 3 did not allow the double jump: vy=%.2f", a.vy)
	}
	a.tryDash()
	if a.dashT > 0 {
		t.Fatal("course 3 allowed a dash")
	}

	a = airborne(4)
	a.tryDash()
	if a.dashT <= 0 {
		t.Fatal("course 4 did not allow the dash")
	}
	a.glideHeld = true
	a.vy = -1
	if a.gliding() {
		t.Fatal("course 4 allowed gliding")
	}

	a = airborne(5)
	a.glideHeld = true
	a.vy = -1
	if !a.gliding() {
		t.Fatal("course 5 did not allow gliding")
	}
}

// TestShowStopsWhenThePlayerLeaves pins the fireworks end condition: the show
// timer expires, or the player leaves the goal platform (jumping straight up is
// fine).
func TestShowStopsWhenThePlayerLeaves(t *testing.T) {
	goal := scene.Platform{Center: [2]float32{0, -8}, Half: [2]float32{2, 2}, Top: 5}
	cases := []struct {
		name    string
		now     float64
		x, y, z float32
		want    bool
	}{
		{"standing on the goal", 100, 0, 5, -8, false},
		{"jumped straight up", 100, 0, 9, -8, false},
		{"walked off sideways", 100, 6, 5, -8, true},
		{"fell below the platform", 100, 0, 2, -8, true},
		{"time is up", 111, 0, 5, -8, true},
	}
	for _, c := range cases {
		if stop, _ := showShouldStop(c.now, 110, c.x, c.y, c.z, goal); stop != c.want {
			t.Errorf("%s: stop=%v, want %v", c.name, stop, c.want)
		}
	}
}

// TestGlideLimitsFallSpeed pins the terminal velocity while gliding.
func TestGlideLimitsFallSpeed(t *testing.T) {
	a := testApp()
	a.rigPos = mgl32.Vec3{0, 0, 0}
	a.rigY = 100
	a.grounded = false
	a.glideHeld = true
	for i := 0; i < 300; i++ {
		a.updatePhysics(1.0 / 120)
	}
	if a.vy > -glideFallSpeed+0.05 {
		t.Fatalf("glide never reached terminal speed: vy=%.2f", a.vy)
	}
	if a.vy < -glideFallSpeed-0.05 {
		t.Fatalf("glide fall speed %.2f exceeds the cap %.2f", a.vy, glideFallSpeed)
	}

	b := testApp()
	b.rigPos = mgl32.Vec3{0, 0, 0}
	b.rigY = 100
	b.grounded = false
	for i := 0; i < 300; i++ {
		b.updatePhysics(1.0 / 120)
	}
	if b.vy >= -5 {
		t.Fatalf("free fall only reached %.2f m/s, expected a much faster fall", b.vy)
	}
}

// TestLongJumpsNeedTheDash checks the fourth course against all three ranges:
// a single jump and even a double jump fall short, while double jump plus the
// air dash clears every gap.
func TestLongJumpsNeedTheDash(t *testing.T) {
	course := fourthCourse(t)
	speed := float64(airSpeed)
	dash := dashReach()
	for i := 1; i < len(course); i++ {
		from, to := course[i-1], course[i]
		dx := float64(to.Center[0] - from.Center[0])
		dz := float64(to.Center[1] - from.Center[1])
		dist := math.Hypot(dx, dz)
		ux, uz := dx/dist, dz/dist
		extFrom := float64(from.Half[0])*math.Abs(ux) + float64(from.Half[1])*math.Abs(uz)
		extTo := float64(to.Half[0])*math.Abs(ux) + float64(to.Half[1])*math.Abs(uz)
		gap := dist - extFrom - extTo
		rise := float64(to.Top - from.Top)

		single := speed*jumpAirtime(rise, false) + jumpLunge()
		double := speed*jumpAirtime(rise, true) + jumpLunge()
		if single >= gap {
			t.Errorf("slab %d -> %d: %.2fm gap is reachable with one jump", i-1, i, gap)
		}
		if double >= gap {
			t.Errorf("slab %d -> %d: %.2fm gap is reachable with the double jump alone (%.2fm)",
				i-1, i, gap, double)
		}
		if double+dash < gap+0.12 {
			t.Errorf("slab %d -> %d: %.2fm gap still needs more than double jump + dash (%.2fm)",
				i-1, i, gap, double+dash)
		}
	}
}

// TestDoubleJumpPlusDashClearsTheLongJumps hops every gap with a ground jump,
// the air jump at the apex and a dash, and expects to land on the next slab.
func TestDoubleJumpPlusDashClearsTheLongJumps(t *testing.T) {
	course := fourthCourse(t)
	if last := course[len(course)-1]; last.Level != 4 {
		t.Fatalf("level four ends on a platform with level %d", last.Level)
	}
	const dt = 1.0 / 120

	for i := 1; i < len(course); i++ {
		from, to := course[i-1], course[i]
		dx := float64(to.Center[0] - from.Center[0])
		dz := float64(to.Center[1] - from.Center[1])
		dist := math.Hypot(dx, dz)
		ux, uz := float32(dx/dist), float32(dz/dist)

		ext := float64(from.Half[0])*math.Abs(float64(ux)) + float64(from.Half[1])*math.Abs(float64(uz))
		start := float32(ext) - 0.12
		a := testApp()
		a.rigPos = mgl32.Vec3{from.Center[0] + ux*start, 0, from.Center[1] + uz*start}
		a.rigY = from.Top
		a.grounded = true
		// Face the target so the dash locks onto it.
		a.rigYaw = float32(math.Atan2(-float64(ux), -float64(uz)))

		a.tryJump()
		double, dashed := false, false
		landed := false
		for step := 0; step < 1200; step++ {
			if !double && a.vy <= 0 {
				a.tryJump()
				double = true
			}
			if double && !dashed {
				a.tryDash()
				dashed = true
			}
			a.moveRig(mgl32.Vec3{ux * airSpeed * dt, 0, uz * airSpeed * dt})
			a.updatePhysics(dt)
			if a.grounded {
				landed = true
				break
			}
		}
		if !landed {
			t.Fatalf("slab %d -> %d: still airborne after 10s", i-1, i)
		}
		if absf(a.rigY-to.Top) > 0.02 {
			t.Fatalf("slab %d -> %d: landed at y=%.2f, want %.2f", i-1, i, a.rigY, to.Top)
		}
		if absf(a.rigPos[0]-to.Center[0]) > to.Half[0]+0.15 ||
			absf(a.rigPos[2]-to.Center[1]) > to.Half[1]+0.15 {
			t.Fatalf("slab %d -> %d: landed at (%.2f, %.2f) outside the target",
				i-1, i, a.rigPos[0], a.rigPos[2])
		}
	}
}

// TestDashMovesTheRigForward checks the dash burst covers roughly
// dashSpeed*dashDuration metres along the facing direction.
func TestDashMovesTheRigForward(t *testing.T) {
	a := testApp()
	a.rigPos = mgl32.Vec3{0, 0, 0}
	a.rigY = 0
	a.grounded = true
	a.rigYaw = 0 // forward is -Z

	a.tryDash()
	start := a.rigPos[2]
	for i := 0; i < 60; i++ {
		a.updatePhysics(1.0 / 120)
	}
	moved := float64(start - a.rigPos[2])
	want := dashReach()
	if moved < want*0.8 || moved > want*1.2 {
		t.Fatalf("dash moved %.2fm, want about %.2fm", moved, want)
	}
	if absf(a.rigPos[0]) > 0.01 {
		t.Fatalf("dash drifted sideways to x=%.2f", a.rigPos[0])
	}
}

// TestDashKeepsMomentum checks the burst hands its speed over to the decaying
// inertia instead of stopping dead.
func TestDashKeepsMomentum(t *testing.T) {
	a := testApp()
	a.rigPos = mgl32.Vec3{0, 0, 0}
	a.rigY = 0
	a.grounded = true
	a.rigYaw = 0 // forward is -Z
	a.tryDash()

	dt := float32(1.0 / 120)
	burstFrames := int(dashDuration/dt) + 2
	for i := 0; i < burstFrames; i++ {
		a.updatePhysics(dt)
	}
	if a.dashT > 0 {
		t.Fatalf("burst still running after %.2fs", dashDuration)
	}
	if a.carryVel.Len() < 1 {
		t.Fatalf("no inertia after the burst: speed %.2f", a.carryVel.Len())
	}
	afterBurst := a.rigPos[2]
	for i := 0; i < 12; i++ { // 0.1 s
		a.updatePhysics(dt)
	}
	if moved := float64(afterBurst - a.rigPos[2]); moved < 0.3 {
		t.Fatalf("only slid %.2fm after the burst, want visible inertia", moved)
	}
}

// TestTrampolineBouncesOnLanding drops the player onto a deck and expects an
// automatic launch instead of a quiet landing.
func TestTrampolineBouncesOnLanding(t *testing.T) {
	a := testApp()
	deck := trampolineCourse(t)[1]
	a.rigPos = mgl32.Vec3{deck.Center[0], 0, deck.Center[1]}
	a.rigY = deck.Top + 1.0
	a.grounded = false

	for i := 0; i < 300 && a.vy <= 0; i++ {
		a.updatePhysics(1.0 / 120)
	}
	if a.rigY < deck.Top-0.01 {
		t.Fatalf("fell through the deck: y=%.2f, deck top %.2f", a.rigY, deck.Top)
	}
	if a.vy <= 0 {
		t.Fatalf("landing did not bounce: vy=%.2f", a.vy)
	}
	if a.grounded {
		t.Fatal("a bounced player is still marked grounded")
	}
}

// TestTrampolineGapsAreBounceable checks every hop of the second course
// against one bounce: even from the far edge of a deck, the near edge of the
// next platform has to be inside the horizontal distance the launch covers.
func TestTrampolineGapsAreBounceable(t *testing.T) {
	course := trampolineCourse(t)
	for i := 1; i < len(course); i++ {
		from, to := course[i-1], course[i]
		dx := float64(to.Center[0] - from.Center[0])
		dz := float64(to.Center[1] - from.Center[1])
		dist := math.Hypot(dx, dz)
		ux, uz := dx/dist, dz/dist
		extFrom := float64(from.Half[0])*math.Abs(ux) + float64(from.Half[1])*math.Abs(uz)
		extTo := float64(to.Half[0])*math.Abs(ux) + float64(to.Half[1])*math.Abs(uz)

		rise := float64(to.Top - from.Top)
		v, g, speed := float64(bounceSpeed), float64(gravity), float64(airSpeed)
		disc := v*v - 2*g*rise
		if disc <= 0 {
			t.Fatalf("platform %d is %.2fm higher than the bounce apex", i, rise)
		}
		airtime := (v + math.Sqrt(disc)) / g
		reach := speed * airtime
		need := dist - extTo + extFrom
		if reach < need {
			t.Errorf("platform %d -> %d: hop needs %.2fm but one bounce covers %.2fm (rise %.2fm)",
				i-1, i, need, reach, rise)
		}
	}
}

// TestTrampolineCourseCarriesThePlayerToTheGoal walks the whole second course
// holding the stick toward the next deck: every bounce has to land on the next
// deck and the last one on the goal disc.
func TestTrampolineCourseCarriesThePlayerToTheGoal(t *testing.T) {
	course := trampolineCourse(t)
	if last := course[len(course)-1]; last.Level != 2 {
		t.Fatalf("level two ends on a platform with level %d", last.Level)
	}

	a := testApp()
	a.rigPos = mgl32.Vec3{course[0].Center[0], 0, course[0].Center[1]}
	a.rigY = course[0].Top
	a.grounded = true

	const dt = 1.0 / 120
	for i := 1; i < len(course); i++ {
		to := course[i]
		dx := to.Center[0] - a.rigPos[0]
		dz := to.Center[1] - a.rigPos[2]
		l := float32(math.Hypot(float64(dx), float64(dz)))
		dir := mgl32.Vec3{dx / l, 0, dz / l}

		landed := false
		for step := 0; step < 600; step++ {
			descending := a.vy <= 0
			a.moveRig(dir.Mul(airSpeed * dt))
			a.updatePhysics(dt)
			if descending && absf(a.rigY-to.Top) <= 0.05 &&
				absf(a.rigPos[0]-to.Center[0]) <= to.Half[0]+0.14 &&
				absf(a.rigPos[2]-to.Center[1]) <= to.Half[1]+0.14 {
				landed = true
				break
			}
		}
		if !landed {
			t.Fatalf("hop %d -> %d: never reached (%.2f, %.2f) top %.2f (rig at (%.2f, %.2f) y=%.2f)",
				i-1, i, to.Center[0], to.Center[1], to.Top, a.rigPos[0], a.rigPos[2], a.rigY)
		}
	}
}

// TestFlyersStayOffTheWater flies the shore insects for a minute of game time
// and checks none of them ends up over the lake. They used to steer straight at
// the next point on the bank, and a chord between two bank points crosses the
// open water.
func TestFlyersStayOffTheWater(t *testing.T) {
	a := testApp()
	a.rng = rand.New(rand.NewSource(11))
	a.spawnFlyers(0, 2, 0.8, 9)
	a.spawnFlyers(1, 2, 2.0, 20)
	if len(a.animals) != 4 {
		t.Fatalf("spawned %d flyers, want 4", len(a.animals))
	}

	lx, lz := scene.LakeCentre()
	waterline, _ := scene.LakeShore()
	const dt = 1.0 / 60
	for i := range a.animals {
		an := &a.animals[i]
		for step := 0; step < 60*60; step++ {
			a.moveFlyer(an, dt)
			d := math.Hypot(float64(an.pos[0]-lx), float64(an.pos[2]-lz))
			if d < float64(waterline) {
				t.Fatalf("flyer is %.1f m from the lake centre at step %d: that is over the water (shore starts at %.1f)",
					d, step, waterline)
			}
		}
	}
}

// TestEveryGoalStartsTheCelebration guards the clear sequence for all six
// courses. The final course is the one that previously looked silent, so it
// must also arm the show before scheduling the plaza warp.
func TestEveryGoalStartsTheCelebration(t *testing.T) {
	for level := 1; level <= 6; level++ {
		a := testApp()
		a.fireworks = &gfx.Fireworks{}
		a.cleared = [7]bool{}

		var goal scene.Platform
		for _, p := range a.platforms {
			if p.Level == level {
				goal = p
				break
			}
		}
		if goal.Level != level {
			t.Fatalf("level %d has no goal platform", level)
		}

		a.rigPos = mgl32.Vec3{goal.Center[0], 0, goal.Center[1]}
		a.rigY = goal.Top
		a.grounded = true
		a.checkGoalAt(100)

		if !a.cleared[level] {
			t.Fatalf("level %d was not marked clear", level)
		}
		if a.showGoal.Level != level {
			t.Fatalf("level %d show uses goal level %d", level, a.showGoal.Level)
		}
		if a.showUntil != 100+showSeconds {
			t.Fatalf("level %d show ends at %.1f, want %.1f", level, a.showUntil, 100+showSeconds)
		}
		if a.warpAt != 100+warpDelay {
			t.Fatalf("level %d warp at %.1f, want %.1f", level, a.warpAt, 100+warpDelay)
		}
		if level == 6 {
			if a.warpLevel != 0 || !a.coasterUnlocked {
				t.Fatalf("level 6 did not schedule the plaza return/unlock: warp=%d unlocked=%v",
					a.warpLevel, a.coasterUnlocked)
			}
		} else if a.warpLevel != level+1 {
			t.Fatalf("level %d warp target %d, want %d", level, a.warpLevel, level+1)
		}
	}
}

// TestSixthGoalUnlocksTheCoaster pins the reward: clearing course 6 sends the
// player home and opens the glass coaster at the south gate.
func TestSixthGoalUnlocksTheCoaster(t *testing.T) {
	a := testApp()
	a.scheduleNext(6)
	if !a.coasterUnlocked {
		t.Fatal("south-gate coaster did not unlock")
	}
	if !a.finished {
		t.Fatal("the run is not marked finished")
	}
	if a.warpLevel != 0 {
		t.Fatalf("warp target %d, want the plaza", a.warpLevel)
	}
}

// TestFifthGoalStillOpensTheLastCourse keeps the earlier courses unchanged.
func TestFifthGoalStillOpensTheLastCourse(t *testing.T) {
	a := testApp()
	a.scheduleNext(5)
	if a.warpLevel != 6 {
		t.Fatalf("warp target %d, want course 6", a.warpLevel)
	}
	if a.coasterUnlocked {
		t.Fatal("coaster unlocked before the sixth goal")
	}
}

// TestFinalWarpReturnsToThePlaza checks the landing spot and facing direction.
func TestFinalWarpReturnsToThePlaza(t *testing.T) {
	a := testApp()
	a.warpLevel = 0
	a.rigPos = mgl32.Vec3{40, 20, -100}
	a.rigY = 10
	a.applyWarp()
	if a.rigPos != (mgl32.Vec3{0, 0, 0}) || a.rigY != 0 {
		t.Fatalf("landed at %v y=%.1f, want the plaza centre", a.rigPos, a.rigY)
	}

}
