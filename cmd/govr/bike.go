package main

// Motorcycle: the bike parked on the meadow below the east gate. The rider
// steers with the left stick, throttles with the right trigger and brakes with
// the left trigger; jump leaves the seat with the bike's speed. Hitting a tree,
// boulder or tent throws the rider off (camera tumbling) and lays the bike down
// until it rights itself a few seconds later.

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
	bikeMaxSpeed = 24.0 // metres per second on dry ground
	bikeWaterMax = 8.0  // the lake drags hard; you can cross it, slowly
	bikeAccel    = 8.5  // m/s² at full throttle
	bikeBrake    = 16.0 // m/s² at full brake
	bikeRadius   = 0.55 // collision footprint around the bike
	bikeSeatDrop = 0.16 // the rig sinks this much so the view sits at seat height
	// bikeSeatBack is how far the rider's eyes sit behind the bike's centre.
	// The player asked for the seat to be higher and a little further forward:
	// the eyes are now over the tank rather than behind it.
	bikeSeatBack  = 0.0
	bikeMountDist = 2.0
	// Leaving the seat keeps most of the bike's speed, like the coaster jump.
	bikeDismountKeep = 0.75
	// How long the camera tumbles after a crash.
	bikeFlipTime = 1.15
	// bikeMaxLean caps the cornering roll: the first version allowed 29°, which
	// the player found uncomfortable; a slight, clearly perceptible lean is all
	// he wants.
	bikeMaxLean = 0.18
)

// advanceBikeSpeed integrates throttle, brake and drag for one frame. Water
// caps the speed hard and adds drag, so the lake is crossable but slow.
func advanceBikeSpeed(v, throttle, brake float32, wet bool, dt float32) float32 {
	throttle = clamp(throttle, 0, 1)
	brake = clamp(brake, 0, 1)
	maxV := float32(bikeMaxSpeed)
	if wet {
		maxV = bikeWaterMax
		throttle *= 0.55
	}
	v += throttle * bikeAccel * dt
	v -= brake * bikeBrake * dt
	drag := float32(0.45) + 0.010*v*absf(v)
	if wet {
		drag += 2.2
	}
	v -= drag * dt
	if v > maxV {
		// Top speed is a cap, not a suggestion: the drag above is not enough to
		// balance full throttle on its own.
		v = maxV
	}
	if v < 0 {
		v = 0
	}
	return v
}

// bikeYawRate turns steering into a heading rate. It needs rolling speed:
// a parked bike does not pivot on the spot, and the rate eases in with speed.
// Positive steer is "right", which decreases rig yaw (forward is -Z, so a
// right-hand turn is a negative yaw rate).
func bikeYawRate(steer, v float32) float32 {
	if v < 0.05 {
		return 0
	}
	return -clamp(steer, -1, 1) * 1.5 * (v / (v + 10))
}

// bikeLean is the cornering roll: the lateral acceleration v·ω tilted against
// gravity. It grows with both speed and steering angle and saturates at
// bikeMaxLean (about 10°), which the player finds comfortable.
func bikeLean(steer, v float32) float32 {
	omega := bikeYawRate(steer, v)
	if omega == 0 {
		return 0
	}
	return clamp(float32(math.Atan(float64(v*omega/9.8))), -bikeMaxLean, bikeMaxLean)
}

// crashRoll eases a full 360° tumble across t in [0, 1].
func crashRoll(t float32) float32 {
	t = clamp(t, 0, 1)
	s := t * t * (3 - 2*t)
	return s * 2 * math.Pi
}

// bikeHits reports the first obstacle the bike footprint at (x, z) overlaps.
func bikeHits(obstacles []scene.Obstacle, x, z float32) (scene.Obstacle, bool) {
	for _, o := range obstacles {
		dx, dz := x-o.X, z-o.Z
		r := o.Radius + bikeRadius
		if dx*dx+dz*dz < r*r {
			return o, true
		}
	}
	return scene.Obstacle{}, false
}

// bikeSweep reports the first obstacle the bike swept through while moving from
// (x0, z0) to (x1, z1). At full speed a frame covers over a metre, so testing
// only the end point would let the bike tunnel through a thin trunk.
func bikeSweep(obstacles []scene.Obstacle, x0, z0, x1, z1 float32) (scene.Obstacle, bool) {
	dx, dz := x1-x0, z1-z0
	len2 := dx*dx + dz*dz
	for _, o := range obstacles {
		r := o.Radius + bikeRadius
		t := float32(0)
		if len2 > 1e-6 {
			t = ((o.X-x0)*dx + (o.Z-z0)*dz) / len2
			t = clamp(t, 0, 1)
		}
		px, pz := x0+t*dx, z0+t*dz
		ex, ez := px-o.X, pz-o.Z
		if ex*ex+ez*ez < r*r {
			return o, true
		}
	}
	return scene.Obstacle{}, false
}

