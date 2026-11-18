package main

import (
	"math"
	"math/rand"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"govr/internal/scene"
)

// TestBikeThrottleAndBrake pins the basic ride: full throttle reaches near the
// capped speed, full brake stops the bike and never reverses it.
func TestBikeThrottleAndBrake(t *testing.T) {
	v := float32(0)
	for i := 0; i < 1200; i++ {
		v = advanceBikeSpeed(v, 1, 0, false, 1.0/60)
	}
	if v < 20 {
		t.Fatalf("full throttle only reached %.1f m/s", v)
	}
	if v > bikeMaxSpeed+0.5 {
		t.Fatalf("speed %.1f m/s overshot the cap %.1f", v, bikeMaxSpeed)
	}

	for i := 0; i < 180; i++ {
		v = advanceBikeSpeed(v, 0, 1, false, 1.0/60)
	}
	if v > 0.5 {
		t.Fatalf("full brake left %.1f m/s", v)
	}
	if v < 0 {
		t.Fatalf("braking reversed the bike: %.1f", v)
	}
}

// TestBikeWaterIsSlow checks the lake: the same throttle crosses water but at a
// fraction of the dry speed.
func TestBikeWaterIsSlow(t *testing.T) {
	dry, wet := float32(0), float32(0)
	for i := 0; i < 900; i++ {
		dry = advanceBikeSpeed(dry, 1, 0, false, 1.0/60)
		wet = advanceBikeSpeed(wet, 1, 0, true, 1.0/60)
	}
	if wet > bikeWaterMax+0.5 {
		t.Fatalf("water speed %.1f m/s exceeds the wading cap %.1f", wet, float32(bikeWaterMax))
	}
	if wet > dry*0.6 {
		t.Fatalf("water speed %.1f is not clearly slower than dry %.1f", wet, dry)
	}
}

// TestBikeYawNeedsSpeed: a parked bike cannot turn, the rate grows with speed
// and steering direction flips the heading.
func TestBikeYawNeedsSpeed(t *testing.T) {
	if r := bikeYawRate(1, 0); r != 0 {
		t.Fatalf("a parked bike turned at %.2f rad/s", r)
	}
	slow := absf(bikeYawRate(1, 3))
	fast := absf(bikeYawRate(1, 20))
	if !(fast > slow && slow > 0) {
		t.Fatalf("yaw rate does not grow with speed: slow %.2f fast %.2f", slow, fast)
	}
	if bikeYawRate(-1, 20) <= 0 {
		t.Fatalf("steering left did not flip the heading")
	}
	if bikeYawRate(1, 20) >= 0 {
		t.Fatalf("steering right must turn right: yaw rate %.2f", bikeYawRate(1, 20))
	}
}

// TestBikeLeanGrowsWithSpeedAndSteering pins the cornering roll to both inputs
// and keeps it inside the intended range.
func TestBikeLeanGrowsWithSpeedAndSteering(t *testing.T) {
	if bikeLean(0, 20) != 0 {
		t.Fatalf("leaning without steering")
	}
	slow := absf(bikeLean(0.4, 3))
	fast := absf(bikeLean(0.4, 20))
	if !(fast > slow && slow > 0) {
		t.Fatalf("lean does not grow with speed: slow %.2f fast %.2f", slow, fast)
	}
	if bikeLean(0.4, 20) >= 0 {
		t.Fatalf("a right turn must lean right (negative roll)")
	}
	if bikeLean(-0.4, 20) <= 0 {
		t.Fatalf("a left turn must lean left (positive roll)")
	}
	for _, v := range []float32{1, 5, 12, 24} {
		for _, s := range []float32{-1, -0.5, 0.5, 1} {
			if l := bikeLean(s, v); l < -bikeMaxLean-0.001 || l > bikeMaxLean+0.001 {
				t.Fatalf("lean %.2f at v=%.0f steer=%.1f outside ±%.2f rad", l, v, s, bikeMaxLean)
			}
		}
	}
}

