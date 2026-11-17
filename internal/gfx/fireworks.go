package gfx

import (
	"math"
	"math/rand"

	"github.com/go-gl/mathgl/mgl32"

	"govr/internal/gl"
)

const maxSparks = 1600

type spark struct {
	pos, vel, color mgl32.Vec3
	age, life, size float32
}

type shell struct {
	pos, vel, color mgl32.Vec3
	fuse            float32
}

// Fireworks is a small CPU particle show launched from the level's goal
// platform. Sparks are drawn as camera-facing additive quads.
type Fireworks struct {
	prog     gl.Program
	viewProj int32
	vao, vbo uint32
	sparks   []spark
	shells   []shell
	data     []float32
	rng      *rand.Rand
	timer    float32
	active   bool
	origin   mgl32.Vec3
	dir      int
	// explosions counts burst events so the app can play a sound per burst.
	explosions int
}

var fireworkColors = []mgl32.Vec3{
	{1.00, 0.72, 0.28}, // gold
	{0.35, 0.75, 1.00}, // ice blue
	{1.00, 0.35, 0.45}, // red
	{0.55, 1.00, 0.50}, // green
	{0.85, 0.55, 1.00}, // violet
	{1.00, 0.95, 0.85}, // warm white
}

// NewFireworks builds the particle program. A current GL context is required.
func NewFireworks() (*Fireworks, error) {
	f := &Fireworks{
		rng: rand.New(rand.NewSource(7)),
	}
	var err error
	if f.prog, err = gl.NewProgram(fireworkVertexShader, fireworkFragmentShader); err != nil {
		return nil, err
	}
	f.viewProj = f.prog.Loc("uViewProj")

	f.vao = gl.GenVAO()
	f.vbo = gl.GenBuffer()
	gl.BindVAO(f.vao)
	gl.BindBuffer(gl.ArrayBuffer, f.vbo)
	const stride = 9 * 4
	gl.EnableAttrib(0)
	gl.AttribPtr(0, 3, gl.Float, false, stride, 0)
	gl.EnableAttrib(1)
	gl.AttribPtr(1, 4, gl.Float, false, stride, 12)
	gl.EnableAttrib(2)
	gl.AttribPtr(2, 2, gl.Float, false, stride, 28)
	gl.BindVAO(0)
	return f, nil
}

// Start arms the show around origin (usually the goal platform).
func (f *Fireworks) Start(origin mgl32.Vec3) {
	f.active = true
	f.origin = origin
	f.dir = 0
	f.timer = 0.05
}

// Update advances the particles by dt seconds. Stopping the show only stops
// new launches: shells already in the air still rise, burst and fade out, so
// the animation finishes instead of freezing mid-frame.
func (f *Fireworks) Update(dt float32) {
	if dt > 0.05 {
		dt = 0.05
	}

	if f.active {
		f.timer -= dt
		if f.timer <= 0 {
			f.timer = 0.22 + f.rng.Float32()*0.26
			f.launch()
		}
	}

	for i := 0; i < len(f.shells); i++ {
		s := &f.shells[i]
		s.pos = s.pos.Add(s.vel.Mul(dt))
		s.vel[1] -= 4.5 * dt
		s.fuse -= dt
		f.addSpark(spark{
			pos:   s.pos,
			vel:   mgl32.Vec3{f.rng.Float32() - 0.5, -0.4, f.rng.Float32() - 0.5},
			color: s.color.Mul(0.75),
			life:  0.35,
			size:  0.035,
		})
		if s.fuse <= 0 {
			f.explode(s.pos, s.color)
			f.shells = append(f.shells[:i], f.shells[i+1:]...)
			i--
		}
	}

	out := f.sparks[:0]
	for _, s := range f.sparks {
		s.age += dt
		if s.age >= s.life || s.pos[1] < -1 {
			continue
		}
		s.vel[1] -= 4.2 * dt
		s.vel = s.vel.Mul(1 - 1.1*dt)
		s.pos = s.pos.Add(s.vel.Mul(dt))
		out = append(out, s)
	}
	f.sparks = out
}

func (f *Fireworks) launch() {
	color := fireworkColors[f.rng.Intn(len(fireworkColors))]
	// Cycle through the four sides of the goal so every course gets bursts in
	// front of the player, not only in whatever direction the course happens to
	// face. Keep them outside the goal disc so the player does not have to
	// crane their neck straight up.
	dirs := [4][2]float32{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}
	d := dirs[f.dir%len(dirs)]
	f.dir++
	radius := 8 + f.rng.Float32()*5
	side := (f.rng.Float32()*2 - 1) * 4
	pos := f.origin.Add(mgl32.Vec3{
		d[0]*radius + d[1]*side,
		0,
		d[1]*radius - d[0]*side,
	})
	f.shells = append(f.shells, shell{
		pos:   pos,
		vel:   mgl32.Vec3{(f.rng.Float32()*2 - 1) * 1.2, 13 + f.rng.Float32()*5, (f.rng.Float32()*2 - 1) * 1.2},
		color: color,
		fuse:  0.4 + f.rng.Float32()*0.25,
	})
}