// scareFromBike makes a grazing animal bolt when the bike gets close. The
// escape direction is biased sideways so a herd scatters instead of running in
// one line, and one alarm cry is allowed per short window so ten sheep do not
// all bleat on the same frame.
func (a *app) scareFromBike(an *animal, now float64) {
	if !a.bikeRiding || a.bikeSpeed < 1.5 || an.flee > 0 {
		return
	}
	const spookRange float32 = 35
	dx := an.pos[0] - a.bikePos[0]
	dz := an.pos[2] - a.bikePos[2]
	if dx*dx+dz*dz > spookRange*spookRange {
		return
	}
	an.flee = 3.0
	an.grazing = false
	d := float32(math.Hypot(float64(dx), float64(dz)))
	if d < 0.01 {
		dx, dz, d = 1, 0, 1
	}
	ang := float32(math.Atan2(float64(dx/d), float64(dz/d))) + (a.rng.Float32()*2-1)*0.6
	r := 14 + a.rng.Float32()*10
	an.target = mgl32.Vec3{an.pos[0] + sinf(ang)*r, 0, an.pos[2] + cosf(ang)*r}
	if now >= a.startleCd {
		a.startleCd = now + 0.3
		audio.Play(audio.Startle, 0.55)
	}
}

// stepFlee runs an animal away from the bike for one frame, faster than its
// normal amble and with its head up.
func (a *app) stepFlee(an *animal, dt float32) {
	an.flee -= dt
	an.head += (0 - an.head) * minf(1, 10*dt)
	dx := an.target[0] - an.pos[0]
	dz := an.target[2] - an.pos[2]
	d := float32(math.Hypot(float64(dx), float64(dz)))
	if d < 0.6 {
		an.flee = 0
		an.timer = 0.6
		return
	}
	wantYaw := float32(math.Atan2(float64(-dx), float64(-dz)))
	an.yaw = wrapAngle(an.yaw + wrapAngle(wantYaw-an.yaw)*minf(1, 8*dt))
	step := maxf(5.5, an.speed*5) * dt
	an.pos[0] += dx / d * step
	an.pos[2] += dz / d * step
	an.phase += step * 9
	if top, ok := scene.ValleyTop(an.pos[0], an.pos[2]); ok {
		an.pos[1] = top
	}
}

// hitAnimalsOnBike knocks any small animal the bike runs into flying: it
// screams, tumbles through the air and bolts away again once it lands.
func (a *app) hitAnimalsOnBike() {
	if a.bikeSpeed < 3 {
		return
	}
	for i := range a.animals {
		an := &a.animals[i]
		if an.fly || an.airborne || an.hitCd > 0 {
			continue
		}
		dx := an.pos[0] - a.bikePos[0]
		dz := an.pos[2] - a.bikePos[2]
		r := float32(bikeRadius + 0.45)
		if dx*dx+dz*dz > r*r {
			continue
		}
		// The animal is punted forward faster than the bike, so it stays in the
		// rider's view instead of being left behind; a little sideways offset
		// depending on which side it was clipped keeps it from looking scripted.
		fwd := mgl32.Vec3{-sinf(a.bikeYaw), 0, -cosf(a.bikeYaw)}
		right := mgl32.Vec3{cosf(a.bikeYaw), 0, -sinf(a.bikeYaw)}
		side := float32(0)
		if off := dx*right[0] + dz*right[2]; off > 0.05 {
			side = 1
		} else if off < -0.05 {
			side = -1
		}
		dir := fwd.Add(right.Mul(side * 0.25)).Normalize()
		an.airborne = true
		an.vy = 3.0 + 0.08*a.bikeSpeed
		an.knock = dir.Mul(a.bikeSpeed*1.4 + 3)
		an.spin = (a.rng.Float32()*2 - 1) * 7
		an.flee = 3.5
		an.grazing = false
		an.hitCd = 1.5
		audio.Play(audio.Scream, 1.0)
	}
}

