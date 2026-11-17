package scene

import (
	"math"
	"sync"
)

// CoasterPose is the track frame at one point of the ride.
type CoasterPose struct {
	Pos     [3]float32
	Tangent [3]float32
	Up      [3]float32
	Right   [3]float32
}

// CoasterPath is the closed, arc-length sampled roller-coaster centreline. The
// ride and the glass track geometry both use it, so they can never drift apart.
type CoasterPath struct {
	poses  []CoasterPose
	step   float32
	length float32
}

// Length is the lap length in metres.
func (p *CoasterPath) Length() float32 { return p.length }

// At samples the track at arc length s, wrapping around a lap.
func (p *CoasterPath) At(s float32) CoasterPose {
	if p == nil || p.length == 0 {
		return CoasterPose{Up: [3]float32{0, 1, 0}, Right: [3]float32{1, 0, 0}}
	}
	s = float32(math.Mod(float64(s), float64(p.length)))
	if s < 0 {
		s += p.length
	}
	i := int(s / p.step)
	if i >= len(p.poses) {
		i = len(p.poses) - 1
	}
	u := (s - float32(i)*p.step) / p.step
	a := p.poses[i]
	b := p.poses[(i+1)%len(p.poses)]
	pose := CoasterPose{
		Pos:     lerp3(a.Pos, b.Pos, clamp01(u)),
		Tangent: vNorm(lerp3(a.Tangent, b.Tangent, u)),
	}
	// Interpolating banked frames can tilt the up vector off the normal plane;
	// project it back so the frame stays orthogonal through the loop.
	up := lerp3(a.Up, b.Up, u)
	up = vSub(up, vScale(pose.Tangent, vDot(up, pose.Tangent)))
	if vLen(up) < 1e-3 {
		up = [3]float32{0, 1, 0}
	}
	pose.Up = vNorm(up)
	pose.Right = vNorm(vCross(pose.Tangent, pose.Up))
	return pose
}

// coasterControl is the closed route. It starts at the station south of the
// plaza, runs west around the valley, hugs the ground along the south rim,
// climbs the east side, does a vertical loop on the north straight, then drops
// back through the middle to the station.
var coasterBase = [][3]float32{
	{0, 0.8, 8},      // boarding point right at the south gate, heading west
	{-20, 0.8, 8},    // horizontal run beside the gate
	{-40, 0.8, 8},    //
	{-60, 8, 26},     // lift hill
	{-105, 25, 55},   //
	{-150, 45, 90},   //
	{-185, 55, 130},  // high south-west
	{-200, 45, 175},  //
	{-195, 10, 205},  // dive
	{-175, -15, 215}, //
	{-140, -28, 210}, // ground-hugging south-west
	{-90, -32, 200},  //
	{-40, -30, 195},  //
	{10, -28, 200},   //
	{60, -30, 210},   //
	{110, -25, 215},  // ground-hugging south-east
	{150, -10, 200},  //
	{175, 15, 170},   // climb the east side
	{185, 40, 130},   //
	{180, 65, 85},    //
	{160, 90, 40},    // high east
	{130, 110, -10},  //
	{90, 130, -60},   // high north-east
	{55, 130, -100},  //
	{30, 118, -130},  // dive into an airtime valley instead of a loop
	{18, 108, -142},  //
	{8, 96, -152},    // climb out north-west
	{-35, 108, -168}, //
	{-75, 100, -185}, // high north-west
	{-105, 80, -190}, //
	{-115, 55, -175}, // turn back south
	{-100, 32, -145}, //
	{-70, 16, -110},  //
	{-30, 6, -70},    // drop over the middle
	{10, 3, -35},     //
	{45, 2, 0},       //
	{70, 1.5, 30},    // approach the station from the east
	{40, 1.2, 34},    //
	{18, 1.2, 28},    //
}