// TestCrashRollTurnsAFullCircle: the crash camera has to complete one turn and
// never runs backwards while doing it.
func TestCrashRollTurnsAFullCircle(t *testing.T) {
	if r := crashRoll(0); r != 0 {
		t.Fatalf("crash roll starts at %.2f", r)
	}
	if r := crashRoll(1); math.Abs(float64(r-2*math.Pi)) > 1e-4 {
		t.Fatalf("crash roll ends at %.3f, want a full 2π", r)
	}
	prev := float32(-1)
	for i := 0; i <= 40; i++ {
		r := crashRoll(float32(i) / 40)
		if r < prev {
			t.Fatalf("crash roll went backwards at t=%.2f", float32(i)/40)
		}
		prev = r
	}
}

// TestBikeHitsOnlyInsideFootprint keeps the collision radius tight: just inside
// the obstacle plus the bike reaches, just outside does not.
func TestBikeHitsOnlyInsideFootprint(t *testing.T) {
	obstacles := []scene.Obstacle{{X: 5, Z: 0, Radius: 1}}
	if _, hit := bikeHits(obstacles, 5+1+bikeRadius-0.05, 0); !hit {
		t.Fatalf("missed a trunk the bike overlaps")
	}
	if _, hit := bikeHits(obstacles, 5+1+bikeRadius+0.2, 0); hit {
		t.Fatalf("hit a trunk the bike clears")
	}
	if _, hit := bikeHits(obstacles, 5, 4); hit {
		t.Fatalf("hit an obstacle 4 m away")
	}
}

// TestBikeLeanMovesTheHeadWithTheBike: cornering tips bike and rider about the
// tyre contact line, so the head shifts sideways; a crash tumble still spins in
// place around the head.
func TestBikeLeanMovesTheHeadWithTheBike(t *testing.T) {
	a := &app{viewRoll: -0.45}
	head := a.player().Mul4x1(mgl32.Vec4{0, 1.6, 0, 1}).Vec3()
	if absf(head[0]) < 0.4 {
		t.Fatalf("leaning only rolled the view; the head did not move with the bike (x=%.2f)", head[0])
	}
	if head[1] > 1.5 {
		t.Fatalf("the leaning head did not dip: y=%.2f", head[1])
	}

	b := &app{crashFlipT: 0.5, viewRoll: -0.45, viewTilt: 0.2}
	ch := b.player().Mul4x1(mgl32.Vec4{0, 1.6, 0, 1}).Vec3()
	if absf(ch[0]) > 0.01 || absf(ch[2]) > 0.01 {
		t.Fatalf("the crash tumble should spin in place, head moved to x=%.2f z=%.2f", ch[0], ch[2])
	}
}

// TestCrashFlipReachesTheView guards that the tumble is actually applied to the
// render transform, not just ticked in a counter.
func TestCrashFlipReachesTheView(t *testing.T) {
	a := &app{}
	up := a.player().Mul4x1(mgl32.Vec4{0, 1, 0, 0}).Vec3()
	if up[1] < 0.99 {
		t.Fatalf("upright view has up=%.2f", up[1])
	}
	a.viewRoll = float32(math.Pi / 2)
	up = a.player().Mul4x1(mgl32.Vec4{0, 1, 0, 0}).Vec3()
	if absf(up[0]) < 0.99 {
		t.Fatalf("a half-turn roll did not tilt the view: up=(%.2f, %.2f, %.2f)", up[0], up[1], up[2])
	}
}

// TestBikeSweepCatchesThinTrunksAtSpeed: at 24 m/s a frame moves more than a
// metre, so the collision test has to sweep the segment rather than sample the
// end point.
func TestBikeSweepCatchesThinTrunksAtSpeed(t *testing.T) {
	obstacles := []scene.Obstacle{{X: 0, Z: -0.6, Radius: 0.15}}
	if _, hit := bikeHits(obstacles, 0, -2.0); hit {
		t.Fatalf("end-point test should not see the trunk 1.4 m behind")
	}
	if _, hit := bikeSweep(obstacles, 0, 0, 0, -2.0); !hit {
		t.Fatalf("swept move went straight through a trunk")
	}
}