// stepAirborneAnimal advances one animal that was knocked into the air. It
// returns true while the animal is still flying, so the caller skips its
// ground behaviour; on landing it is aimed away from the bike and flees.
func (a *app) stepAirborneAnimal(an *animal, dt float32) bool {
	if !an.airborne {
		return false
	}
	an.vy -= gravity * dt
	an.knock = an.knock.Mul(float32(math.Exp(-1.1 * float64(dt))))
	an.pos[0] += an.knock[0] * dt
	an.pos[2] += an.knock[2] * dt
	an.pos[1] += an.vy * dt
	an.yaw = wrapAngle(an.yaw + an.spin*dt)

	top, ok := scene.ValleyTop(an.pos[0], an.pos[2])
	if ok && an.pos[1] <= top {
		an.pos[1] = top
		an.airborne = false
		an.vy = 0
		an.knock = mgl32.Vec3{}
		an.spin = 0
		an.flee = 3.0
		dx := an.pos[0] - a.bikePos[0]
		dz := an.pos[2] - a.bikePos[2]
		d := float32(math.Hypot(float64(dx), float64(dz)))
		if d < 0.01 {
			dx, dz, d = 1, 0, 1
		}
		an.target = mgl32.Vec3{an.pos[0] + dx/d*10, an.pos[1], an.pos[2] + dz/d*10}
	}
	return true
}

// checkBikeBoard puts the player on the bike when they walk up to it.
func (a *app) checkBikeBoard(now float64) {
	if a.bikeRiding || a.bikeFallen || !a.grounded || a.bikeMesh < 0 {
		return
	}
	if now < a.bikeCd {
		return
	}
	dx, dz := a.rigPos[0]-a.bikePos[0], a.rigPos[2]-a.bikePos[2]
	d2 := dx*dx + dz*dz
	if a.bikeNeedLeave {
		// Do not silently re-board a rider who just jumped off: walk a few metres
		// away first. Without this Y looked dead because the game had put the
		// player back on the bike while they thought they were on foot.
		if d2 < 3*3 {
			return
		}
		a.bikeNeedLeave = false
	}
	if d2 > bikeMountDist*bikeMountDist {
		return
	}
	if absf(a.rigY-a.bikePos[1]) > 1.4 {
		return
	}
	a.mountBike(now)
}

func (a *app) mountBike(now float64) {
	a.bikeRiding = true
	a.bikeNeedLeave = false
	a.bikeStartedAt = now
	a.bikeSpeed = 0
	a.bikeSteer = 0
	a.bikeLean = 0
	a.bikeThrottle = 0
	a.bikePrevThr, a.bikePrevBrake = 0, 0
	a.bikeJumpHeld = false
	a.viewRoll, a.viewTilt = 0, 0
	fwd := mgl32.Vec3{-sinf(a.bikeYaw), 0, -cosf(a.bikeYaw)}
	a.rigYaw = a.bikeYaw
	a.rigPos = mgl32.Vec3{a.bikePos[0] - fwd[0]*bikeSeatBack, a.bikePos[1], a.bikePos[2] - fwd[2]*bikeSeatBack}
	a.rigY = a.bikePos[1] - bikeSeatDrop
	a.vy = 0
	a.grounded = true
	a.inputDir = mgl32.Vec3{}
	audio.Play(audio.Ignition, 0.85)
	log.Printf("motorcycle: boarded at (%.1f, %.1f)", a.bikePos[0], a.bikePos[2])
}

// readBikeInput maps the controls: left stick steers, right trigger throttles,
// left trigger brakes, jump leaves the seat. Desktop uses A/D, W, S and Space.
func (a *app) readBikeInput() (throttle, brake, steer float32, jump bool) {
	if a.vrActive {
		if act, ok := vr.ReadActions(); ok {
			return clamp(act.Trigger, 0, 1), clamp(act.Brake, 0, 1), act.MoveX, act.Jump
		}
		if _, st, ok := vr.Controller(vr.RightHand); ok {
			throttle = clamp(st.TriggerAxis, 0, 1)
			jump = st.A
		}
		if _, st, ok := vr.Controller(vr.LeftHand); ok {
			brake = clamp(st.TriggerAxis, 0, 1)
			steer = st.AxisX
			jump = jump || st.A
		}
		return throttle, brake, steer, jump
	}
	if a.win == nil {
		return 0, 0, 0, false
	}
	if a.win.GetKey(glfw.KeyW) == glfw.Press || a.win.GetKey(glfw.KeyUp) == glfw.Press {
		throttle = 1
	}
	if a.win.GetKey(glfw.KeyS) == glfw.Press || a.win.GetKey(glfw.KeyDown) == glfw.Press {
		brake = 1
	}
	if a.win.GetKey(glfw.KeyD) == glfw.Press || a.win.GetKey(glfw.KeyRight) == glfw.Press {
		steer += 1
	}
	if a.win.GetKey(glfw.KeyA) == glfw.Press || a.win.GetKey(glfw.KeyLeft) == glfw.Press {
		steer -= 1
	}
	return throttle, brake, steer, a.win.GetKey(glfw.KeySpace) == glfw.Press
}

