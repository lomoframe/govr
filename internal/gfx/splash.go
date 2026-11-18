package gfx

import (
	"math"
	"math/rand"

	"github.com/go-gl/mathgl/mgl32"

	"govr/internal/gl"
)

// Splash is the water spray thrown up by a vehicle crossing the lake: a burst
// of camera-facing droplets plus an expanding soft disc on the water plane.
// Droplets use the same additive billboard shader as the fireworks.
type Splash struct {
	prog     gl.Program
	viewProj int32
	vao, vbo uint32
	drops    []splashDrop
	discs    []splashDisc
	data     []float32
	rng      *rand.Rand
}

type splashDrop struct {
	pos, vel mgl32.Vec3
	age      float32
	life     float32
	size     float32
}

type splashDisc struct {
	center mgl32.Vec3
	age    float32
	life   float32
	radius float32
}

const maxSplashDrops = 900

// NewSplash builds the particle program. A current GL context is required.
func NewSplash() (*Splash, error) {
	s := &Splash{rng: rand.New(rand.NewSource(31))}
	var err error
	if s.prog, err = gl.NewProgram(fireworkVertexShader, fireworkFragmentShader); err != nil {
		return nil, err
	}
	s.viewProj = s.prog.Loc("uViewProj")

	s.vao = gl.GenVAO()
	s.vbo = gl.GenBuffer()
	gl.BindVAO(s.vao)
	gl.BindBuffer(gl.ArrayBuffer, s.vbo)
	const stride = 9 * 4
	gl.EnableAttrib(0)
	gl.AttribPtr(0, 3, gl.Float, false, stride, 0)
	gl.EnableAttrib(1)
	gl.AttribPtr(1, 4, gl.Float, false, stride, 12)
	gl.EnableAttrib(2)
	gl.AttribPtr(2, 2, gl.Float, false, stride, 28)
	gl.BindVAO(0)
	return s, nil
}

// Emit throws one splash at center (the water plane) with intensity roughly
// 0.2 for a gentle wake and 1.5 for a crash into the lake. radius widens the
// spray footprint.
func (s *Splash) Emit(center mgl32.Vec3, intensity, radius float32) {
	intensity = clampf(intensity, 0.1, 1.8)
	if radius <= 0 {
		radius = 0.6
	}
	s.discs = append(s.discs, splashDisc{
		center: center,
		life:   0.55 + 0.25*intensity,
		radius: radius * (0.7 + 0.5*intensity),
	})
	n := int(9 + 22*intensity)
	for i := 0; i < n; i++ {
		ang := s.rng.Float32() * 2 * math.Pi
		out := radius * (0.3 + 0.9*s.rng.Float32())
		pos := center.Add(mgl32.Vec3{
			float32(math.Cos(float64(ang))) * out,
			0.05,
			float32(math.Sin(float64(ang))) * out,
		})
		spread := (0.7 + 2.4*s.rng.Float32()) * (0.6 + 0.5*intensity)
		s.addDrop(splashDrop{
			pos: pos,
			vel: mgl32.Vec3{
				float32(math.Cos(float64(ang))) * spread,
				2.1 + 3.4*s.rng.Float32()*intensity,
				float32(math.Sin(float64(ang))) * spread,
			},
			life: 0.4 + 0.5*s.rng.Float32(),
			size: 0.065 + 0.065*s.rng.Float32(),
		})
	}
}

func (s *Splash) addDrop(d splashDrop) {
	if len(s.drops) >= maxSplashDrops {
		return
	}
	s.drops = append(s.drops, d)
}

// Update advances droplets and expanding discs by dt seconds.
func (s *Splash) Update(dt float32) {
	if dt > 0.05 {
		dt = 0.05
	}
	out := s.drops[:0]
	for _, d := range s.drops {
		d.age += dt
		if d.age >= d.life {
			continue
		}
		d.vel[1] -= 9.2 * dt
		d.vel = d.vel.Mul(1 - 1.4*dt)
		d.pos = d.pos.Add(d.vel.Mul(dt))
		out = append(out, d)
	}
	s.drops = out

	discs := s.discs[:0]
	for _, d := range s.discs {
		d.age += dt
		if d.age >= d.life {
			continue
		}
		discs = append(discs, d)
	}
	s.discs = discs
}

