package main

// Horses: three of them graze and wander the meadow. They are not steerable:
// glide down onto a horse's back and it simply runs where it likes, rests when
// it is tired, then runs again. The rider's camera bobs with the gallop.

import (
	"log"
	"math"

	"github.com/go-gl/glfw/v3.3/glfw"
	"github.com/go-gl/mathgl/mgl32"

	"govr/internal/audio"
	"govr/internal/scene"
	"govr/internal/vr"
)

const (
	horseGraze = iota
	horseWalk
	horseRun
	horseRest
)

// horseSeat is how far above the horse's ground point the rider's rig sits, so
// the tracked head ends up at a rider's eye height above the saddle.
const horseSeat = 0.95

// horseRange keeps the herd well inside the meadow: the valley rim is 344 m out,
// but running to it means the horse spends its time on empty edge ground.
const horseRange float32 = 120

// horseSpots are where the three horses wait: on the meadow east of the plaza,
// clear of the camps and the lake.
var horseSpots = [][2]float32{{24, -12}, {44, -28}, {4, -36}}

// onHorse reports whether a valid horse is currently being ridden. The zero
// value of horseRiding is 0, so the index must be checked against the herd.
func (a *app) onHorse() bool {
	return a.horseRiding >= 0 && a.horseRiding < len(a.horses)
}

// horse is one free-running horse.
type horse struct {
	mesh      int
	pos       mgl32.Vec3
	yaw       float32
	speed     float32
	gait      float32
	gaitAmp   float32
	head      float32
	state     int
	timer     float32
	target    mgl32.Vec3
	hoofTimer float32
	// Ridden heading drift: a slow turn rate changed every few seconds, so the
	// horse runs forward with gentle curves instead of circling a waypoint.
	turn      float32
	turnTimer float32
}

// spawnHorses uploads the horse mesh and places the herd.
func (a *app) spawnHorses() {
	if a.renderer == nil {
		return
	}
	mesh, err := a.renderer.AddCritter(scene.HorseMesh())
	if err != nil {
		log.Printf("horse mesh: %v", err)
		return
	}
	a.horseMesh = mesh
	for _, s := range horseSpots {
		x, z := s[0], s[1]
		top, ok := scene.ValleyTop(x, z)
		if !ok || scene.ValleyInWater(x, z) {
			continue
		}
		h := horse{
			mesh:  mesh,
			pos:   mgl32.Vec3{x, top, z},
			yaw:   a.rng.Float32() * 2 * math.Pi,
			state: horseGraze,
			timer: 2 + a.rng.Float32()*4,
		}
		h.target = a.pickHorseTarget(&h, 6, 14)
		a.horses = append(a.horses, h)
	}
	log.Printf("horses: %d on the meadow", len(a.horses))
}

// pickHorseTarget chooses a dry, free spot near the horse to walk or run to.
func (a *app) pickHorseTarget(h *horse, near, far float32) mgl32.Vec3 {
	for i := 0; i < 16; i++ {
		ang := a.rng.Float32() * 2 * math.Pi
		r := near + a.rng.Float32()*(far-near)
		x := h.pos[0] + sinf(ang)*r
		z := h.pos[2] + cosf(ang)*r
		top, ok := scene.ValleyTop(x, z)
		if !ok || scene.ValleyInWater(x, z) || float32(math.Hypot(float64(x), float64(z+8))) > horseRange {
			continue
		}
		return mgl32.Vec3{x, top, z}
	}
	return h.pos
}

// updateHorses advances the herd. The ridden horse attaches the rig to its back
// every frame.
func (a *app) updateHorses(dt float32) {
	for i := range a.horses {
		h := &a.horses[i]
		if i == a.horseRiding {
			a.updateRiddenHorse(h, dt)
			continue
		}
		a.updateWildHorse(h, dt)
	}
}