// updateBike advances a ridden bike and seats the rig on it. It returns true
// when the player left the seat this frame (jump or crash), so the caller runs
// the normal falling physics for them.
func (a *app) updateBike(dt float32, now float64) bool {
	throttle, brake, steerIn, jump := a.readBikeInput()
	if jump && !a.bikeJumpHeld {
		a.dismountBike(now)
		return true
	}
	a.bikeJumpHeld = jump

	if throttle > 0.2 && a.bikePrevThr <= 0.2 {
		audio.Play(audio.Accel, 0.7)
	}
	if brake > 0.2 && a.bikePrevBrake <= 0.2 {
		audio.Play(audio.Brake, 0.7)
	}
	a.bikePrevThr, a.bikePrevBrake = throttle, brake
	a.bikeThrottle = throttle

	a.bikeSteer += (clamp(steerIn, -1, 1) - a.bikeSteer) * minf(1, 7*dt)

	wet := scene.ValleyInWater(a.bikePos[0], a.bikePos[2])
	enteredWater := wet && !a.bikeWet
	a.bikeWet = wet
	a.bikeSpeed = advanceBikeSpeed(a.bikeSpeed, throttle, brake, wet, dt)

	omega := bikeYawRate(a.bikeSteer, a.bikeSpeed)
	if wet {
		omega *= 0.7
	}
	a.bikeYaw = wrapAngle(a.bikeYaw + omega*dt)
	a.bikeLean += (bikeLean(a.bikeSteer, a.bikeSpeed) - a.bikeLean) * minf(1, 8*dt)

	fwd := mgl32.Vec3{-sinf(a.bikeYaw), 0, -cosf(a.bikeYaw)}
	nx := a.bikePos[0] + fwd[0]*a.bikeSpeed*dt
	nz := a.bikePos[2] + fwd[2]*a.bikeSpeed*dt
	if _, ok := scene.ValleyTop(nx, nz); !ok {
		// Do not ride off the edge of the landscape.
		nx, nz = a.bikePos[0], a.bikePos[2]
		a.bikeSpeed = 0
	}
	if ob, hit := bikeSweep(a.obstacles, a.bikePos[0], a.bikePos[2], nx, nz); hit {
		if a.bikeSpeed > 5 {
			a.crashBike(now, ob)
			return true
		}
		// A gentle nudge into a trunk just stops the bike.
		nx, nz = a.bikePos[0], a.bikePos[2]
		if a.bikeSpeed > 0.8 {
			audio.Play(audio.Landing, 0.35)
		}
		a.bikeSpeed = 0
	}
	top, ok := scene.ValleyTop(nx, nz)
	if !ok {
		top = a.bikePos[1]
	}
	a.bikePos = mgl32.Vec3{nx, top, nz}
	a.hitAnimalsOnBike()
	a.rigPos = mgl32.Vec3{nx - fwd[0]*bikeSeatBack, top, nz - fwd[2]*bikeSeatBack}
	a.rigY = top - bikeSeatDrop
	a.rigYaw = a.bikeYaw
	a.grounded = true
	a.viewRoll = a.bikeLean

	if wet && a.bikeSpeed > 1.2 {
		if enteredWater && a.bikeSpeed > 2 {
			a.emitBikeSplash(1.5)
		}
		a.bikeSplashT -= dt
		if a.bikeSplashT <= 0 {
			a.bikeSplashT = 0.18
			a.emitBikeSplash(0.18 + 0.03*a.bikeSpeed)
		}
	} else {
		a.bikeSplashT = 0
	}
	return false
}