// TestBikeCrashThrowsRiderOff runs a fast bike into a trunk and checks the
// whole crash contract: rider off, bike down, momentum thrown forward and the
// camera tumbling through a full turn.
func TestBikeCrashThrowsRiderOff(t *testing.T) {
	top, ok := scene.ValleyTop(13, -3)
	if !ok {
		t.Fatalf("test spot is off the landscape")
	}
	a := &app{
		rng:        rand.New(rand.NewSource(1)),
		bikeRiding: true,
		bikeSpeed:  14,
		bikeYaw:    0, // forward is -Z
		bikePos:    mgl32.Vec3{13, top, -3},
		obstacles:  []scene.Obstacle{{X: 13, Z: -4.2, Radius: 0.3}},
	}
	a.rigPos = a.bikePos
	a.rigY = top

	now := 100.0
	left := false
	for i := 0; i < 60 && !left; i++ {
		now += 1.0 / 60
		left = a.updateBike(1.0/60, now)
	}
	if !left {
		t.Fatalf("the bike never reached the trunk")
	}
	if a.bikeRiding {
		t.Fatalf("the rider stayed on after a 14 m/s crash")
	}
	if !a.bikeFallen || a.bikeFallRoll == 0 {
		t.Fatalf("the bike did not go down (fallen=%v roll=%.2f)", a.bikeFallen, a.bikeFallRoll)
	}
	if a.bikeSpeed != 0 {
		t.Fatalf("the crashed bike kept rolling at %.1f m/s", a.bikeSpeed)
	}
	if a.vy <= 0 {
		t.Fatalf("the rider was not thrown upwards (vy=%.2f)", a.vy)
	}
	if a.crashFlipT <= 0 {
		t.Fatalf("no camera tumble was armed")
	}
	if a.bikeKnock.Len() < 3 {
		t.Fatalf("the bike was not thrown clear of the trunk: knock %.1f m/s", a.bikeKnock.Len())
	}
	if a.bikeVY <= 0 {
		t.Fatalf("the bike was not lifted off the ground: vy=%.2f", a.bikeVY)
	}

	// Let the bike fly, land, settle and right itself; it must end up clear of
	// the trunk so the player can ride it again.
	for i := 0; i < 900; i++ {
		now += 1.0 / 60
		a.updateBikeIdle(1.0/60, now)
	}
	if a.bikeFallen {
		t.Fatalf("the bike never picked itself up")
	}
	if _, hit := bikeHits(a.obstacles, a.bikePos[0], a.bikePos[2]); hit {
		t.Fatalf("the bike came to rest inside the trunk at (%.1f, %.1f)", a.bikePos[0], a.bikePos[2])
	}
	if d := float32(math.Hypot(float64(a.bikePos[0]-13), float64(a.bikePos[2]+4.2))); d < 1.5 {
		t.Fatalf("the bike only ended %.1f m from the trunk", d)
	}

	a.updateViewFlip(0.25)
	if a.viewRoll == 0 {
		t.Fatalf("the crash tumble did not move the view")
	}
	for i := 0; i < 120; i++ {
		a.updateViewFlip(1.0 / 60)
	}
	if a.crashFlipT != 0 || a.viewRoll != 0 || a.viewTilt != 0 {
		t.Fatalf("the view never settled: roll=%.2f tilt=%.2f t=%.2f",
			a.viewRoll, a.viewTilt, a.crashFlipT)
	}
}

// TestBikeSlowBumpStopsWithoutCrash: a walking-pace nudge into a trunk should
// stop the bike upright, not throw the rider.
func TestBikeSlowBumpStopsWithoutCrash(t *testing.T) {
	top, _ := scene.ValleyTop(13, -3)
	a := &app{
		rng:        rand.New(rand.NewSource(1)),
		bikeRiding: true,
		bikeSpeed:  1.5,
		bikeYaw:    0,
		bikePos:    mgl32.Vec3{13, top, -3},
		obstacles:  []scene.Obstacle{{X: 13, Z: -4.2, Radius: 0.05}},
	}
	a.rigPos = a.bikePos
	a.rigY = top
	for i := 0; i < 120; i++ {
		if a.updateBike(1.0/60, 100+float64(i)/60) {
			t.Fatalf("a walking-pace bump threw the rider off")
		}
	}
	if !a.bikeRiding {
		t.Fatalf("the rider left the bike")
	}
	if a.bikeSpeed != 0 {
		t.Fatalf("the bike did not stop against the trunk: %.2f m/s", a.bikeSpeed)
	}
	if a.bikeFallen {
		t.Fatalf("the bike fell over from a bump")
	}
}