// Draw renders the spray as additive billboards: round droplets from the
// camera's point of view and flat discs lying on the water.
func (s *Splash) Draw(view, proj mgl32.Mat4) {
	if len(s.drops) == 0 && len(s.discs) == 0 {
		return
	}
	right := mgl32.Vec3{view[0], view[4], view[8]}
	up := mgl32.Vec3{view[1], view[5], view[9]}
	water := mgl32.Vec3{0.82, 0.92, 1.0}

	s.data = s.data[:0]
	for _, d := range s.discs {
		t := 1 - d.age/d.life
		if t <= 0 {
			continue
		}
		grow := d.radius * (1 + 2.6*(d.age/d.life))
		// A flat square on the water plane reads as an expanding foam ring.
		corners := [4]mgl32.Vec3{
			d.center.Add(mgl32.Vec3{-grow, 0.02, -grow}),
			d.center.Add(mgl32.Vec3{grow, 0.02, -grow}),
			d.center.Add(mgl32.Vec3{grow, 0.02, grow}),
			d.center.Add(mgl32.Vec3{-grow, 0.02, grow}),
		}
		uvs := [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
		for _, i := range [6]int{0, 1, 2, 0, 2, 3} {
			c := corners[i]
			s.data = append(s.data,
				c[0], c[1], c[2],
				water[0], water[1], water[2], t*t*0.5,
				uvs[i][0], uvs[i][1],
			)
		}
	}
	for _, d := range s.drops {
		t := 1 - d.age/d.life
		if t <= 0 {
			continue
		}
		alpha := t * t
		// A white-blue droplet with a faint halo so it shows against the dark
		// water and against the bright sky alike.
		s.appendCamQuad(d.pos, right, up, d.size*(0.8+0.4*t)*3.0, water, alpha*0.14)
		s.appendCamQuad(d.pos, right, up, d.size*(0.8+0.4*t), mgl32.Vec3{1, 1, 1}, alpha)
	}
	if len(s.data) == 0 {
		return
	}

	gl.UseProgram(uint32(s.prog))
	s.prog.Mat4(s.viewProj, proj.Mul4(view))
	gl.BindVAO(s.vao)
	gl.BindBuffer(gl.ArrayBuffer, s.vbo)
	gl.BufferData(gl.ArrayBuffer, floatBytes(s.data), gl.DynamicDraw)

	gl.Enable(gl.Blend)
	gl.BlendFunc(gl.One, gl.One)
	gl.DepthMask(false)
	gl.Disable(gl.CullFace)
	gl.DrawArrays(gl.Triangles, 0, int32(len(s.data)/9))
	gl.Enable(gl.CullFace)
	gl.DepthMask(true)
	gl.Disable(gl.Blend)
	gl.BindVAO(0)
}

func (s *Splash) appendCamQuad(p, right, up mgl32.Vec3, size float32, color mgl32.Vec3, alpha float32) {
	r := right.Mul(size)
	u := up.Mul(size)
	corners := [4]struct {
		off mgl32.Vec3
		uv  [2]float32
	}{
		{r.Mul(-1).Sub(u), [2]float32{-1, -1}},
		{r.Sub(u), [2]float32{1, -1}},
		{r.Add(u), [2]float32{1, 1}},
		{r.Mul(-1).Add(u), [2]float32{-1, 1}},
	}
	for _, i := range [6]int{0, 1, 2, 0, 2, 3} {
		c := corners[i]
		pos := p.Add(c.off)
		s.data = append(s.data,
			pos[0], pos[1], pos[2],
			color[0], color[1], color[2], alpha,
			c.uv[0], c.uv[1],
		)
	}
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