// updateBikeIdle coasts an unridden bike to a stop and stands a crashed one back
// up after a few seconds, so the player cannot lose it permanently.
func (a *app) updateBikeIdle(dt float32, now float64) {
	if a.bikeFallen {
		a.stepFallenBike(dt)
		if now >= a.bikeRightAt && a.bikeVY == 0 && a.bikeKnock.Len() < 0.2 {
			// Make sure the bike did not come to rest inside a trunk: that is what
			// used to leave it stuck against the obstacle for the next ride.
			a.clearBikeFromObstacles()
			a.bikeFallen = false
			a.bikeFallRoll = 0
			a.bikeYaw = a.bikeFallYaw
			a.bikeKnock = mgl32.Vec3{}
			a.bikeVY, a.bikeSpin = 0, 0
			log.Printf("motorcycle: picked itself up at (%.1f, %.1f)", a.bikePos[0], a.bikePos[2])
		}
		return
	}
	a.bikeLean = 0
	if a.bikeSpeed <= 0.05 {
		a.bikeSpeed = 0
		return
	}
	fwd := mgl32.Vec3{-sinf(a.bikeYaw), 0, -cosf(a.bikeYaw)}
	nx := a.bikePos[0] + fwd[0]*a.bikeSpeed*dt
	nz := a.bikePos[2] + fwd[2]*a.bikeSpeed*dt
	if _, hit := bikeSweep(a.obstacles, a.bikePos[0], a.bikePos[2], nx, nz); hit {
		a.bikeSpeed = 0
		return
	}
	top, ok := scene.ValleyTop(nx, nz)
	if !ok {
		a.bikeSpeed = 0
		return
	}
	a.bikePos = mgl32.Vec3{nx, top, nz}
	a.bikeSpeed = maxf(0, a.bikeSpeed-3.5*dt)
}

// dismountBike jumps off with the bike's momentum.
func (a *app) dismountBike(now float64) {
	speed := a.bikeSpeed
	fwd := mgl32.Vec3{-sinf(a.bikeYaw), 0, -cosf(a.bikeYaw)}
	a.bikeRiding = false
	a.bikeJumpHeld = true
	a.grounded = false
	a.vy = jumpSpeed
	if speed > 0.5 {
		a.setCarry(fwd.Mul(speed*bikeDismountKeep), 1.2)
	}
	a.airJumps = 1
	a.jumpBuffer, a.dashBuffer = 0, 0
	a.jumpHeld = true // the same A press must not double-jump next frame
	a.rigY = a.bikePos[1]
	a.viewRoll, a.viewTilt = 0, 0
	a.bikeNeedLeave = true
	a.bikeCd = now + 1.8
	a.prevZ = a.rigPos[2]
	log.Printf("motorcycle: jumped off at %.1f m/s", speed)
}

// crashBike separates rider and bike: both are knocked clear of the obstacle,
// the bike tumbles through the air and lies down, the rider is thrown and the
// camera tumbles a full turn.
func (a *app) crashBike(now float64, ob scene.Obstacle) {
	speed := a.bikeSpeed
	fwd := mgl32.Vec3{-sinf(a.bikeYaw), 0, -cosf(a.bikeYaw)}
	side := float32(1)
	if a.bikeSteer < 0 {
		side = -1
	}
	// Fly away from whatever was hit. Without this the bike stopped at the trunk
	// and stayed lying inside its collision circle, so the next ride crashed on
	// the spot without even moving.
	away := mgl32.Vec3{a.bikePos[0] - ob.X, 0, a.bikePos[2] - ob.Z}
	if away.Len() < 0.01 {
		away = fwd.Mul(-1)
	}
	away = away.Normalize()

	a.bikeRiding = false
	a.bikeJumpHeld = true
	a.bikeFallen = true
	a.bikeSpeed = 0
	a.bikeFallRoll = side * 1.45
	a.bikeFallYaw = wrapAngle(a.bikeYaw + side*0.6)
	a.bikeKnock = away.Mul(5 + speed*0.28)
	a.bikeVY = 2.5 + speed*0.18
	a.bikeSpin = side * (3 + speed*0.15)
	a.bikeRightAt = now + 4.0
	a.rigY = a.bikePos[1]
	a.grounded = false
	a.vy = 2.6 + minf(2.4, speed*0.12)
	// The rider is bounced away from the obstacle too, not forward through it.
	a.setCarry(away.Mul(speed*0.85), 1.1)
	a.airJumps = 1
	a.jumpBuffer, a.dashBuffer = 0, 0
	a.crashFlipT = bikeFlipTime
	a.crashFlipDir = side
	a.viewTilt = 0
	a.bikeNeedLeave = true
	a.bikeCd = now + 2.5
	audio.Play(audio.Crash, 1.0)
	if scene.ValleyInWater(a.bikePos[0], a.bikePos[2]) {
		a.emitBikeSplash(1.8)
	}
	log.Printf("motorcycle: crashed at %.1f m/s — rider and bike thrown clear", speed)
}