// updateWildHorse cycles grazing, walking and the occasional short run.
func (a *app) updateWildHorse(h *horse, dt float32) {
	h.timer -= dt
	switch h.state {
	case horseGraze:
		h.head += (0.85 - h.head) * minf(1, 4*dt)
		h.gaitAmp += (0 - h.gaitAmp) * minf(1, 6*dt)
		h.speed = 0
		if h.timer <= 0 {
			if a.rng.Float32() < 0.3 {
				h.state = horseRun
				h.target = a.pickHorseTarget(h, 16, 30)
				h.timer = 5 + a.rng.Float32()*4
			} else {
				h.state = horseWalk
				h.target = a.pickHorseTarget(h, 6, 14)
				h.timer = 6 + a.rng.Float32()*5
			}
		}
	case horseWalk:
		h.head += (0 - h.head) * minf(1, 5*dt)
		h.gaitAmp += (0.35 - h.gaitAmp) * minf(1, 6*dt)
		a.moveHorse(h, 2.3, dt, 2.0)
		if h.timer <= 0 || h.speed == 0 {
			h.state = horseGraze
			h.timer = 2 + a.rng.Float32()*4
		}
	case horseRun:
		h.head += (0.05 - h.head) * minf(1, 6*dt)
		h.gaitAmp += (0.75 - h.gaitAmp) * minf(1, 5*dt)
		a.moveHorse(h, 14.0, dt, 1.7)
		if h.timer <= 0 || h.speed == 0 {
			h.state = horseGraze
			h.timer = 2.5 + a.rng.Float32()*4
		}
	}
}

// updateRiddenHorse makes the horse gallop forward with a gentle wander, rest
// by walking slowly, and carries the rider with a smooth, eased bob.
func (a *app) updateRiddenHorse(h *horse, dt float32) {
	h.timer -= dt
	h.turnTimer -= dt
	if h.turnTimer <= 0 {
		h.turnTimer = 2 + a.rng.Float32()*3
		h.turn = (a.rng.Float32()*2 - 1) * 0.22
	}
	if h.state == horseRest {
		h.head += (0.35 - h.head) * minf(1, 3*dt)
		h.gaitAmp += (0.30 - h.gaitAmp) * minf(1, 3*dt)
		a.moveHorseHeading(h, 2.6, dt)
		if h.timer <= 0 {
			h.state = horseRun
			h.timer = 45 + a.rng.Float32()*15
		}
	} else {
		h.state = horseRun
		h.head += (0.02 - h.head) * minf(1, 6*dt)
		h.gaitAmp += (0.78 - h.gaitAmp) * minf(1, 4*dt)
		a.moveHorseHeading(h, 18.0, dt)
		if h.timer <= 0 {
			h.state = horseRest
			h.timer = 0.7 + a.rng.Float32()*0.3
		}
	}

	// Hoofbeats: one per half stride, quieter at the resting walk.
	rate := maxf(h.speed*1.8, 1.5)
	h.hoofTimer -= dt
	if h.hoofTimer <= 0 {
		gain := float32(0.34)
		if h.state == horseRest {
			gain = 0.22
		}
		audio.Play(audio.Hoof, gain)
		h.hoofTimer = float32(math.Pi) / rate
	}

	// Camera bob: a slow cosine rather than |sin| (whose cusps felt jarring),
	// low amplitude, and eased so it never snaps.
	amp := h.gaitAmp / 0.78
	targetBob := float32(0)
	if amp > 0.12 {
		targetBob = (0.012 + 0.028*(0.5-0.5*cosf(h.gait*2))) * amp
	}
	a.horseBob += (targetBob - a.horseBob) * minf(1, 6*dt)
	targetPitch := 0.012 * sinf(h.gait) * amp
	a.horsePitch += (targetPitch - a.horsePitch) * minf(1, 5*dt)

	a.rigPos = h.pos
	a.rigY = h.pos[1] + horseSeat + a.horseBob
	a.rigYaw = h.yaw
	a.grounded = true
	a.vy = 0
	a.inputDir = mgl32.Vec3{}
}

