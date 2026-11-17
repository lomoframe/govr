package scene

// Hot-air balloons are runtime meshes rather than baked scenery: each one
// drifts on its own slow path over the valley, so the skyline is never quite
// still. BalloonMesh is authored with the basket bottom at the origin and the
// renderer translates it to BalloonSpot.At each frame.

// BalloonSpot is one balloon's home over the valley.
type BalloonSpot struct {
	X, Z  float32 // home over the valley
	Y     float32 // basket-bottom height at rest
	R     float32 // envelope radius
	Color [3]float32
	// Phase offsets the drift so the balloons never move in lockstep.
	Phase float32
}

var balloonSpots = []BalloonSpot{
	{X: 70, Z: 10, Y: 61, R: 5.2, Color: [3]float32{0.86, 0.36, 0.30}, Phase: 0.0},
	{X: -20, Z: 84, Y: 69, R: 6.0, Color: [3]float32{0.32, 0.48, 0.74}, Phase: 2.1},
	{X: 108, Z: -60, Y: 55, R: 4.6, Color: [3]float32{0.92, 0.76, 0.30}, Phase: 4.3},
}

// BalloonSpots returns the anchors the runtime spawns balloons at.
func BalloonSpots() []BalloonSpot {
	return append([]BalloonSpot(nil), balloonSpots...)
}

// At returns the drifting pose at t seconds: the world position of the basket
// bottom plus a slow turn and sway. Two different periods per axis keep the
// motion from looking like a single sine wave.
func (b BalloonSpot) At(t float32) (pos [3]float32, yaw, roll, pitch float32) {
	pos[0] = b.X + 10*sinf(0.055*t+b.Phase) + 3*sinf(0.13*t+1.7*b.Phase)
	pos[2] = b.Z + 8*cosf(0.047*t+0.6*b.Phase) + 2.5*sinf(0.11*t+1.3*b.Phase)
	pos[1] = b.Y + 2*sinf(0.21*t+b.Phase)
	yaw = 0.35 * sinf(0.043*t+0.5*b.Phase)
	roll = 0.03 * sinf(0.17*t+b.Phase)
	pitch = 0.025 * cosf(0.19*t+0.7*b.Phase)
	return
}

// BalloonMesh builds the envelope, basket and ropes, with the basket bottom at
// the origin.
func BalloonMesh(b BalloonSpot) Part {
	var m builder
	m.sphere(0, 3.05+b.R, 0, b.R, 5, 9, false,
		func(t float32) [3]float32 { return lerp3(b.Color, [3]float32{0.95, 0.93, 0.88}, 0.25+0.5*t) })
	m.cone(0, 3.05+b.R*0.15, 0, b.R*0.42, b.R*0.5, 8, shade(b.Color, 0.85))

	basket := [3]float32{0.68, 0.52, 0.34}
	m.box([3]float32{0, 0.45, 0}, [3]float32{1.3, 0.9, 1.3}, 0, basket)
	for _, sx := range []float32{-1, 1} {
		for _, sz := range []float32{-1, 1} {
			m.box([3]float32{sx * 0.5, 1.85, sz * 0.5}, [3]float32{0.05, 2.1, 0.05}, 0, basket)
		}
	}
	return m.mesh([4]float32{1, 1, 1, 1}, 0, false)
}