// buildCoasterControl turns one grand tour into three nested laps: the first
// at full scale, the second scaled down and reversed, the third wider and
// higher. Transitions near the station climb between layers, so the lap is
// roughly three times as long without repeating the same view.
func buildCoasterControl() [][3]float32 {
	base := coasterBase
	out := make([][3]float32, 0, len(base)*3+24)
	out = append(out, base[0])
	type layer struct {
		scale, dy float32
	}
	layers := []layer{{1, 0}, {0.9, 25}, {1.05, 50}}
	for i, l := range layers {
		if i == 1 {
			// Continue west across the south side of the station and climb into
			// the next layer; no 180-degree switchback.
			out = append(out, [3]float32{0, 10, 26}, [3]float32{-15, 20, 22})
		}
		if i == 2 {
			// Climb east of the plaza into a two-turn descending helix. The
			// clockwise helix enters and leaves heading west, matching the
			// next layer.
			out = append(out,
				[3]float32{35, 55, -10}, [3]float32{40, 90, -40},
				[3]float32{30, 125, -64}, [3]float32{10, 138, -68})
			const turns = 2
			const steps = 16
			for k := 0; k < steps; k++ {
				u := float64(k) / float64(steps-1)
				ang := -math.Pi/2 - 2*math.Pi*turns*u
				out = append(out, [3]float32{
					60 * float32(math.Cos(ang)),
					float32(140 - 80*u),
					-8 + 60*float32(math.Sin(ang)),
				})
			}
			out = append(out, [3]float32{-12, 58, -30})
		}
		for j := 1; j < len(base); j++ {
			p := base[j]
			out = append(out, [3]float32{p[0] * l.scale, p[1] + l.dy, p[2] * l.scale})
		}
	}
	// Wide descending return loop, approaching the station from the east.
	out = append(out,
		[3]float32{0, 45, 35}, [3]float32{-35, 35, 50},
		[3]float32{-30, 20, 65}, [3]float32{5, 10, 60},
		[3]float32{30, 5, 20}, [3]float32{25, 0.8, 8}, [3]float32{12, 0.8, 8})
	return out
}

var coasterControl = buildCoasterControl()

var (
	coasterOnce sync.Once
	coasterPath *CoasterPath
)

// Coaster returns the shared track path, building it on first use.
func Coaster() *CoasterPath {
	coasterOnce.Do(func() { coasterPath = buildCoasterPath() })
	return coasterPath
}

// CoasterStationPoint is where the car waits and the player boards.
func CoasterStationPoint() [3]float32 { return Coaster().At(0).Pos }