// moveHorseHeading runs the horse mainly forward: a slow drift, an obstacle
// veer and a turn back inland at the water/edge. No waypoints, so it roams the
// whole meadow instead of looping around a point.
func (a *app) moveHorseHeading(h *horse, speed, dt float32) {
	h.yaw = wrapAngle(h.yaw + h.turn*dt)

	// Stay in the middle of the meadow: as the horse nears horseRange, bend the
	// heading back toward the valley centre instead of running along the rim.
	if r := float32(math.Hypot(float64(h.pos[0]), float64(h.pos[2]+8))); r > horseRange-30 {
		dx := float32(0) - h.pos[0]
		dz := float32(-8) - h.pos[2]
		want := float32(math.Atan2(float64(-dx), float64(-dz)))
		pull := minf(1, (r-(horseRange-30))/30) * 2.5
		h.yaw = wrapAngle(h.yaw + wrapAngle(want-h.yaw)*minf(1, pull*dt))
	}

	fx, fz := -sinf(h.yaw), -cosf(h.yaw)

	if ob, hit := bikeHits(a.obstacles, h.pos[0]+fx*3.5, h.pos[2]+fz*3.5); hit {
		rx, rz := cosf(h.yaw), -sinf(h.yaw)
		side := float32(1)
		if rx*(ob.X-h.pos[0])+rz*(ob.Z-h.pos[2]) > 0 {
			side = -1
		}
		h.yaw = wrapAngle(h.yaw + side*1.8*dt)
		fx, fz = -sinf(h.yaw), -cosf(h.yaw)
	}

	nx := h.pos[0] + fx*speed*dt
	nz := h.pos[2] + fz*speed*dt
	top, ok := scene.ValleyTop(nx, nz)
	if !ok || scene.ValleyInWater(nx, nz) {
		// At the lake, steering toward the valley centre points across the water
		// and the horse would push into the shore forever. Face away from the
		// lake instead; at the valley rim, head inland.
		var want float32
		if scene.ValleyInWater(nx, nz) {
			lx, lz := scene.LakeCentre()
			dx, dz := h.pos[0]-lx, h.pos[2]-lz
			want = float32(math.Atan2(float64(-dx), float64(-dz)))
		} else {
			dx, dz := float32(0)-h.pos[0], float32(-8)-h.pos[2]
			want = float32(math.Atan2(float64(-dx), float64(-dz)))
		}
		h.yaw = wrapAngle(h.yaw + wrapAngle(want-h.yaw)*minf(1, 6*dt))
		fx, fz = -sinf(h.yaw), -cosf(h.yaw)

		// Step back out of the shallows if the turn alone is not enough. This is
		// what used to freeze the horse on the shore.
		bx := h.pos[0] - fx*speed*0.5*dt
		bz := h.pos[2] - fz*speed*0.5*dt
		if btop, bok := scene.ValleyTop(bx, bz); bok && !scene.ValleyInWater(bx, bz) {
			h.pos = mgl32.Vec3{bx, btop, bz}
			h.speed = speed * 0.25
		} else {
			h.speed = 0
		}
		return
	}
	h.pos = mgl32.Vec3{nx, top, nz}
	h.speed = speed
	h.gait += speed * dt * 1.8
}

