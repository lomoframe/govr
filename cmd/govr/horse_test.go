package main

import (
	"math"
	"math/rand"
	"testing"

	"github.com/go-gl/mathgl/mgl32"

	"govr/internal/scene"
)

// TestHorseSpotsAreOnDryMeadow pins the herd's spawn points: standable, dry and
// clear of the camps and the props.
func TestHorseSpotsAreOnDryMeadow(t *testing.T) {
	for _, s := range horseSpots {
		x, z := s[0], s[1]
		if _, ok := scene.ValleyTop(x, z); !ok {
			t.Fatalf("horse spot (%.0f, %.0f) is off the landscape", x, z)
		}
		if scene.ValleyInWater(x, z) {
			t.Fatalf("horse spot (%.0f, %.0f) is in the lake", x, z)
		}
	}
}

// TestHorseMountFromTheAir: a rider descending onto a horse's back takes it
// over and sits at the saddle height.
func TestHorseMountFromTheAir(t *testing.T) {
	top, _ := scene.ValleyTop(24, -12)
	a := &app{
		rng:         rand.New(rand.NewSource(1)),
		horseRiding: -1,
		horses: []horse{{
			mesh:  0,
			pos:   mgl32.Vec3{24, top, -12},
			state: horseGraze,
		}},
	}
	a.grounded = false
	a.vy = -3
	a.rigPos = mgl32.Vec3{24, top + 1.6, -12}
	a.rigY = top + 1.6
	a.checkHorseMount()
	if a.horseRiding != 0 {
		t.Fatalf("falling onto the horse did not mount it")
	}
	if absf(a.rigY-(top+horseSeat)) > 0.01 {
		t.Fatalf("rider sits at y=%.2f, want the saddle %.2f", a.rigY, top+horseSeat)
	}
	if !a.grounded || a.vy != 0 {
		t.Fatalf("rider is not settled on the horse")
	}
}

// TestRiddenHorseGallopsAndBobs: the ridden horse runs on its own, its gait
// swings the legs, and the rider's height bobs with the stride.
func TestRiddenHorseGallopsAndBobs(t *testing.T) {
	top, _ := scene.ValleyTop(24, -12)
	a := &app{
		rng:         rand.New(rand.NewSource(1)),
		horseRiding: 0,
		horses: []horse{{
			mesh:   0,
			pos:    mgl32.Vec3{24, top, -12},
			state:  horseRun,
			timer:  10,
			target: mgl32.Vec3{24 + 60, top, -12},
		}},
	}
	start := a.horses[0].pos
	lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
	for i := 0; i < 180; i++ {
		a.updateRiddenHorse(&a.horses[0], 1.0/60)
		if i > 60 {
			if a.rigY < lo {
				lo = a.rigY
			}
			if a.rigY > hi {
				hi = a.rigY
			}
		}
	}
	h := a.horses[0]
	if h.speed < 5 {
		t.Fatalf("the ridden horse is not galloping: %.1f m/s", h.speed)
	}
	if h.gaitAmp < 0.5 {
		t.Fatalf("the gallop never swung the legs: amp=%.2f", h.gaitAmp)
	}
	if d := float32(math.Hypot(float64(h.pos[0]-start[0]), float64(h.pos[2]-start[2]))); d < 5 {
		t.Fatalf("the horse only moved %.1f m", d)
	}
	if hi-lo < 0.005 {
		t.Fatalf("the camera did not bob with the gallop: range %.3f m", hi-lo)
	}
	if absf(a.rigY-(h.pos[1]+horseSeat)) > 0.12 {
		t.Fatalf("the rider is not riding the horse: rigY=%.2f horse=%.2f", a.rigY, h.pos[1])
	}
}