// TestBikeSpooksNearbyAnimalsAway covers the flee reaction: a close, fast bike
// starts the bolt, the target lies away from it and the animation carries the
// animal off in that direction.
func TestBikeSpooksNearbyAnimalsAway(t *testing.T) {
	a := &app{
		rng:        rand.New(rand.NewSource(1)),
		bikeRiding: true,
		bikeSpeed:  10,
		bikePos:    mgl32.Vec3{0, 0, 0},
	}
	an := animal{pos: mgl32.Vec3{8, 0, 0}, grazing: true, speed: 0.55}
	a.scareFromBike(&an, 10)
	if an.flee <= 0 {
		t.Fatalf("the bike did not spook the animal")
	}
	if an.grazing {
		t.Fatalf("the animal kept grazing while fleeing")
	}
	if an.target[0] <= an.pos[0] {
		t.Fatalf("escape target %.1f is not away from the bike at x=0", an.target[0])
	}
	before := an.pos[0]
	a.stepFlee(&an, 0.2)
	if an.pos[0] <= before {
		t.Fatalf("the animal did not run away: x %.2f -> %.2f", before, an.pos[0])
	}
	if moved := an.pos[0] - before; moved < 1.0 {
		t.Fatalf("the animal ambled away at %.2f m per 0.2 s; it should bolt", moved)
	}

	// The bike spooks animals from far off, but not from beyond the range.
	mid := animal{pos: mgl32.Vec3{30, 0, 0}, grazing: true}
	a.scareFromBike(&mid, 40)
	if mid.flee <= 0 {
		t.Fatalf("a bike 30 m away should already spook the animal")
	}
	far := animal{pos: mgl32.Vec3{45, 0, 0}, grazing: true}
	a.scareFromBike(&far, 50)
	if far.flee > 0 {
		t.Fatalf("a bike 45 m away spooked the animal")
	}
	a.bikeSpeed = 1
	near := animal{pos: mgl32.Vec3{2, 0, 0}, grazing: true}
	a.scareFromBike(&near, 60)
	if near.flee > 0 {
		t.Fatalf("a crawling bike spooked the animal")
	}
}

// TestReturnWhileThrownIsIgnored: Y only works while standing or walking on
// the valley floor/lake. A rider still flying away from a crash must not be
// teleported mid-air, but the same press works as soon as they land.
func TestReturnWhileThrownIsIgnored(t *testing.T) {
	top, _ := scene.ValleyTop(13, -3)
	a := &app{
		rng:        rand.New(rand.NewSource(1)),
		course:     1,
		bikeRiding: true,
		bikeSpeed:  14,
		bikeYaw:    0,
		bikePos:    mgl32.Vec3{13, top, -3},
		obstacles:  []scene.Obstacle{{X: 13, Z: -4.2, Radius: 0.3}},
		returnPos:  mgl32.Vec3{10.4, top, -0.6},
		returnName: "level 1 start",
	}
	a.rigPos = a.bikePos
	a.rigY = top
	a.respawnPos = mgl32.Vec3{10.4, top, -0.6}
	a.respawnY = top

	now := 100.0
	left := false
	for i := 0; i < 120 && !left; i++ {
		now += 1.0 / 60
		left = a.updateBike(1.0/60, now)
	}
	if !left {
		t.Fatalf("the bike never crashed")
	}
	// A few frames of falling after the throw: the rider is airborne.
	for i := 0; i < 10; i++ {
		a.updatePhysics(1.0 / 60)
	}
	if a.grounded {
		t.Fatalf("test setup: rider already landed")
	}
	before := a.rigPos
	a.tryReturnToPlaza()
	if a.rigPos != before {
		t.Fatalf("Y teleported the rider mid-air to %v", a.rigPos)
	}

	// Once landed, the same press returns to the recorded start platform.
	for i := 0; i < 600 && !a.grounded; i++ {
		a.updatePhysics(1.0 / 60)
	}
	if !a.grounded {
		t.Fatalf("rider never landed")
	}
	a.tryReturnToPlaza()
	if absf(a.rigPos[0]-a.returnPos[0]) > 0.01 ||
		absf(a.rigPos[2]-a.returnPos[2]) > 0.01 ||
		absf(a.rigY-a.returnPos[1]) > 0.01 {
		t.Fatalf("Y did not return to the anchor: pos=(%.1f, %.1f) y=%.1f",
			a.rigPos[0], a.rigPos[2], a.rigY)
	}
}