func buildCoasterPath() *CoasterPath {
	pts := coasterControl
	n := len(pts)
	const per = 32
	dense := make([][3]float32, 0, n*per+1)
	for i := 0; i < n; i++ {
		p0 := pts[(i-1+n)%n]
		p1 := pts[i]
		p2 := pts[(i+1)%n]
		p3 := pts[(i+2)%n]
		for k := 0; k < per; k++ {
			dense = append(dense, catmullRom(p0, p1, p2, p3, float32(k)/per))
		}
	}
	dense = append(dense, pts[0])

	cum := make([]float32, len(dense))
	for i := 1; i < len(dense); i++ {
		cum[i] = cum[i-1] + vLen(vSub(dense[i], dense[i-1]))
	}
	const step = float32(2)
	count := int(cum[len(cum)-1] / step)
	if count < 3 {
		count = 3
	}
	poses := make([]CoasterPose, count)
	j := 0
	for i := 0; i < count; i++ {
		target := float32(i) * step
		for j+1 < len(dense)-1 && cum[j+1] < target {
			j++
		}
		seg := cum[j+1] - cum[j]
		u := float32(0)
		if seg > 0 {
			u = (target - cum[j]) / seg
		}
		poses[i].Pos = lerp3(dense[j], dense[j+1], clamp01(u))
	}

	// Tangents from neighbouring samples.
	for i := range poses {
		next := poses[(i+1)%count].Pos
		prev := poses[(i-1+count)%count].Pos
		poses[i].Tangent = vNorm(vSub(next, prev))
	}

	// Curvature drives the bank proportionally: straights stay level, gentle
	// bends lean a little, tight turns lean hard into the inside. Curvature is
	// the horizontal heading change per metre, smoothed across neighbours.
	heading := make([]float32, count)
	for i := range poses {
		heading[i] = float32(math.Atan2(float64(poses[i].Tangent[0]), float64(poses[i].Tangent[2])))
	}
	curv := make([]float32, count)
	for i := range poses {
		d := wrapPi(heading[(i+1)%count] - heading[(i-1+count)%count])
		curv[i] = d / (2 * step)
	}
	for pass := 0; pass < 2; pass++ {
		next := make([]float32, count)
		for i := range curv {
			sum := float32(0)
			for k := -2; k <= 2; k++ {
				sum += curv[(i+k+count)%count]
			}
			next[i] = sum / 5
		}
		curv = next
	}

	// No loops in the route: level every frame against world up, then lean it
	// into the turn with the centrifugal bank. The previous up is only used
	// where the tangent is nearly vertical and world up has no projection.
	worldUp := [3]float32{0, 1, 0}
	prevUp := vSub(worldUp, vScale(poses[0].Tangent, vDot(worldUp, poses[0].Tangent)))
	if vLen(prevUp) < 1e-3 {
		prevUp = [3]float32{1, 0, 0}
	}
	prevUp = vNorm(prevUp)
	for i := range poses {
		t := poses[i].Tangent
		level := vSub(worldUp, vScale(t, vDot(worldUp, t)))
		up := prevUp
		if vLen(level) > 0.15 {
			up = vNorm(level)
		} else {
			up = vSub(prevUp, vScale(t, vDot(prevUp, t)))
			if vLen(up) < 0.05 {
				alt := [3]float32{1, 0, 0}
				if math.Abs(float64(t[0])) > 0.9 {
					alt = [3]float32{0, 0, 1}
				}
				up = vSub(alt, vScale(t, vDot(alt, t)))
			}
			up = vNorm(up)
		}
		right := vNorm(vCross(t, up))

		const designSpeed = float32(26)
		bank := -float32(math.Atan(float64(designSpeed * designSpeed * curv[i] / 9.81)))
		bank = clampf(bank, -1.15, 1.15)
		bank *= clampf(1-(float32(math.Abs(float64(t[1])))-0.5)/0.3, 0, 1)
		if bank != 0 {
			cb := float32(math.Cos(float64(bank)))
			sb := float32(math.Sin(float64(bank)))
			up = vNorm(add(vScale(up, cb), vScale(right, sb)))
		}
		poses[i].Up = up
		poses[i].Right = vNorm(vCross(t, up))
	}

	return &CoasterPath{poses: poses, step: step, length: cum[len(cum)-1]}
}

// catmullRom evaluates a centripetal Catmull-Rom segment at t in [0,1).
func catmullRom(p0, p1, p2, p3 [3]float32, t float32) [3]float32 {
	d := func(a, b [3]float32) float32 {
		return float32(math.Sqrt(math.Sqrt(float64(vLen2(vSub(b, a))))))
	}
	t0 := float32(0)
	t1 := t0 + d(p0, p1)
	t2 := t1 + d(p1, p2)
	t3 := t2 + d(p2, p3)
	if t1 == t0 {
		t1 = t0 + 1e-3
	}
	if t2 == t1 {
		t2 = t1 + 1e-3
	}
	if t3 == t2 {
		t3 = t2 + 1e-3
	}
	u := t1 + (t2-t1)*t
	a1 := add(vScale(p0, (t1-u)/(t1-t0)), vScale(p1, (u-t0)/(t1-t0)))
	a2 := add(vScale(p1, (t2-u)/(t2-t1)), vScale(p2, (u-t1)/(t2-t1)))
	a3 := add(vScale(p2, (t3-u)/(t3-t2)), vScale(p3, (u-t2)/(t3-t2)))
	b1 := add(vScale(a1, (t2-u)/(t2-t0)), vScale(a2, (u-t0)/(t2-t0)))
	b2 := add(vScale(a2, (t3-u)/(t3-t1)), vScale(a3, (u-t1)/(t3-t1)))
	return add(vScale(b1, (t2-u)/(t2-t1)), vScale(b2, (u-t1)/(t2-t1)))
}

const (
	coasterHalfWidth  = 0.55
	coasterTubeRadius = 0.06
)