// TestRiddenHorseRunsForwardWithoutCircling: ridden, the horse should hold a
// heading with a gentle drift and cover ground, not orbit a waypoint.
func TestRiddenHorseRunsForwardWithoutCircling(t *testing.T) {
	top, _ := scene.ValleyTop(0, -20)
	a := &app{
		rng:         rand.New(rand.NewSource(1)),
		horseRiding: 0,
		horses: []horse{{
			mesh:      0,
			pos:       mgl32.Vec3{0, top, -20},
			state:     horseRun,
			timer:     10,
			turn:      0.2,
			turnTimer: 10,
		}},
	}
	start := a.horses[0].pos
	path := float32(0)
	last := start
	for i := 0; i < 180; i++ { // 3 seconds
		a.updateRiddenHorse(&a.horses[0], 1.0/60)
		h := a.horses[0]
		path += float32(math.Hypot(float64(h.pos[0]-last[0]), float64(h.pos[2]-last[2])))
		last = h.pos
	}
	h := a.horses[0]
	net := float32(math.Hypot(float64(h.pos[0]-start[0]), float64(h.pos[2]-start[2])))
	if net < 15 {
		t.Fatalf("the horse only covered %.1f m in 3 s", net)
	}
	if path > 0 {
		if ratio := net / path; ratio < 0.9 {
			t.Fatalf("the horse is circling: net/path = %.2f", ratio)
		}
	}
	if want := float32(0.2 * 3); math.Abs(float64(h.yaw-want)) > 0.15 {
		t.Fatalf("heading drifted to %.2f rad, want about %.2f", h.yaw, want)
	}
}

// TestRiddenHorseRestsWhenTired: the free-running horse stops for a while and
// then sets off again.
func TestRiddenHorseRestsWhenTired(t *testing.T) {
	top, _ := scene.ValleyTop(24, -12)
	a := &app{
		rng:         rand.New(rand.NewSource(1)),
		horseRiding: 0,
		horses: []horse{{
			mesh:   0,
			pos:    mgl32.Vec3{24, top, -12},
			state:  horseRun,
			timer:  0.02,
			target: mgl32.Vec3{24 + 60, top, -12},
		}},
	}
	a.updateRiddenHorse(&a.horses[0], 0.05)
	if a.horses[0].state != horseRest {
		t.Fatalf("the tired horse did not rest")
	}
	a.updateRiddenHorse(&a.horses[0], 1.0/60)
	if v := a.horses[0].speed; v < 2.0 || v > 3.5 {
		t.Fatalf("a resting horse should walk slowly, not stop: %.1f m/s", v)
	}
	if a.horses[0].gaitAmp > 0.45 {
		t.Fatalf("the resting horse still gallops: amp=%.2f", a.horses[0].gaitAmp)
	}
	for i := 0; i < 60*6; i++ {
		a.updateRiddenHorse(&a.horses[0], 1.0/60)
	}
	if a.horses[0].state != horseRun || a.horses[0].speed == 0 {
		t.Fatalf("the horse did not set off again after resting")
	}
}

