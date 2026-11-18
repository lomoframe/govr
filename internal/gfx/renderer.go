// Package gfx renders the procedural backdrop, the teleport marker and the
// fireworks with raw OpenGL.
package gfx

import (
	"fmt"
	"math"
	"unsafe"

	"github.com/go-gl/mathgl/mgl32"

	"govr/internal/gl"
	"govr/internal/scene"
)

// Renderer owns the GPU resources for the scene, the marker and the effects.
type Renderer struct {
	staticProg gl.Program
	unlitProg  gl.Program
	panoProg   gl.Program
	floorProg  gl.Program

	staticLoc struct {
		model, viewProj, tint, emissive   int32
		sunDir, sunColor, ambient         int32
		fogColor, fogNear, fogFar, camPos int32
	}
	unlitLoc struct {
		model, viewProj int32
	}
	panoLoc struct {
		model, viewProj, pano int32
	}
	floorLoc struct {
		viewProj, camPos, bg int32
	}

	parts          []staticPart
	pano           staticPart
	panoTex        uint32
	hasPano        bool
	hasScene       bool
	coasterVisible bool

	critters    []critterMesh
	critterDraw []CritterDraw

	props    []staticPart
	propDraw []PropDraw

	sunDir, sunColor, ambient, fogColor mgl32.Vec3
	fogNear, fogFar                     float32

	floorVAO uint32
	floorVBO uint32
	marker   staticPart
	neon     staticPart
}

type staticPart struct {
	vao, vbo, ibo uint32
	count         int32
	tint          [4]float32
	emissive      float32
	unlit         bool
	fogNear       float32
	fogFar        float32
	panorama      bool
	transparent   bool
	coaster       bool
}

// New uploads the scene and compiles the shaders. A current GL context is
// required. A nil scene falls back to the neutral grid backdrop.
func New(sc *scene.Scene) (*Renderer, error) {
	r := &Renderer{
		sunDir:   mgl32.Vec3{0.35, 0.70, 0.60}.Normalize(),
		sunColor: mgl32.Vec3{1.0, 0.94, 0.82},
		ambient:  mgl32.Vec3{0.32, 0.35, 0.42},
		fogColor: mgl32.Vec3{0.04, 0.05, 0.06},
		fogNear:  60,
		fogFar:   140,
	}
	var err error

	if r.staticProg, err = gl.NewProgram(staticVertexShader, staticFragmentShader); err != nil {
		return nil, fmt.Errorf("scene shader: %w", err)
	}
	if r.unlitProg, err = gl.NewProgram(unlitVertexShader, unlitFragmentShader); err != nil {
		return nil, fmt.Errorf("sky shader: %w", err)
	}
	if r.panoProg, err = gl.NewProgram(panoVertexShader, panoFragmentShader); err != nil {
		return nil, fmt.Errorf("panorama shader: %w", err)
	}
	if r.floorProg, err = gl.NewProgram(floorVertexShader, floorFragmentShader); err != nil {
		return nil, fmt.Errorf("floor shader: %w", err)
	}

	r.staticLoc.model = r.staticProg.Loc("uModel")
	r.staticLoc.viewProj = r.staticProg.Loc("uViewProj")
	r.staticLoc.tint = r.staticProg.Loc("uTint")
	r.staticLoc.emissive = r.staticProg.Loc("uEmissive")
	r.staticLoc.sunDir = r.staticProg.Loc("uSunDir")
	r.staticLoc.sunColor = r.staticProg.Loc("uSunColor")
	r.staticLoc.ambient = r.staticProg.Loc("uAmbient")
	r.staticLoc.fogColor = r.staticProg.Loc("uFogColor")
	r.staticLoc.fogNear = r.staticProg.Loc("uFogNear")
	r.staticLoc.fogFar = r.staticProg.Loc("uFogFar")
	r.staticLoc.camPos = r.staticProg.Loc("uCamPos")

	r.unlitLoc.model = r.unlitProg.Loc("uModel")
	r.unlitLoc.viewProj = r.unlitProg.Loc("uViewProj")

	r.panoLoc.model = r.panoProg.Loc("uModel")
	r.panoLoc.viewProj = r.panoProg.Loc("uViewProj")
	r.panoLoc.pano = r.panoProg.Loc("uPano")

	r.floorLoc.viewProj = r.floorProg.Loc("uViewProj")
	r.floorLoc.camPos = r.floorProg.Loc("uCamPos")
	r.floorLoc.bg = r.floorProg.Loc("uBg")

	if sc != nil {
		r.hasScene = true
		r.sunDir = mgl32.Vec3{sc.SunDir[0], sc.SunDir[1], sc.SunDir[2]}.Normalize()
		r.sunColor = mgl32.Vec3{sc.SunColor[0], sc.SunColor[1], sc.SunColor[2]}
		r.ambient = mgl32.Vec3{sc.Ambient[0], sc.Ambient[1], sc.Ambient[2]}
		r.fogColor = mgl32.Vec3{sc.FogColor[0], sc.FogColor[1], sc.FogColor[2]}
		r.fogNear = sc.FogNear
		r.fogFar = sc.FogFar
		for _, part := range sc.Parts {
			gpu, err := uploadStatic(part)
			if err != nil {
				return nil, fmt.Errorf("scene part: %w", err)
			}
			if part.Panorama {
				r.pano = gpu
			}
			r.parts = append(r.parts, gpu)
		}
		if sc.Panorama != nil {
			tex, err := uploadPanorama(sc.Panorama)
			if err != nil {
				return nil, fmt.Errorf("panorama texture: %w", err)
			}
			r.panoTex = tex
			r.hasPano = true
		}
	}

	// Counter-clockwise when seen from +Y so back-face culling keeps it.
	floor := []float32{-20, -20, -20, 20, 20, 20, -20, -20, 20, 20, 20, -20}
	r.floorVAO = gl.GenVAO()
	r.floorVBO = gl.GenBuffer()
	gl.BindVAO(r.floorVAO)
	gl.BindBuffer(gl.ArrayBuffer, r.floorVBO)
	gl.BufferData(gl.ArrayBuffer, floatBytes(floor), gl.StaticDraw)
	gl.EnableAttrib(0)
	gl.AttribPtr(0, 2, gl.Float, false, 8, 0)
	gl.BindVAO(0)

	if marker, err := uploadStatic(markerRing()); err == nil {
		r.marker = marker
	}
	if orb, err := uploadStatic(neonOrb()); err == nil {
		r.neon = orb
	}

	return r, nil
}