// stepFallenBike flies the crashed bike away from the obstacle and settles it on
// the ground, spinning and tumbling as it goes.
func (a *app) stepFallenBike(dt float32) {
	if a.bikeKnock.Len() < 0.05 && a.bikeVY == 0 {
		return
	}
	a.bikeVY -= gravity * dt
	a.bikeKnock = a.bikeKnock.Mul(float32(math.Exp(-0.35 * float64(dt))))
	nx := a.bikePos[0] + a.bikeKnock[0]*dt
	nz := a.bikePos[2] + a.bikeKnock[2]*dt
	ny := a.bikePos[1] + a.bikeVY*dt
	top, ok := scene.ValleyTop(nx, nz)
	if !ok {
		// Do not throw the bike off the edge of the landscape.
		nx, nz = a.bikePos[0], a.bikePos[2]
		top, _ = scene.ValleyTop(nx, nz)
		a.bikeKnock = mgl32.Vec3{}
	}
	if ny <= top {
		ny = top
		if a.bikeVY < -2.5 {
			a.bikeVY = -a.bikeVY * 0.35
			a.bikeKnock = a.bikeKnock.Mul(0.6)
			a.bikeSpin *= 0.7
		} else {
			a.bikeVY = 0
			a.bikeKnock = a.bikeKnock.Mul(0.25)
			if a.bikeKnock.Len() < 0.5 {
				a.bikeKnock = mgl32.Vec3{}
				a.bikeSpin = 0
				a.clearBikeFromObstacles()
			}
		}
	}
	a.bikePos = mgl32.Vec3{nx, ny, nz}
	a.bikeFallRoll = wrapAngle(a.bikeFallRoll + a.bikeSpin*dt)
}

// clearBikeFromObstacles nudges a resting bike out of any collision circle it
// overlaps, so it can be ridden again instead of spawning inside a trunk.
func (a *app) clearBikeFromObstacles() {
	for i := 0; i < 8; i++ {
		ob, hit := bikeHits(a.obstacles, a.bikePos[0], a.bikePos[2])
		if !hit {
			return
		}
		dx := a.bikePos[0] - ob.X
		dz := a.bikePos[2] - ob.Z
		d := float32(math.Hypot(float64(dx), float64(dz)))
		if d < 0.01 {
			dx, dz, d = 1, 0, 1
		}
		r := ob.Radius + bikeRadius + 0.4
		a.bikePos[0] = ob.X + dx/d*r
		a.bikePos[2] = ob.Z + dz/d*r
		if top, ok := scene.ValleyTop(a.bikePos[0], a.bikePos[2]); ok {
			a.bikePos[1] = top
		}
	}
}

// updateViewFlip drives the crash tumble; it is inert otherwise.
func (a *app) updateViewFlip(dt float32) {
	if a.crashFlipT <= 0 {
		return
	}
	a.crashFlipT -= dt
	t := 1 - maxf(a.crashFlipT, 0)/bikeFlipTime
	a.viewRoll = a.crashFlipDir * crashRoll(t)
	a.viewTilt = 0.35 * sinf(math.Pi*t)
	if a.crashFlipT <= 0 {
		a.crashFlipT = 0
		a.viewRoll, a.viewTilt = 0, 0
	}
}

// emitBikeSplash throws spray off the front wheel and plays the matching plash.
// The jets start either side of the front wheel rather than under the rider:
// spray emitted at the bike's centre is hidden by the tank in first person.
func (a *app) emitBikeSplash(intensity float32) {
	if a.bikeSplash == nil {
		return
	}
	y := scene.LakeSurfaceY()
	fwd := mgl32.Vec3{-sinf(a.bikeYaw), 0, -cosf(a.bikeYaw)}
	side := mgl32.Vec3{-fwd[2], 0, fwd[0]}
	base := mgl32.Vec3{a.bikePos[0] + fwd[0]*1.3, y, a.bikePos[2] + fwd[2]*1.3}
	a.bikeSplash.Emit(base, intensity, 1.0)
	for _, s := range []float32{-1, 1} {
		jet := mgl32.Vec3{
			base[0] + side[0]*s*0.65,
			y,
			base[2] + side[2]*s*0.65,
		}
		a.bikeSplash.Emit(jet, intensity*0.5, 0.4)
	}
	gain := float32(0.22)
	if intensity > 1 {
		gain = 0.65
	}
	audio.Play(audio.Splash, gain)
}