// TestReturnAfterCrashLanding covers the same button once the rider has landed
// and the bike is still lying somewhere behind them.
func TestReturnAfterCrashLanding(t *testing.T) {
	top, _ := scene.ValleyTop(13, -3)
	a := &app{
		rng:        rand.New(rand.NewSource(1)),
		course:     1,
		bikeRiding: true,
		bikeSpeed:  14,
		bikeYaw:    0,
		bikePos:    mgl32.Vec3{13, top, -3},
		obstacles:  []scene.Obstacle{{X: 13, Z: -4.2, Radius: 0.3}},
		returnPos:  mgl32.Vec3{10.4, top, -0.6},
		returnName: "level 1 start",
	}
	a.rigPos = a.bikePos
	a.rigY = top
	a.respawnPos = mgl32.Vec3{10.4, top, -0.6}
	a.respawnY = top

	now := 100.0
	left := false
	for i := 0; i < 120 && !left; i++ {
		now += 1.0 / 60
		left = a.updateBike(1.0/60, now)
	}
	if !left {
		t.Fatalf("the bike never crashed")
	}
	for i := 0; i < 600 && !a.grounded; i++ {
		now += 1.0 / 60
		a.updatePhysics(1.0 / 60)
		a.updateBikeIdle(1.0/60, now)
	}
	if !a.grounded || !a.onValleyFloor() {
		t.Fatalf("rider did not land in the valley: grounded=%v y=%.1f", a.grounded, a.rigY)
	}
	a.tryReturnToPlaza()
	if absf(a.rigPos[0]-a.returnPos[0]) > 0.01 ||
		absf(a.rigPos[2]-a.returnPos[2]) > 0.01 {
		t.Fatalf("Y did not return after landing: pos=(%.1f, %.1f)", a.rigPos[0], a.rigPos[2])
	}
}

// TestReturnIgnoredOnPlaza keeps Y scoped to the valley: a player standing on
// the plaza must not be teleported by it.
func TestReturnIgnoredOnPlaza(t *testing.T) {
	a := &app{rigPos: mgl32.Vec3{0, 0, 0}, rigY: 0, grounded: true,
		returnPos: mgl32.Vec3{5, 0, 5}, returnName: "plaza"}
	a.tryReturnToPlaza()
	if a.rigPos != (mgl32.Vec3{0, 0, 0}) {
		t.Fatalf("Y moved the player on the plaza: %v", a.rigPos)
	}
}