// buildCoasterTrack builds two thin transparent glass tubes. They are close
// together, leave the view between them open, and carry a single white
// highlight line so the glass reads without extra structure.
func buildCoasterTrack(glass, glow *builder, path *CoasterPath) {
	poses := path.poses
	n := len(poses)
	glassCol := [3]float32{0.52, 0.84, 0.95}
	lineCol := [3]float32{0.95, 0.98, 1.00}
	const sides = 6

	for i := 0; i < n; i += 2 {
		a := poses[i]
		b := poses[(i+2)%n]
		for _, sign := range []float32{-1, 1} {
			ca := add(a.Pos, vScale(a.Right, sign*coasterHalfWidth))
			cb := add(b.Pos, vScale(b.Right, sign*coasterHalfWidth))
			for k := 0; k < sides; k++ {
				a0 := 2 * math.Pi * float64(k) / sides
				a1 := 2 * math.Pi * float64(k+1) / sides
				p0 := tubePoint(ca, a.Up, a.Right, a0)
				p1 := tubePoint(ca, a.Up, a.Right, a1)
				q0 := tubePoint(cb, b.Up, b.Right, a0)
				q1 := tubePoint(cb, b.Up, b.Right, a1)
				glass.quad(p0, p1, q1, q0, glassCol)
			}
			const lw = float32(0.010)
			h := vScale(a.Up, coasterTubeRadius*1.05)
			p0 := add(add(ca, h), vScale(a.Right, -lw))
			p1 := add(add(ca, h), vScale(a.Right, lw))
			q0 := add(add(cb, vScale(b.Up, coasterTubeRadius*1.05)), vScale(b.Right, -lw))
			q1 := add(add(cb, vScale(b.Up, coasterTubeRadius*1.05)), vScale(b.Right, lw))
			glow.quad(p0, p1, q1, q0, lineCol)
		}
	}
}

// tubePoint is one vertex on a circular tube cross-section.
func tubePoint(center, up, right [3]float32, angle float64) [3]float32 {
	off := add(vScale(up, float32(math.Cos(angle))), vScale(right, float32(math.Sin(angle))))
	return add(center, vScale(off, coasterTubeRadius))
}

// CoasterParts builds the two glass tubes and their white highlight lines.
// The plaza paving itself is extended through the south gate in plaza.go; there
// is no station or separate stone pad.
func CoasterParts() (glass, glow Part, platforms []Platform) {
	var g, e builder
	buildCoasterTrack(&g, &e, Coaster())
	glassPart := g.mesh([4]float32{1, 1, 1, 0.34}, 0.08, false)
	glassPart.Transparent = true
	glassPart.Coaster = true
	glassPart.FogNear, glassPart.FogFar = 120, 380
	glowPart := e.mesh([4]float32{1, 1, 1, 1}, 1.8, false)
	glowPart.Coaster = true
	glowPart.FogNear, glowPart.FogFar = 120, 380
	platforms = append(platforms, Platform{
		Center: [2]float32{0, 7.5},
		Half:   [2]float32{2.3, 2.7},
		Top:    0,
	})
	return glassPart, glowPart, platforms
}

// CoasterCar is one transparent glass slab the player stands on. It is
// deliberately minimal: no seats, wheels or frame.
func CoasterCar() Part {
	var m builder
	col := [3]float32{0.55, 0.85, 0.95}
	m.box([3]float32{0, 0.05, 0}, [3]float32{1.25, 0.10, 2.4}, 0, col)
	return m.mesh([4]float32{1, 1, 1, 1}, 0.05, false)
}

func vSub(a, b [3]float32) [3]float32 { return [3]float32{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func vScale(a [3]float32, s float32) [3]float32 {
	return [3]float32{a[0] * s, a[1] * s, a[2] * s}
}
func vDot(a, b [3]float32) float32 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func vCross(a, b [3]float32) [3]float32 {
	return [3]float32{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func vLen2(a [3]float32) float32 { return vDot(a, a) }
func vLen(a [3]float32) float32  { return float32(math.Sqrt(float64(vLen2(a)))) }
func vNorm(a [3]float32) [3]float32 {
	l := vLen(a)
	if l < 1e-6 {
		return [3]float32{0, 1, 0}
	}
	return vScale(a, 1/l)
}

func wrapPi(a float32) float32 {
	for a > math.Pi {
		a -= 2 * math.Pi
	}
	for a < -math.Pi {
		a += 2 * math.Pi
	}
	return a
}

func clampf(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