func uploadPanorama(p *scene.Panorama) (uint32, error) {
	if p.W <= 0 || p.H <= 0 || len(p.Pixels) < p.W*p.H*4 {
		return 0, fmt.Errorf("bad panorama %dx%d with %d bytes", p.W, p.H, len(p.Pixels))
	}
	tex := gl.GenTexture()
	gl.BindTexture(gl.Texture2D, tex)
	gl.TexImage2D(gl.Texture2D, int32(gl.RGBA8), int32(p.W), int32(p.H),
		gl.RGBA, gl.UnsignedByte, unsafe.Pointer(&p.Pixels[0]))
	gl.TexParamI(gl.Texture2D, gl.TextureMinFilter, int32(gl.Linear))
	gl.TexParamI(gl.Texture2D, gl.TextureMagFilter, int32(gl.Linear))
	// Wrap horizontally so the horizon is seamless, clamp vertically at the poles.
	gl.TexParamI(gl.Texture2D, gl.TextureWrapS, int32(gl.Repeat))
	gl.TexParamI(gl.Texture2D, gl.TextureWrapT, int32(gl.ClampToEdge))
	gl.BindTexture(gl.Texture2D, 0)
	return tex, nil
}

func uploadStatic(part scene.Part) (staticPart, error) {
	if len(part.Vertices) == 0 || len(part.Indices) == 0 {
		return staticPart{}, fmt.Errorf("empty part")
	}
	gpu := staticPart{
		vao:         gl.GenVAO(),
		vbo:         gl.GenBuffer(),
		ibo:         gl.GenBuffer(),
		count:       int32(len(part.Indices)),
		tint:        part.Tint,
		emissive:    part.Emissive,
		unlit:       part.Unlit,
		fogNear:     part.FogNear,
		fogFar:      part.FogFar,
		panorama:    part.Panorama,
		transparent: part.Transparent,
		coaster:     part.Coaster,
	}

	gl.BindVAO(gpu.vao)
	gl.BindBuffer(gl.ArrayBuffer, gpu.vbo)
	gl.BufferData(gl.ArrayBuffer, sceneVertexBytes(part.Vertices), gl.StaticDraw)
	gl.BindBuffer(gl.ElementArrayBuffer, gpu.ibo)
	gl.BufferData(gl.ElementArrayBuffer, uint32Bytes(part.Indices), gl.StaticDraw)

	const stride = 44
	gl.EnableAttrib(0)
	gl.AttribPtr(0, 3, gl.Float, false, stride, 0)
	gl.EnableAttrib(1)
	gl.AttribPtr(1, 3, gl.Float, false, stride, 12)
	gl.EnableAttrib(2)
	gl.AttribPtr(2, 2, gl.Float, false, stride, 24)
	gl.EnableAttrib(3)
	gl.AttribPtr(3, 3, gl.Float, false, stride, 32)
	gl.BindVAO(0)

	return gpu, nil
}

func sceneVertexBytes(verts []scene.Vertex) []byte {
	if len(verts) == 0 {
		return nil
	}
	size := int(unsafe.Sizeof(verts[0]))
	return unsafe.Slice((*byte)(unsafe.Pointer(&verts[0])), size*len(verts))
}

func floatBytes(f []float32) []byte {
	if len(f) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&f[0])), 4*len(f))
}

func uint32Bytes(u []uint32) []byte {
	if len(u) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), 4*len(u))
}