// TestReturnAnchorFollowsStartPlatforms is the state machine itself: plaza by
// default, then whichever course start platform the player last stood on;
// walking the meadow keeps the last choice.
func TestReturnAnchorFollowsStartPlatforms(t *testing.T) {
	a := &app{grounded: true, rigPos: mgl32.Vec3{0, 0, 0}, rigY: 0}
	a.updateReturnAnchor()
	if a.returnName != "plaza" || a.returnPos != (mgl32.Vec3{}) {
		t.Fatalf("default anchor is %q at %v, want the plaza", a.returnName, a.returnPos)
	}

	a.rigPos = mgl32.Vec3{0, 0, scene.RespawnZ}
	a.rigY = 0
	a.updateReturnAnchor()
	if a.returnName != "level 1 start" {
		t.Fatalf("standing on the bridge gave anchor %q", a.returnName)
	}

	s := courseSpawns[3]
	a.rigPos = mgl32.Vec3{s.x, s.top, s.z}
	a.rigY = s.top
	a.updateReturnAnchor()
	if a.returnName != "level 3 start" || a.returnPos != (mgl32.Vec3{s.x, s.top, s.z}) {
		t.Fatalf("level 3 start gave anchor %q at %v", a.returnName, a.returnPos)
	}

	// Walking the meadow or wading the lake must not change the destination.
	top, _ := scene.ValleyTop(13, -3)
	a.rigPos = mgl32.Vec3{13, top, -3}
	a.rigY = top
	a.updateReturnAnchor()
	if a.returnName != "level 3 start" {
		t.Fatalf("walking the meadow changed the anchor to %q", a.returnName)
	}
	lx, lz := scene.LakeCentre()
	water, _ := scene.ValleyTop(lx, lz)
	a.rigPos = mgl32.Vec3{lx, water, lz}
	a.rigY = water
	a.updateReturnAnchor()
	if a.returnName != "level 3 start" {
		t.Fatalf("wading the lake changed the anchor to %q", a.returnName)
	}
}

// TestBikeDoesNotReboardAfterDismount: jumping off next to the bike must not
// put the player straight back on it. Otherwise Y (which is ignored while
// riding) looks broken right after an accident.
func TestBikeDoesNotReboardAfterDismount(t *testing.T) {
	top, _ := scene.ValleyTop(13, -3)
	a := &app{
		rng:        rand.New(rand.NewSource(1)),
		bikeRiding: true,
		bikeSpeed:  0,
		bikeYaw:    0,
		bikePos:    mgl32.Vec3{13, top, -3},
		bikeMesh:   0,
	}
	a.rigPos = a.bikePos
	a.rigY = top
	now := 100.0
	a.dismountBike(now)
	for i := 0; i < 600; i++ {
		now += 1.0 / 60
		a.updatePhysics(1.0 / 60)
		a.updateBikeIdle(1.0/60, now)
		a.checkBikeBoard(now)
	}
	if a.bikeRiding {
		t.Fatalf("the rider was silently re-boarded while standing next to the bike")
	}

	// Walking away and back re-arms boarding.
	a.rigPos[0] += 4
	a.checkBikeBoard(now)
	a.rigPos[0] -= 4
	a.checkBikeBoard(now)
	if !a.bikeRiding {
		t.Fatalf("walking back to the bike did not board it")
	}
}

// TestFallingOffTheMapReturnsToTheAnchor: a void fall used to drop the player
// at "the current course start", which is why Y afterwards seemed unable to get
// back to the plaza. The respawn now lands on the state machine's destination.
func TestFallingOffTheMapReturnsToTheAnchor(t *testing.T) {
	a := &app{grounded: true, rigY: 0, rigPos: mgl32.Vec3{0, 0, 0},
		returnPos: mgl32.Vec3{}, returnName: "plaza"}
	// Off the edge of the landscape, below the void floor.
	a.rigPos = mgl32.Vec3{500, 0, 0}
	a.rigY = voidFloor - 1
	a.grounded = false
	a.updatePhysics(1.0 / 60)
	if a.rigPos != (mgl32.Vec3{}) || a.rigY != 0 {
		t.Fatalf("void fall respawned at %v y=%.1f, want the plaza", a.rigPos, a.rigY)
	}

	s := courseSpawns[4]
	a.returnPos = mgl32.Vec3{s.x, s.top, s.z}
	a.returnName = "level 4 start"
	a.rigPos = mgl32.Vec3{500, 0, 0}
	a.rigY = voidFloor - 1
	a.grounded = false
	a.updatePhysics(1.0 / 60)
	if absf(a.rigPos[0]-s.x) > 0.01 || absf(a.rigPos[2]-s.z) > 0.01 ||
		absf(a.rigY-s.top) > 0.01 {
		t.Fatalf("void fall went to %v y=%.1f, want level 4 start (%v, %.1f)",
			a.rigPos, a.rigY, s, s.top)
	}
}
