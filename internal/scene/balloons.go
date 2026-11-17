package scene

import "math"

// Hot-air balloons are runtime meshes rather than baked scenery: each one
// drifts on its own slow path over the valley, so the skyline is never quite
// still. BalloonMesh is authored with the basket bottom at the origin and the
// renderer translates it to BalloonSpot.At each frame.

// BalloonSpot is one balloon's home over the valley.
type BalloonSpot struct {
	X, Z float32 // home over the valley
	Y    float32 // basket-bottom height at rest
	R    float32 // envelope radius
	// Colors cycle around the envelope: one colour is a solid balloon, several
	// make vertical gores like a classic striped balloon.
	Colors [][3]float32
	// Phase offsets the drift so the balloons never move in lockstep.
	Phase float32
}

var (
	balloonRed    = [3]float32{0.98, 0.10, 0.08}
	balloonWhite  = [3]float32{1.00, 0.97, 0.92}
	balloonBlue   = [3]float32{0.05, 0.30, 0.95}
	balloonOrange = [3]float32{1.00, 0.42, 0.02}
	balloonYellow = [3]float32{1.00, 0.82, 0.04}
	balloonGreen  = [3]float32{0.08, 0.72, 0.20}
	balloonPurple = [3]float32{0.60, 0.10, 0.85}
	balloonTeal   = [3]float32{0.00, 0.72, 0.68}
	balloonCream  = [3]float32{1.00, 0.94, 0.78}
	balloonGold   = [3]float32{1.00, 0.72, 0.06}
)

// balloonSpots mixes solid envelopes with striped ones: red/white and
// blue/white gores, a rainbow, a sunrise gradient and a few muted pairs, plus
// plain navy, red and yellow balloons for contrast.
var balloonSpots = []BalloonSpot{
	{X: 70, Z: 10, Y: 61, R: 5.2, Colors: [][3]float32{balloonRed, balloonWhite}, Phase: 0.0},
	{X: -20, Z: 84, Y: 69, R: 6.0, Colors: [][3]float32{balloonBlue, balloonWhite}, Phase: 2.1},
	{X: 108, Z: -60, Y: 55, R: 4.6, Colors: [][3]float32{balloonOrange, balloonRed, balloonYellow}, Phase: 4.3},
	{X: -120, Z: -30, Y: 66, R: 5.6,
		Colors: [][3]float32{balloonRed, balloonOrange, balloonYellow, balloonGreen, balloonBlue, balloonPurple}, Phase: 1.2},
	{X: 30, Z: -140, Y: 74, R: 5.0, Colors: [][3]float32{balloonTeal, balloonCream}, Phase: 3.4},
	{X: -90, Z: 60, Y: 58, R: 4.8, Colors: [][3]float32{balloonPurple, balloonGold}, Phase: 5.6},
	{X: 150, Z: 80, Y: 80, R: 6.4, Colors: [][3]float32{{0.05, 0.16, 0.65}}, Phase: 0.7},
	{X: -40, Z: -90, Y: 52, R: 4.4, Colors: [][3]float32{balloonRed}, Phase: 2.8},
	{X: 175, Z: -10, Y: 68, R: 5.0, Colors: [][3]float32{balloonYellow}, Phase: 4.9},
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
	balloonEnvelope(&m, b)

	trim := b.Colors[0]
	if len(b.Colors) > 1 {
		trim = b.Colors[len(b.Colors)-1]
	}
	m.cone(0, 3.05+b.R*0.15, 0, b.R*0.42, b.R*0.5, 8, shade(trim, 0.85))

	basket := [3]float32{0.68, 0.52, 0.34}
	m.box([3]float32{0, 0.45, 0}, [3]float32{1.3, 0.9, 1.3}, 0, basket)
	for _, sx := range []float32{-1, 1} {
		for _, sz := range []float32{-1, 1} {
			m.box([3]float32{sx * 0.5, 1.85, sz * 0.5}, [3]float32{0.05, 2.1, 0.05}, 0, basket)
		}
	}
	return m.mesh([4]float32{1, 1, 1, 1}, 0, false)
}

// balloonLift brightens a gore towards the crown without washing its hue out:
// scaling the same colour keeps the stripes vivid, where blending towards white
// turned the palette pastel.
func balloonLift(base [3]float32, t float32) [3]float32 {
	k := 1 + 0.22*t
	return [3]float32{clamp01(base[0] * k), clamp01(base[1] * k), clamp01(base[2] * k)}
}

// balloonEnvelope builds the sphere with one colour per vertical gore. Twelve
// gores divide evenly into the two-, three- and six-colour palettes, which is
// what makes the stripes read at a distance.
func balloonEnvelope(m *builder, b BalloonSpot) {
	const rings, segments = 5, 12
	colors := b.Colors
	if len(colors) == 0 {
		colors = [][3]float32{balloonWhite}
	}
	cy := 3.05 + b.R
	for r := 0; r < rings; r++ {
		t0 := float32(r) / rings
		t1 := float32(r+1) / rings
		phi0 := math.Pi * float64(t0)
		phi1 := math.Pi * float64(t1)
		for s := 0; s < segments; s++ {
			th0 := 2 * math.Pi * float64(s) / segments
			th1 := 2 * math.Pi * float64(s+1) / segments
			p00 := spherePoint(0, cy, 0, b.R, phi0, th0)
			p01 := spherePoint(0, cy, 0, b.R, phi0, th1)
			p10 := spherePoint(0, cy, 0, b.R, phi1, th0)
			p11 := spherePoint(0, cy, 0, b.R, phi1, th1)
			base := colors[s%len(colors)]
			c00 := balloonLift(base, 1-t0)
			c01 := c00
			c10 := balloonLift(base, 1-t1)
			c11 := c10
			m.quadC(p00, p01, p11, p10, c00, c01, c11, c10)
		}
	}
}