// TestBikeKnocksAnAnimalFlying: hitting a sheep throws it into the air, and it
// lands then bolts away from the bike instead of standing there.
func TestBikeKnocksAnAnimalFlying(t *testing.T) {
	top, _ := scene.ValleyTop(13, -3)
	a := &app{
		rng:        rand.New(rand.NewSource(1)),
		bikeRiding: true,
		bikeSpeed:  10,
		bikeYaw:    0,
		bikePos:    mgl32.Vec3{13, top, -3},
		animals: []animal{{
			pos:     mgl32.Vec3{13, top, -3.6},
			grazing: true,
			speed:   0.55,
		}},
	}
	a.rigPos = a.bikePos
	a.rigY = top

	if left := a.updateBike(1.0/60, 100); left {
		t.Fatalf("the bike crashed on a sheep")
	}
	an := &a.animals[0]
	if !an.airborne {
		t.Fatalf("the bike did not knock the sheep into the air")
	}
	if an.knock.Len() < 5 {
		t.Fatalf("the knockback is only %.1f m/s", an.knock.Len())
	}
	// It must be punted forward, faster than the bike, so it stays in view.
	fwd := mgl32.Vec3{0, 0, -1} // bike yaw 0
	if dot := an.knock[0]*fwd[0] + an.knock[2]*fwd[2]; dot < 0.8*an.knock.Len() {
		t.Fatalf("the animal was not punted forward: knock=%v", an.knock)
	}
	if an.knock.Len() <= a.bikeSpeed {
		t.Fatalf("the animal (%.1f m/s) is slower than the bike (%.1f m/s)",
			an.knock.Len(), a.bikeSpeed)
	}
	if an.flee <= 0 || an.grazing {
		t.Fatalf("the hit animal is not set to flee")
	}

	for i := 0; i < 600 && an.airborne; i++ {
		a.stepAirborneAnimal(an, 1.0/60)
	}
	if an.airborne {
		t.Fatalf("the sheep never landed")
	}
	ground, ok := scene.ValleyTop(an.pos[0], an.pos[2])
	if !ok || absf(an.pos[1]-ground) > 0.01 {
		t.Fatalf("the sheep landed off the ground: y=%.2f", an.pos[1])
	}
	if an.flee <= 0 {
		t.Fatalf("the landed sheep is not fleeing")
	}
	// It should be aimed away from the bike, not back at it.
	if d0 := math.Hypot(float64(an.pos[0]-a.bikePos[0]), float64(an.pos[2]-a.bikePos[2])); d0 > 0.1 {
		dx := an.target[0] - an.pos[0]
		dz := an.target[2] - an.pos[2]
		away := math.Hypot(float64(an.pos[0]-a.bikePos[0]), float64(an.pos[2]-a.bikePos[2]))
		if (float64(dx)*float64(an.pos[0]-a.bikePos[0])+float64(dz)*float64(an.pos[2]-a.bikePos[2]))/away < 0 {
			t.Fatalf("the fleeing target points back toward the bike")
		}
	}
}

// TestRiddenHorseTurnsAwayFromTheLake: steering toward the valley centre at the
// lake points across the water, which used to freeze the horse on the shore.
// It must turn away from the lake and get back onto the meadow.
func TestRiddenHorseTurnsAwayFromTheLake(t *testing.T) {
	lx, lz := scene.LakeCentre()
	startZ := lz + 40 // just outside the water, on the north shore
	top, ok := scene.ValleyTop(lx, startZ)
	if !ok || scene.ValleyInWater(lx, startZ) {
		t.Fatalf("test start is not dry land")
	}
	a := &app{
		rng:         rand.New(rand.NewSource(1)),
		horseRiding: 0,
		horses: []horse{{
			mesh:      0,
			pos:       mgl32.Vec3{lx, top, startZ},
			yaw:       0, // facing -Z, straight at the lake
			state:     horseRun,
			timer:     10,
			turnTimer: 10,
		}},
	}
	start := a.horses[0].pos
	stall, worstStall := 0, 0
	for i := 0; i < 300; i++ { // 5 s
		before := a.horses[0].pos
		a.moveHorseHeading(&a.horses[0], 9.0, 1.0/60)
		if a.horses[0].pos == before {
			stall++
			if stall > worstStall {
				worstStall = stall
			}
		} else {
			stall = 0
		}
		if scene.ValleyInWater(a.horses[0].pos[0], a.horses[0].pos[2]) {
			t.Fatalf("the horse entered the lake at frame %d", i)
		}
	}
	h := a.horses[0]
	if d := float32(math.Hypot(float64(h.pos[0]-start[0]), float64(h.pos[2]-start[2]))); d < 8 {
		t.Fatalf("the horse only moved %.1f m from the shore", d)
	}
	if worstStall > 30 {
		t.Fatalf("the horse froze at the shore for %d frames", worstStall)
	}
}