// moveHorse walks the horse toward its target, veering around trees, boulders
// and tents that sit in the way.
func (a *app) moveHorse(h *horse, speed, dt, turn float32) {
	dx := h.target[0] - h.pos[0]
	dz := h.target[2] - h.pos[2]
	if dx*dx+dz*dz < 0.8*0.8 {
		h.speed = 0
		return
	}
	want := float32(math.Atan2(float64(-dx), float64(-dz)))
	h.yaw = wrapAngle(h.yaw + wrapAngle(want-h.yaw)*minf(1, turn*dt))
	fx, fz := -sinf(h.yaw), -cosf(h.yaw)

	// Look a couple of metres ahead; if a trunk is there, aim off to the side
	// away from it instead of running through the scenery.
	if ob, hit := bikeHits(a.obstacles, h.pos[0]+fx*2.6, h.pos[2]+fz*2.6); hit {
		rx, rz := cosf(h.yaw), -sinf(h.yaw)
		side := float32(1)
		if rx*(ob.X-h.pos[0])+rz*(ob.Z-h.pos[2]) > 0 {
			side = -1
		}
		nx := h.pos[0] + fx*5 + rx*side*10
		nz := h.pos[2] + fz*5 + rz*side*10
		if top, ok := scene.ValleyTop(nx, nz); ok {
			h.target = mgl32.Vec3{nx, top, nz}
		}
	}

	nx := h.pos[0] + fx*speed*dt
	nz := h.pos[2] + fz*speed*dt
	top, ok := scene.ValleyTop(nx, nz)
	if !ok || scene.ValleyInWater(nx, nz) {
		h.speed = 0
		h.target = a.pickHorseTarget(h, 6, 14)
		return
	}
	h.pos = mgl32.Vec3{nx, top, nz}
	h.speed = speed
	h.gait += speed * dt * 1.8
}

// checkHorseMount lets a rider who is falling onto a horse's back take it over.
// Gliding in is the intended way; any airborne descent onto the saddle counts.
func (a *app) checkHorseMount() {
	if a.horseRiding >= 0 || a.riding || a.bikeRiding || a.grounded || a.vy >= 0 {
		return
	}
	for i := range a.horses {
		h := &a.horses[i]
		dx := a.rigPos[0] - h.pos[0]
		dz := a.rigPos[2] - h.pos[2]
		if dx*dx+dz*dz > 1.1*1.1 {
			continue
		}
		back := h.pos[1] + 1.55
		if a.rigY < back-0.4 || a.rigY > back+0.9 {
			continue
		}
		a.mountHorse(i)
		return
	}
}

func (a *app) mountHorse(i int) {
	h := &a.horses[i]
	a.horseRiding = i
	a.horseJumpHeld = true
	a.rigPos = h.pos
	a.rigY = h.pos[1] + horseSeat
	a.rigYaw = h.yaw
	a.grounded = true
	a.vy = 0
	a.carryVel = mgl32.Vec3{}
	a.glideHeld = false
	a.horsePitch = 0
	a.horseBob = 0
	h.state = horseRun
	h.timer = 45 + a.rng.Float32()*15
	h.target = a.pickHorseTarget(h, 30, 60)
	h.hoofTimer = 0
	audio.Play(audio.Neigh, 0.85)
	log.Printf("horse: mounted at (%.1f, %.1f)", h.pos[0], h.pos[2])
}

// horseJumpPressed reads the jump/glide button as an edge while riding: one
// press leaves the saddle.
func (a *app) horseJumpPressed() bool {
	jump := false
	if a.vrActive {
		if act, ok := vr.ReadActions(); ok {
			jump = act.Jump
		} else if _, st, ok := vr.Controller(vr.RightHand); ok {
			jump = st.A
		}
	} else if a.win != nil {
		jump = a.win.GetKey(glfw.KeySpace) == glfw.Press
	}
	pressed := jump && !a.horseJumpHeld
	a.horseJumpHeld = jump
	return pressed
}

// dismountHorse jumps off with the horse's speed.
func (a *app) dismountHorse() {
	h := &a.horses[a.horseRiding]
	speed := h.speed
	fwd := mgl32.Vec3{-sinf(h.yaw), 0, -cosf(h.yaw)}
	a.horseRiding = -1
	a.horseJumpHeld = true
	a.rigY = h.pos[1]
	a.grounded = false
	a.vy = jumpSpeed
	if speed > 1 {
		a.setCarry(fwd.Mul(speed*0.55), 1.4)
	}
	a.airJumps = 1
	a.jumpBuffer, a.dashBuffer = 0, 0
	a.jumpHeld = true
	a.horsePitch = 0
	a.horseBob = 0
	h.state = horseWalk
	h.timer = 4 + a.rng.Float32()*3
	h.target = a.pickHorseTarget(h, 5, 12)
	log.Printf("horse: jumped off at %.1f m/s", speed)
}