// markerRing builds the flat ring drawn at the teleport target.
func markerRing() scene.Part {
	const segments = 40
	const inner, outer = 0.42, 0.62
	part := scene.Part{Tint: [4]float32{1, 1, 1, 1}, Unlit: true, Emissive: 1}
	for i := 0; i < segments; i++ {
		a0 := 2 * math.Pi * float64(i) / segments
		a1 := 2 * math.Pi * float64(i+1) / segments
		pt := func(angle, radius float64, color [3]float32) scene.Vertex {
			return scene.Vertex{
				Pos:    [3]float32{float32(math.Cos(angle) * radius), 0, float32(math.Sin(angle) * radius)},
				Normal: [3]float32{0, 1, 0},
				Color:  color,
			}
		}
		in0 := pt(a0, inner, [3]float32{1.0, 0.86, 0.35})
		in1 := pt(a1, inner, [3]float32{1.0, 0.86, 0.35})
		out0 := pt(a0, outer, [3]float32{1.0, 0.62, 0.18})
		out1 := pt(a1, outer, [3]float32{1.0, 0.62, 0.18})
		base := uint32(len(part.Vertices))
		part.Vertices = append(part.Vertices, in0, in1, out1, out0)
		part.Indices = append(part.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return part
}

// DrawGoalNeon lights the four brazier tips of a goal while the player stands
// on it. emissive is the pulse amplitude; the tips sit just above the flames.
// critterMesh is one uploaded animal: a body and a head that pivots at the neck.
type critterMesh struct {
	body, head staticPart
	pivot      mgl32.Vec3
	// Optional wing pair: both wings hinge on the body axis and flap about Z.
	wingL, wingR staticPart
	wingPivot    mgl32.Vec3
	hasWings     bool
	// Optional four legs hinged at hips in body space (the horse).
	legs    [4]staticPart
	hips    [4]mgl32.Vec3
	hasLegs bool
}

// CritterDraw places one animal in the world for a frame. Head is a pitch in
// radians, positive pitching the nose down so the animal can graze.
type CritterDraw struct {
	Mesh int
	Pos  mgl32.Vec3
	Yaw  float32
	Head float32
	// Flap is the wing roll in radians for flying critters; 0 leaves the wings
	// level. Left and right wings rotate in opposite directions.
	Flap float32
	// Gait is the leg-swing phase in radians and GaitAmp its amplitude; legs
	// 0/3 swing against 1/2 so a horse trots rather than hopping.
	Gait    float32
	GaitAmp float32
}

// PropDraw places one runtime mesh in the world for a frame. Roll and Pitch are
// small sway angles in radians (the drifting hot-air balloons use them).
type PropDraw struct {
	Mesh        int
	Pos         [3]float32
	Yaw         float32
	Roll, Pitch float32
	// Matrix overrides Pos/Yaw/Roll/Pitch when MatrixSet is true. The coaster
	// car uses it so its frame stays correct through the course.
	Matrix    mgl32.Mat4
	MatrixSet bool
	// Transparent props (the glass car) are blended after the opaque props.
	Transparent bool
	Alpha       float32
	// DoubleSided draws both faces (the glider canopy is seen from below).
	DoubleSided bool
}

// AddCritter uploads an animal mesh and returns its handle.
func (r *Renderer) AddCritter(c scene.Critter) (int, error) {
	body, err := uploadStatic(c.Body)
	if err != nil {
		return 0, err
	}
	head, err := uploadStatic(c.Head)
	if err != nil {
		return 0, err
	}
	mesh := critterMesh{
		body:  body,
		head:  head,
		pivot: mgl32.Vec3{c.Pivot[0], c.Pivot[1], c.Pivot[2]},
	}
	if len(c.WingL.Vertices) > 0 && len(c.WingR.Vertices) > 0 {
		wingL, err := uploadStatic(c.WingL)
		if err != nil {
			return 0, err
		}
		wingR, err := uploadStatic(c.WingR)
		if err != nil {
			return 0, err
		}
		mesh.wingL, mesh.wingR = wingL, wingR
		mesh.wingPivot = mgl32.Vec3{c.WingPivot[0], c.WingPivot[1], c.WingPivot[2]}
		mesh.hasWings = true
	}
	legs := 0
	for i := range c.Legs {
		if len(c.Legs[i].Vertices) == 0 {
			continue
		}
		leg, err := uploadStatic(c.Legs[i])
		if err != nil {
			return 0, err
		}
		mesh.legs[i] = leg
		mesh.hips[i] = mgl32.Vec3{c.Hips[i][0], c.Hips[i][1], c.Hips[i][2]}
		legs++
	}
	mesh.hasLegs = legs == 4
	r.critters = append(r.critters, mesh)
	return len(r.critters) - 1, nil
}

// SetCritters replaces the animals drawn by the next Draw call.
func (r *Renderer) SetCritters(list []CritterDraw) { r.critterDraw = list }

// drawCritters draws every animal with the static pipeline, one model matrix per
// body and one per head. They use the valley fog so they sit in the same haze as
// the grass they stand on.
func (r *Renderer) drawCritters(viewProj mgl32.Mat4, camPos mgl32.Vec3) {
	if len(r.critterDraw) == 0 || len(r.critters) == 0 {
		return
	}
	gl.UseProgram(uint32(r.staticProg))
	r.staticProg.Mat4(r.staticLoc.viewProj, viewProj)
	r.staticProg.Vec3(r.staticLoc.sunDir, r.sunDir[0], r.sunDir[1], r.sunDir[2])
	r.staticProg.Vec3(r.staticLoc.sunColor, r.sunColor[0], r.sunColor[1], r.sunColor[2])
	r.staticProg.Vec3(r.staticLoc.ambient, r.ambient[0], r.ambient[1], r.ambient[2])
	r.staticProg.Vec3(r.staticLoc.fogColor, r.fogColor[0], r.fogColor[1], r.fogColor[2])
	r.staticProg.Float(r.staticLoc.fogNear, 120)
	r.staticProg.Float(r.staticLoc.fogFar, 380)
	r.staticProg.Vec3(r.staticLoc.camPos, camPos[0], camPos[1], camPos[2])
	r.staticProg.Vec4(r.staticLoc.tint, 1, 1, 1, 1)
	r.staticProg.Float(r.staticLoc.emissive, 0)

	for _, d := range r.critterDraw {
		if d.Mesh < 0 || d.Mesh >= len(r.critters) {
			continue
		}
		m := r.critters[d.Mesh]
		base := mgl32.Translate3D(d.Pos[0], d.Pos[1], d.Pos[2]).Mul4(mgl32.HomogRotate3DY(d.Yaw))
		r.staticProg.Mat4(r.staticLoc.model, base)
		gl.BindVAO(m.body.vao)
		gl.DrawElements(gl.Triangles, m.body.count, gl.UnsignedInt)

		if d.Head != 0 {
			headModel := base.Mul4(mgl32.Translate3D(m.pivot[0], m.pivot[1], m.pivot[2])).
				Mul4(mgl32.HomogRotate3DX(-d.Head)).
				Mul4(mgl32.Translate3D(-m.pivot[0], -m.pivot[1], -m.pivot[2]))
			r.staticProg.Mat4(r.staticLoc.model, headModel)
		}
		gl.BindVAO(m.head.vao)
		gl.DrawElements(gl.Triangles, m.head.count, gl.UnsignedInt)

		if m.hasLegs {
			// Trot: diagonal pairs move together (0 & 3 forward while 1 & 2
			// swing back).
			offs := [4]float32{0, math.Pi, math.Pi, 0}
			for i := range m.legs {
				ang := d.GaitAmp * float32(math.Sin(float64(d.Gait+offs[i])))
				hip := m.hips[i]
				// The leg mesh is authored around its own hip at the origin, so it
				// only needs translating to the hip and then swinging there.
				leg := base.Mul4(mgl32.Translate3D(hip[0], hip[1], hip[2])).
					Mul4(mgl32.HomogRotate3DX(ang))
				r.staticProg.Mat4(r.staticLoc.model, leg)
				gl.BindVAO(m.legs[i].vao)
				gl.DrawElements(gl.Triangles, m.legs[i].count, gl.UnsignedInt)
			}
			r.staticProg.Mat4(r.staticLoc.model, base)
		}

		if m.hasWings {
			flap := d.Flap
			for _, w := range []struct {
				part staticPart
				sign float32
			}{{m.wingL, 1}, {m.wingR, -1}} {
				wing := base.Mul4(mgl32.Translate3D(m.wingPivot[0], m.wingPivot[1], m.wingPivot[2])).
					Mul4(mgl32.HomogRotate3DZ(w.sign * flap)).
					Mul4(mgl32.Translate3D(-m.wingPivot[0], -m.wingPivot[1], -m.wingPivot[2]))
				r.staticProg.Mat4(r.staticLoc.model, wing)
				gl.BindVAO(w.part.vao)
				gl.DrawElements(gl.Triangles, w.part.count, gl.UnsignedInt)
			}
		}
	}

	r.staticProg.Mat4(r.staticLoc.model, mgl32.Ident4())
	r.staticProg.Float(r.staticLoc.fogNear, r.fogNear)
	r.staticProg.Float(r.staticLoc.fogFar, r.fogFar)
}

// AddProp uploads a runtime mesh (a drifting hot-air balloon) and returns its
// handle.
func (r *Renderer) AddProp(part scene.Part) (int, error) {
	gpu, err := uploadStatic(part)
	if err != nil {
		return 0, err
	}
	r.props = append(r.props, gpu)
	return len(r.props) - 1, nil
}

// SetCoasterVisible hides the track and its glass highlights until the final
// course has been cleared.
func (r *Renderer) SetCoasterVisible(v bool) { r.coasterVisible = v }

// SetProps replaces the runtime meshes drawn by the next Draw call.
func (r *Renderer) SetProps(list []PropDraw) { r.propDraw = list }

// drawProps draws the drifting props with the static pipeline and the valley
// fog, matching the grass they float over.
func (r *Renderer) drawProps(viewProj mgl32.Mat4, camPos mgl32.Vec3) {
	if len(r.propDraw) == 0 || len(r.props) == 0 {
		return
	}
	gl.UseProgram(uint32(r.staticProg))
	r.staticProg.Mat4(r.staticLoc.viewProj, viewProj)
	r.staticProg.Vec3(r.staticLoc.sunDir, r.sunDir[0], r.sunDir[1], r.sunDir[2])
	r.staticProg.Vec3(r.staticLoc.sunColor, r.sunColor[0], r.sunColor[1], r.sunColor[2])
	r.staticProg.Vec3(r.staticLoc.ambient, r.ambient[0], r.ambient[1], r.ambient[2])
	r.staticProg.Vec3(r.staticLoc.fogColor, r.fogColor[0], r.fogColor[1], r.fogColor[2])
	r.staticProg.Float(r.staticLoc.fogNear, 120)
	r.staticProg.Float(r.staticLoc.fogFar, 380)
	r.staticProg.Vec3(r.staticLoc.camPos, camPos[0], camPos[1], camPos[2])
	r.staticProg.Vec4(r.staticLoc.tint, 1, 1, 1, 1)
	r.staticProg.Float(r.staticLoc.emissive, 0)

	for _, d := range r.propDraw {
		if d.Transparent || d.Mesh < 0 || d.Mesh >= len(r.props) {
			continue
		}
		p := r.props[d.Mesh]
		model := mgl32.Translate3D(d.Pos[0], d.Pos[1], d.Pos[2]).
			Mul4(mgl32.HomogRotate3DY(d.Yaw)).
			Mul4(mgl32.HomogRotate3DZ(d.Roll)).
			Mul4(mgl32.HomogRotate3DX(d.Pitch))
		if d.MatrixSet {
			model = d.Matrix
		}
		r.staticProg.Mat4(r.staticLoc.model, model)
		if d.DoubleSided {
			gl.Disable(gl.CullFace)
		}
		gl.BindVAO(p.vao)
		gl.DrawElements(gl.Triangles, p.count, gl.UnsignedInt)
		if d.DoubleSided {
			gl.Enable(gl.CullFace)
		}
	}

	r.staticProg.Mat4(r.staticLoc.model, mgl32.Ident4())
	r.staticProg.Float(r.staticLoc.fogNear, r.fogNear)
	r.staticProg.Float(r.staticLoc.fogFar, r.fogFar)
}

// drawGlass draws the transparent glass deck after the opaque scene, before
// the runtime props. It blends and writes depth, so scenery behind the glass
// shows through once, while balloons behind it cannot bleed in later.
func (r *Renderer) drawGlass(viewProj mgl32.Mat4, camPos mgl32.Vec3) {
	any := false
	for _, p := range r.parts {
		if p.transparent {
			any = true
			break
		}
	}
	if !any {
		return
	}
	gl.Enable(gl.Blend)
	gl.BlendFunc(0x0302, 0x0303) // SRC_ALPHA, ONE_MINUS_SRC_ALPHA
	gl.DepthMask(true)
	gl.UseProgram(uint32(r.staticProg))
	r.staticProg.Mat4(r.staticLoc.viewProj, viewProj)
	r.staticProg.Mat4(r.staticLoc.model, mgl32.Ident4())
	r.staticProg.Vec3(r.staticLoc.sunDir, r.sunDir[0], r.sunDir[1], r.sunDir[2])
	r.staticProg.Vec3(r.staticLoc.sunColor, r.sunColor[0], r.sunColor[1], r.sunColor[2])
	r.staticProg.Vec3(r.staticLoc.ambient, r.ambient[0], r.ambient[1], r.ambient[2])
	r.staticProg.Vec3(r.staticLoc.fogColor, r.fogColor[0], r.fogColor[1], r.fogColor[2])
	r.staticProg.Float(r.staticLoc.fogNear, r.fogNear)
	r.staticProg.Float(r.staticLoc.fogFar, r.fogFar)
	r.staticProg.Vec3(r.staticLoc.camPos, camPos[0], camPos[1], camPos[2])
	for _, p := range r.parts {
		if !p.transparent || (p.coaster && !r.coasterVisible) {
			continue
		}
		gl.BindVAO(p.vao)
		r.staticProg.Vec4(r.staticLoc.tint, p.tint[0], p.tint[1], p.tint[2], p.tint[3])
		r.staticProg.Float(r.staticLoc.emissive, p.emissive)
		override := p.fogFar > 0
		if override {
			r.staticProg.Float(r.staticLoc.fogNear, p.fogNear)
			r.staticProg.Float(r.staticLoc.fogFar, p.fogFar)
		}
		gl.DrawElements(gl.Triangles, p.count, gl.UnsignedInt)
		if override {
			r.staticProg.Float(r.staticLoc.fogNear, r.fogNear)
			r.staticProg.Float(r.staticLoc.fogFar, r.fogFar)
		}
	}
	gl.BindVAO(0)
	gl.Disable(gl.Blend)
}

// drawGlassProps draws the transparent runtime props (the one-piece glass car)
// with alpha blending and no depth writes.
func (r *Renderer) drawGlassProps(viewProj mgl32.Mat4, camPos mgl32.Vec3) {
	any := false
	for _, d := range r.propDraw {
		if d.Transparent {
			any = true
			break
		}
	}
	if !any {
		return
	}
	gl.Enable(gl.Blend)
	gl.BlendFunc(0x0302, 0x0303)
	gl.DepthMask(false)
	gl.UseProgram(uint32(r.staticProg))
	r.staticProg.Mat4(r.staticLoc.viewProj, viewProj)
	r.staticProg.Vec3(r.staticLoc.sunDir, r.sunDir[0], r.sunDir[1], r.sunDir[2])
	r.staticProg.Vec3(r.staticLoc.sunColor, r.sunColor[0], r.sunColor[1], r.sunColor[2])
	r.staticProg.Vec3(r.staticLoc.ambient, r.ambient[0], r.ambient[1], r.ambient[2])
	r.staticProg.Vec3(r.staticLoc.fogColor, r.fogColor[0], r.fogColor[1], r.fogColor[2])
	r.staticProg.Float(r.staticLoc.fogNear, r.fogNear)
	r.staticProg.Float(r.staticLoc.fogFar, r.fogFar)
	r.staticProg.Vec3(r.staticLoc.camPos, camPos[0], camPos[1], camPos[2])
	r.staticProg.Float(r.staticLoc.emissive, 0)
	for _, d := range r.propDraw {
		if !d.Transparent || d.Mesh < 0 || d.Mesh >= len(r.props) {
			continue
		}
		model := mgl32.Translate3D(d.Pos[0], d.Pos[1], d.Pos[2]).
			Mul4(mgl32.HomogRotate3DY(d.Yaw)).
			Mul4(mgl32.HomogRotate3DZ(d.Roll)).
			Mul4(mgl32.HomogRotate3DX(d.Pitch))
		if d.MatrixSet {
			model = d.Matrix
		}
		alpha := d.Alpha
		if alpha <= 0 {
			alpha = 0.35
		}
		r.staticProg.Mat4(r.staticLoc.model, model)
		r.staticProg.Vec4(r.staticLoc.tint, 1, 1, 1, alpha)
		p := r.props[d.Mesh]
		gl.BindVAO(p.vao)
		gl.DrawElements(gl.Triangles, p.count, gl.UnsignedInt)
	}
	gl.BindVAO(0)
	gl.DepthMask(true)
	gl.Disable(gl.Blend)
}

func (r *Renderer) DrawGoalNeon(view, proj mgl32.Mat4, goal scene.Platform, camPos mgl32.Vec3, emissive float32) {
	if r.neon.count == 0 || goal.Level == 0 {
		return
	}
	viewProj := proj.Mul4(view)
	ring := (goal.Half[0] + 0.25) * 0.737

	gl.Disable(gl.CullFace)
	gl.UseProgram(uint32(r.staticProg))
	r.staticProg.Mat4(r.staticLoc.viewProj, viewProj)
	r.staticProg.Vec4(r.staticLoc.tint, 1, 1, 1, 1)
	r.staticProg.Float(r.staticLoc.emissive, emissive)
	r.staticProg.Vec3(r.staticLoc.sunDir, r.sunDir[0], r.sunDir[1], r.sunDir[2])
	r.staticProg.Vec3(r.staticLoc.sunColor, r.sunColor[0], r.sunColor[1], r.sunColor[2])
	r.staticProg.Vec3(r.staticLoc.ambient, r.ambient[0], r.ambient[1], r.ambient[2])
	r.staticProg.Vec3(r.staticLoc.fogColor, r.fogColor[0], r.fogColor[1], r.fogColor[2])
	r.staticProg.Float(r.staticLoc.fogNear, r.fogNear)
	r.staticProg.Float(r.staticLoc.fogFar, r.fogFar)
	r.staticProg.Vec3(r.staticLoc.camPos, camPos[0], camPos[1], camPos[2])
	gl.BindVAO(r.neon.vao)
	for _, deg := range []float64{45, 135, 225, 315} {
		a := deg * math.Pi / 180
		x := goal.Center[0] + float32(math.Cos(a))*ring
		z := goal.Center[1] + float32(math.Sin(a))*ring
		r.staticProg.Mat4(r.staticLoc.model, mgl32.Translate3D(x, goal.Top+1.52, z))
		gl.DrawElements(gl.Triangles, r.neon.count, gl.UnsignedInt)
	}
	gl.BindVAO(0)
	gl.Enable(gl.CullFace)
}

// neonOrb builds the small glowing ball drawn at a goal's brazier tips.
func neonOrb() scene.Part {
	const rings, segments = 4, 8
	const radius = 0.17
	color := [3]float32{0.05, 0.42, 0.55}
	part := scene.Part{Tint: [4]float32{1, 1, 1, 1}}
	vert := func(theta, phi float64) scene.Vertex {
		nx := math.Sin(theta) * math.Cos(phi)
		ny := math.Cos(theta)
		nz := math.Sin(theta) * math.Sin(phi)
		return scene.Vertex{
			Pos:    [3]float32{float32(nx * radius), float32(ny * radius), float32(nz * radius)},
			Normal: [3]float32{float32(nx), float32(ny), float32(nz)},
			Color:  color,
		}
	}
	for ri := 0; ri < rings; ri++ {
		t0 := math.Pi * float64(ri) / rings
		t1 := math.Pi * float64(ri+1) / rings
		for s := 0; s < segments; s++ {
			p0 := 2 * math.Pi * float64(s) / segments
			p1 := 2 * math.Pi * float64(s+1) / segments
			base := uint32(len(part.Vertices))
			part.Vertices = append(part.Vertices, vert(t0, p0), vert(t1, p0), vert(t1, p1), vert(t0, p1))
			part.Indices = append(part.Indices, base, base+1, base+2, base, base+2, base+3)
		}
	}
	return part
}

// DrawMarker draws the teleport target ring on the floor.
func (r *Renderer) DrawMarker(view, proj mgl32.Mat4, pos mgl32.Vec3, valid bool) {
	if !valid || r.marker.count == 0 {
		return
	}
	viewProj := proj.Mul4(view)
	gl.Disable(gl.CullFace)
	gl.UseProgram(uint32(r.unlitProg))
	r.unlitProg.Mat4(r.unlitLoc.viewProj, viewProj)
	r.unlitProg.Mat4(r.unlitLoc.model, mgl32.Translate3D(pos[0], pos[1]+0.03, pos[2]))
	gl.BindVAO(r.marker.vao)
	gl.DrawElements(gl.Triangles, r.marker.count, gl.UnsignedInt)
	gl.BindVAO(0)
	gl.Enable(gl.CullFace)
}

// Draw renders the background and the scene for one eye.
func (r *Renderer) Draw(view, proj mgl32.Mat4, camPos mgl32.Vec3, bg [3]float32) {
	viewProj := proj.Mul4(view)

	gl.ClearColor(bg[0], bg[1], bg[2], 1)
	gl.Clear(gl.ColorBufferBit | gl.DepthBufferBit)
	gl.Enable(gl.DepthTest)
	gl.DepthFunc(gl.Lequal)
	gl.Enable(gl.CullFace)
	gl.CullFaceMode(gl.Back)
	gl.FrontFace(gl.CCW)

	if r.hasScene {
		r.drawPanorama(viewProj)
		r.drawSky(viewProj)
		r.drawScene(viewProj, camPos)
		r.drawGlass(viewProj, camPos)
		r.drawCritters(viewProj, camPos)
		r.drawProps(viewProj, camPos)
		r.drawGlassProps(viewProj, camPos)
	} else {
		gl.UseProgram(uint32(r.floorProg))
		gl.BindVAO(r.floorVAO)
		r.floorProg.Mat4(r.floorLoc.viewProj, viewProj)
		r.floorProg.Vec3(r.floorLoc.camPos, camPos[0], camPos[1], camPos[2])
		r.floorProg.Vec3(r.floorLoc.bg, bg[0], bg[1], bg[2])
		gl.DrawArrays(gl.Triangles, 0, 6)
	}

}

// drawPanorama paints the horizon shell. It is the backdrop for everything, so
// it goes first, writes no depth and is unaffected by fog.
func (r *Renderer) drawPanorama(viewProj mgl32.Mat4) {
	if !r.hasPano {
		return
	}
	gl.Disable(gl.CullFace)
	gl.DepthMask(false)
	gl.UseProgram(uint32(r.panoProg))
	r.panoProg.Mat4(r.panoLoc.viewProj, viewProj)
	r.panoProg.Mat4(r.panoLoc.model, mgl32.Ident4())
	gl.ActiveTexture(gl.Texture0)
	gl.BindTexture(gl.Texture2D, r.panoTex)
	r.panoProg.Int(r.panoLoc.pano, 0)
	gl.BindVAO(r.pano.vao)
	gl.DrawElements(gl.Triangles, r.pano.count, gl.UnsignedInt)
	gl.BindTexture(gl.Texture2D, 0)
	gl.DepthMask(true)
	gl.Enable(gl.CullFace)
}

func (r *Renderer) drawSky(viewProj mgl32.Mat4) {
	gl.Disable(gl.CullFace)
	gl.DepthMask(false)
	gl.UseProgram(uint32(r.unlitProg))
	r.unlitProg.Mat4(r.unlitLoc.viewProj, viewProj)
	r.unlitProg.Mat4(r.unlitLoc.model, mgl32.Ident4())
	for _, p := range r.parts {
		if !p.unlit || p.panorama {
			continue
		}
		gl.BindVAO(p.vao)
		gl.DrawElements(gl.Triangles, p.count, gl.UnsignedInt)
	}
	gl.DepthMask(true)
	gl.Enable(gl.CullFace)
}

func (r *Renderer) drawScene(viewProj mgl32.Mat4, camPos mgl32.Vec3) {
	gl.UseProgram(uint32(r.staticProg))
	r.staticProg.Mat4(r.staticLoc.viewProj, viewProj)
	r.staticProg.Mat4(r.staticLoc.model, mgl32.Ident4())
	r.staticProg.Vec3(r.staticLoc.sunDir, r.sunDir[0], r.sunDir[1], r.sunDir[2])
	r.staticProg.Vec3(r.staticLoc.sunColor, r.sunColor[0], r.sunColor[1], r.sunColor[2])
	r.staticProg.Vec3(r.staticLoc.ambient, r.ambient[0], r.ambient[1], r.ambient[2])
	r.staticProg.Vec3(r.staticLoc.fogColor, r.fogColor[0], r.fogColor[1], r.fogColor[2])
	r.staticProg.Float(r.staticLoc.fogNear, r.fogNear)
	r.staticProg.Float(r.staticLoc.fogFar, r.fogFar)
	r.staticProg.Vec3(r.staticLoc.camPos, camPos[0], camPos[1], camPos[2])

	for _, p := range r.parts {
		if p.unlit || p.transparent || (p.coaster && !r.coasterVisible) {
			continue
		}
		gl.BindVAO(p.vao)
		r.staticProg.Vec4(r.staticLoc.tint, p.tint[0], p.tint[1], p.tint[2], p.tint[3])
		r.staticProg.Float(r.staticLoc.emissive, p.emissive)
		override := p.fogFar > 0
		if override {
			r.staticProg.Float(r.staticLoc.fogNear, p.fogNear)
			r.staticProg.Float(r.staticLoc.fogFar, p.fogFar)
		}
		gl.DrawElements(gl.Triangles, p.count, gl.UnsignedInt)
		if override {
			r.staticProg.Float(r.staticLoc.fogNear, r.fogNear)
			r.staticProg.Float(r.staticLoc.fogFar, r.fogFar)
		}
	}
	gl.BindVAO(0)
}

const staticVertexShader = `#version 410 core
layout(location = 0) in vec3 aPos;
layout(location = 1) in vec3 aNormal;
layout(location = 2) in vec2 aUV;
layout(location = 3) in vec3 aColor;

uniform mat4 uModel;
uniform mat4 uViewProj;

out vec3 vNormal;
out vec3 vWorld;
out vec3 vColor;

void main() {
    vec4 world = uModel * vec4(aPos, 1.0);
    vWorld = world.xyz;
    vNormal = mat3(uModel) * aNormal;
    vColor = aColor;
    gl_Position = uViewProj * world;
}
`

const staticFragmentShader = `#version 410 core
in vec3 vNormal;
in vec3 vWorld;
in vec3 vColor;

uniform vec4 uTint;
uniform float uEmissive;
uniform vec3 uCamPos;
uniform vec3 uSunDir;
uniform vec3 uSunColor;
uniform vec3 uAmbient;
uniform vec3 uFogColor;
uniform float uFogNear;
uniform float uFogFar;

out vec4 fragColor;

void main() {
    vec3 N = normalize(vNormal);
    vec3 L = normalize(uSunDir);
    float key = max(dot(N, L), 0.0);
    // A cheaper sky/ground bounce keeps unlit faces from going black.
    float sky = 0.5 + 0.5 * N.y;
    vec3 bounce = uAmbient * (0.55 + 0.45 * sky);

    vec3 albedo = vColor * uTint.rgb;
    vec3 color = albedo * (bounce + uSunColor * 0.9 * key) + albedo * uEmissive;

    float fog = clamp((length(uCamPos - vWorld) - uFogNear) / max(uFogFar - uFogNear, 1.0), 0.0, 1.0);
    fragColor = vec4(mix(color, uFogColor, fog), uTint.a);
}
`

const unlitVertexShader = `#version 410 core
layout(location = 0) in vec3 aPos;
layout(location = 1) in vec3 aNormal;
layout(location = 2) in vec2 aUV;
layout(location = 3) in vec3 aColor;

uniform mat4 uModel;
uniform mat4 uViewProj;

out vec3 vColor;

void main() {
    vColor = aColor;
    gl_Position = uViewProj * uModel * vec4(aPos, 1.0);
}
`

const unlitFragmentShader = `#version 410 core
in vec3 vColor;

out vec4 fragColor;

void main() {
    fragColor = vec4(vColor, 1.0);
}
`

const panoVertexShader = `#version 410 core
layout(location = 0) in vec3 aPos;
layout(location = 2) in vec2 aUV;

uniform mat4 uModel;
uniform mat4 uViewProj;

out vec2 vUV;

void main() {
    vUV = aUV;
    gl_Position = uViewProj * uModel * vec4(aPos, 1.0);
}
`

const panoFragmentShader = `#version 410 core
in vec2 vUV;

uniform sampler2D uPano;

out vec4 fragColor;

void main() {
    fragColor = vec4(texture(uPano, vUV).rgb, 1.0);
}
`

const floorVertexShader = `#version 410 core
layout(location = 0) in vec2 aXZ;

uniform mat4 uViewProj;

out vec3 vWorld;

void main() {
    vWorld = vec3(aXZ.x, 0.0, aXZ.y);
    gl_Position = uViewProj * vec4(vWorld, 1.0);
}
`

const floorFragmentShader = `#version 410 core
in vec3 vWorld;

uniform vec3 uCamPos;
uniform vec3 uBg;

out vec4 fragColor;

float gridLine(vec2 p, float spacing) {
    vec2 coord = p / spacing;
    vec2 g = abs(fract(coord - 0.5) - 0.5) / fwidth(coord);
    return 1.0 - min(min(g.x, g.y), 1.0);
}

void main() {
    vec2 p = vWorld.xz;
    float minor = gridLine(p, 0.25);
    float major = gridLine(p, 1.0);

    vec3 base = vec3(0.050, 0.060, 0.080);
    vec3 lineCol = vec3(0.16, 0.24, 0.34);
    vec3 col = mix(base, lineCol, minor * 0.25 + major * 0.65);

    float pool = exp(-length(p) / 2.2) * 0.045;
    col += vec3(0.35, 0.55, 0.9) * pool;

    float dist = length(p - uCamPos.xz);
    float fade = clamp(1.0 - dist / 13.0, 0.0, 1.0);
    fade *= fade;
    fragColor = vec4(mix(uBg, col, fade), 1.0);
}
`

// OrbitCamera is a mouse-driven orbit rig used for the desktop/mirror view.
type OrbitCamera struct {
	Target mgl32.Vec3
	Yaw    float32
	Pitch  float32
	Dist   float32
}

func (c *OrbitCamera) Eye() mgl32.Vec3 {
	cp := float32(math.Cos(float64(c.Pitch)))
	return c.Target.Add(mgl32.Vec3{
		c.Dist * cp * float32(math.Sin(float64(c.Yaw))),
		c.Dist * float32(math.Sin(float64(c.Pitch))),
		c.Dist * cp * float32(math.Cos(float64(c.Yaw))),
	})
}

func (c *OrbitCamera) View() mgl32.Mat4 {
	return mgl32.LookAtV(c.Eye(), c.Target, mgl32.Vec3{0, 1, 0})
}