// Stop ends the show: no new shells launch, the sparks already in the air
// fade out on their own.
func (f *Fireworks) Stop() { f.active = false }

// Explosions reports how many bursts have happened so far.
func (f *Fireworks) Explosions() int { return f.explosions }

func (f *Fireworks) explode(center mgl32.Vec3, color mgl32.Vec3) {
	f.explosions++
	// Bright core flash.
	f.addSpark(spark{
		pos: center, vel: mgl32.Vec3{}, color: mgl32.Vec3{1, 1, 0.95},
		life: 0.2, size: 1.1,
	})
	n := 80 + f.rng.Intn(40)
	for i := 0; i < n; i++ {
		dir := f.randDir()
		speed := 3.5 + f.rng.Float32()*6.5
		c := color.Mul(0.65 + f.rng.Float32()*0.5)
		f.addSpark(spark{
			pos:   center,
			vel:   dir.Mul(speed),
			color: c,
			life:  0.9 + f.rng.Float32()*1.1,
			size:  0.07 + f.rng.Float32()*0.07,
		})
	}
}

func (f *Fireworks) addSpark(s spark) {
	if len(f.sparks) >= maxSparks {
		return
	}
	f.sparks = append(f.sparks, s)
}

// randDir returns a roughly uniform unit vector.
func (f *Fireworks) randDir() mgl32.Vec3 {
	for {
		x := f.rng.Float32()*2 - 1
		y := f.rng.Float32()*2 - 1
		z := f.rng.Float32()*2 - 1
		if l := x*x + y*y + z*z; l > 0.01 && l <= 1 {
			inv := 1 / float32(math.Sqrt(float64(l)))
			return mgl32.Vec3{x * inv, y * inv, z * inv}
		}
	}
}

// Draw renders the sparks as additive billboards. The view matrix supplies the
// camera right/up axes so no geometry shader is needed.
func (f *Fireworks) Draw(view, proj mgl32.Mat4) {
	if len(f.sparks) == 0 {
		return
	}
	right := mgl32.Vec3{view[0], view[4], view[8]}
	up := mgl32.Vec3{view[1], view[5], view[9]}

	f.data = f.data[:0]
	for _, s := range f.sparks {
		t := 1 - s.age/s.life
		if t <= 0 {
			continue
		}
		alpha := t * t
		size := s.size * (0.7 + 0.3*t)
		// Wide, faint halo plus a small white-hot core reads as a glowing
		// ember even against the bright daytime sky.
		f.appendQuad(s.pos, right, up, size*3.2, s.color, alpha*0.16)
		core := s.color.Mul(0.5).Add(mgl32.Vec3{0.5, 0.5, 0.5})
		f.appendQuad(s.pos, right, up, size, core, alpha)
	}
	if len(f.data) == 0 {
		return
	}

	gl.UseProgram(uint32(f.prog))
	f.prog.Mat4(f.viewProj, proj.Mul4(view))
	gl.BindVAO(f.vao)
	gl.BindBuffer(gl.ArrayBuffer, f.vbo)
	gl.BufferData(gl.ArrayBuffer, floatBytes(f.data), gl.DynamicDraw)

	gl.Enable(gl.Blend)
	gl.BlendFunc(gl.One, gl.One)
	gl.DepthMask(false)
	gl.Disable(gl.CullFace)
	gl.DrawArrays(gl.Triangles, 0, int32(len(f.data)/9))
	gl.Enable(gl.CullFace)
	gl.DepthMask(true)
	gl.Disable(gl.Blend)
	gl.BindVAO(0)
}

// appendQuad emits one camera-facing square for a spark.
func (f *Fireworks) appendQuad(p, right, up mgl32.Vec3, size float32, color mgl32.Vec3, alpha float32) {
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
		f.data = append(f.data,
			pos[0], pos[1], pos[2],
			color[0], color[1], color[2], alpha,
			c.uv[0], c.uv[1],
		)
	}
}

const fireworkVertexShader = `#version 410 core
layout(location = 0) in vec3 aPos;
layout(location = 1) in vec4 aColor;
layout(location = 2) in vec2 aUV;

uniform mat4 uViewProj;

out vec4 vColor;
out vec2 vUV;

void main() {
    vColor = aColor;
    vUV = aUV;
    gl_Position = uViewProj * vec4(aPos, 1.0);
}
`

const fireworkFragmentShader = `#version 410 core
in vec4 vColor;
in vec2 vUV;

out vec4 fragColor;

void main() {
    float falloff = smoothstep(1.0, 0.0, length(vUV));
    fragColor = vec4(vColor.rgb * vColor.a * falloff, 1.0);
}
`
