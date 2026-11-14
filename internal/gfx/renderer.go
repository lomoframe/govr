// Package gfx renders the human model and an optional procedural backdrop
// with raw OpenGL.
package gfx

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"unsafe"

	"github.com/go-gl/mathgl/mgl32"

	"govr/internal/gl"
	"govr/internal/model"
	"govr/internal/scene"
)

const maxJoints = 64

// Renderer owns the GPU resources for one skinned model plus the scene.
type Renderer struct {
	modelProg  gl.Program
	staticProg gl.Program
	unlitProg  gl.Program
	floorProg  gl.Program

	modelLoc struct {
		model, viewProj, joints, camPos, texture, baseColor, hasTexture int32
		sunDir, sunColor, ambient, fogColor, fogNear, fogFar            int32
	}
	staticLoc struct {
		model, viewProj, tint, emissive   int32
		sunDir, sunColor, ambient         int32
		fogColor, fogNear, fogFar, camPos int32
	}
	unlitLoc struct {
		model, viewProj int32
	}
	floorLoc struct {
		viewProj, camPos, bg int32
	}

	prims      []primGPU
	paletteBuf []float32
	parts      []staticPart
	hasScene   bool

	sunDir, sunColor, ambient, fogColor mgl32.Vec3
	fogNear, fogFar                     float32

	floorVAO uint32
	floorVBO uint32
	marker   staticPart

	texture   uint32
	baseColor [4]float32
	textured  bool
}

type primGPU struct {
	vao, vbo, ibo uint32
	count         int32
}

type staticPart struct {
	vao, vbo, ibo uint32
	count         int32
	tint          [4]float32
	emissive      float32
	unlit         bool
}

// New uploads the model and scene, and compiles the shaders. A current GL
// context is required. A nil scene falls back to the neutral grid backdrop.
func New(m *model.Model, tex image.Image, sc *scene.Scene) (*Renderer, error) {
	r := &Renderer{
		baseColor: m.BaseColor,
		sunDir:    mgl32.Vec3{0.35, 0.70, 0.60}.Normalize(),
		sunColor:  mgl32.Vec3{1.0, 0.94, 0.82},
		ambient:   mgl32.Vec3{0.32, 0.35, 0.42},
		fogColor:  mgl32.Vec3{0.04, 0.05, 0.06},
		fogNear:   60,
		fogFar:    140,
	}
	var err error

	if r.modelProg, err = gl.NewProgram(modelVertexShader, modelFragmentShader); err != nil {
		return nil, fmt.Errorf("model shader: %w", err)
	}
	if r.staticProg, err = gl.NewProgram(staticVertexShader, staticFragmentShader); err != nil {
		return nil, fmt.Errorf("scene shader: %w", err)
	}
	if r.unlitProg, err = gl.NewProgram(unlitVertexShader, unlitFragmentShader); err != nil {
		return nil, fmt.Errorf("sky shader: %w", err)
	}
	if r.floorProg, err = gl.NewProgram(floorVertexShader, floorFragmentShader); err != nil {
		return nil, fmt.Errorf("floor shader: %w", err)
	}

	r.modelLoc.model = r.modelProg.Loc("uModel")
	r.modelLoc.viewProj = r.modelProg.Loc("uViewProj")
	r.modelLoc.joints = r.modelProg.Loc("uJoints")
	r.modelLoc.camPos = r.modelProg.Loc("uCamPos")
	r.modelLoc.texture = r.modelProg.Loc("uTexture")
	r.modelLoc.baseColor = r.modelProg.Loc("uBaseColor")
	r.modelLoc.hasTexture = r.modelProg.Loc("uHasTexture")
	r.modelLoc.sunDir = r.modelProg.Loc("uSunDir")
	r.modelLoc.sunColor = r.modelProg.Loc("uSunColor")
	r.modelLoc.ambient = r.modelProg.Loc("uAmbient")
	r.modelLoc.fogColor = r.modelProg.Loc("uFogColor")
	r.modelLoc.fogNear = r.modelProg.Loc("uFogNear")
	r.modelLoc.fogFar = r.modelProg.Loc("uFogFar")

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

	r.floorLoc.viewProj = r.floorProg.Loc("uViewProj")
	r.floorLoc.camPos = r.floorProg.Loc("uCamPos")
	r.floorLoc.bg = r.floorProg.Loc("uBg")

	if len(m.Skin.Joints) > maxJoints {
		return nil, fmt.Errorf("skeleton has %d joints, shader supports %d", len(m.Skin.Joints), maxJoints)
	}
	r.paletteBuf = make([]float32, 16*maxJoints)

	for _, p := range m.Primitives {
		gpu, err := uploadPrimitive(p)
		if err != nil {
			return nil, err
		}
		r.prims = append(r.prims, gpu)
	}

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
			r.parts = append(r.parts, gpu)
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

	if tex != nil {
		r.texture = uploadTexture(tex)
		r.textured = true
	}

	return r, nil
}

func uploadPrimitive(p model.Primitive) (primGPU, error) {
	if len(p.Indices) == 0 || len(p.Vertices) == 0 {
		return primGPU{}, fmt.Errorf("empty primitive")
	}
	gpu := primGPU{
		vao:   gl.GenVAO(),
		vbo:   gl.GenBuffer(),
		ibo:   gl.GenBuffer(),
		count: int32(len(p.Indices)),
	}

	gl.BindVAO(gpu.vao)
	gl.BindBuffer(gl.ArrayBuffer, gpu.vbo)
	gl.BufferData(gl.ArrayBuffer, vertexBytes(p.Vertices), gl.StaticDraw)
	gl.BindBuffer(gl.ElementArrayBuffer, gpu.ibo)
	gl.BufferData(gl.ElementArrayBuffer, uint32Bytes(p.Indices), gl.StaticDraw)

	stride := int32(model.VertexStride)
	gl.EnableAttrib(0)
	gl.AttribPtr(0, 3, gl.Float, false, stride, 0)
	gl.EnableAttrib(1)
	gl.AttribPtr(1, 3, gl.Float, false, stride, 12)
	gl.EnableAttrib(2)
	gl.AttribPtr(2, 2, gl.Float, false, stride, 24)
	gl.EnableAttrib(3)
	gl.AttribIntPtr(3, 4, gl.UnsignedShort, stride, 32)
	gl.EnableAttrib(4)
	gl.AttribPtr(4, 4, gl.Float, false, stride, 40)
	gl.BindVAO(0)

	return gpu, nil
}

func uploadStatic(part scene.Part) (staticPart, error) {
	if len(part.Vertices) == 0 || len(part.Indices) == 0 {
		return staticPart{}, fmt.Errorf("empty part")
	}
	gpu := staticPart{
		vao:      gl.GenVAO(),
		vbo:      gl.GenBuffer(),
		ibo:      gl.GenBuffer(),
		count:    int32(len(part.Indices)),
		tint:     part.Tint,
		emissive: part.Emissive,
		unlit:    part.Unlit,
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

func uploadTexture(img image.Image) uint32 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	pixels := make([]byte, w*h*4)
	i := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			pixels[i+0] = c.R
			pixels[i+1] = c.G
			pixels[i+2] = c.B
			pixels[i+3] = c.A
			i += 4
		}
	}

	tex := gl.GenTexture()
	gl.BindTexture(gl.Texture2D, tex)
	gl.PixelStore(gl.UnpackAlignment, 1)
	gl.TexImage2D(gl.Texture2D, int32(gl.RGBA8), int32(w), int32(h), gl.RGBA, gl.UnsignedByte,
		unsafe.Pointer(&pixels[0]))
	gl.TexParamI(gl.Texture2D, gl.TextureMinFilter, int32(gl.Linear))
	gl.TexParamI(gl.Texture2D, gl.TextureMagFilter, int32(gl.Linear))
	gl.TexParamI(gl.Texture2D, gl.TextureWrapS, int32(gl.Repeat))
	gl.TexParamI(gl.Texture2D, gl.TextureWrapT, int32(gl.Repeat))
	gl.BindTexture(gl.Texture2D, 0)
	return tex
}

func vertexBytes(verts []model.Vertex) []byte {
	if len(verts) == 0 {
		return nil
	}
	size := int(unsafe.Sizeof(verts[0]))
	return unsafe.Slice((*byte)(unsafe.Pointer(&verts[0])), size*len(verts))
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

// jointBuffer flattens the palette into a reusable float buffer.
func (r *Renderer) jointBuffer(palette []mgl32.Mat4) []float32 {
	if len(palette) == 0 {
		ident := mgl32.Ident4()
		return ident[:]
	}
	n := len(palette) * 16
	if n > len(r.paletteBuf) {
		n = len(r.paletteBuf)
	}
	flatten := r.paletteBuf[:n]
	for i, m := range palette {
		if i*16+16 > n {
			break
		}
		copy(flatten[i*16:], m[:])
	}
	return flatten
}

// Draw renders the background, the scene and the model for one eye.
func (r *Renderer) Draw(view, proj, placement mgl32.Mat4, palette []mgl32.Mat4, camPos mgl32.Vec3, bg [3]float32) {
	viewProj := proj.Mul4(view)

	gl.ClearColor(bg[0], bg[1], bg[2], 1)
	gl.Clear(gl.ColorBufferBit | gl.DepthBufferBit)
	gl.Enable(gl.DepthTest)
	gl.DepthFunc(gl.Lequal)
	gl.Enable(gl.CullFace)
	gl.CullFaceMode(gl.Back)
	gl.FrontFace(gl.CCW)

	if r.hasScene {
		r.drawSky(viewProj)
		r.drawScene(viewProj, camPos)
	} else {
		gl.UseProgram(uint32(r.floorProg))
		gl.BindVAO(r.floorVAO)
		r.floorProg.Mat4(r.floorLoc.viewProj, viewProj)
		r.floorProg.Vec3(r.floorLoc.camPos, camPos[0], camPos[1], camPos[2])
		r.floorProg.Vec3(r.floorLoc.bg, bg[0], bg[1], bg[2])
		gl.DrawArrays(gl.Triangles, 0, 6)
	}

	gl.UseProgram(uint32(r.modelProg))
	r.modelProg.Mat4(r.modelLoc.model, placement)
	r.modelProg.Mat4(r.modelLoc.viewProj, viewProj)
	r.modelProg.Mat4Array(r.modelLoc.joints, r.jointBuffer(palette))
	r.modelProg.Vec3(r.modelLoc.camPos, camPos[0], camPos[1], camPos[2])
	r.modelProg.Vec4(r.modelLoc.baseColor, r.baseColor[0], r.baseColor[1], r.baseColor[2], r.baseColor[3])
	r.modelProg.Vec3(r.modelLoc.sunDir, r.sunDir[0], r.sunDir[1], r.sunDir[2])
	r.modelProg.Vec3(r.modelLoc.sunColor, r.sunColor[0], r.sunColor[1], r.sunColor[2])
	r.modelProg.Vec3(r.modelLoc.ambient, r.ambient[0], r.ambient[1], r.ambient[2])
	r.modelProg.Vec3(r.modelLoc.fogColor, r.fogColor[0], r.fogColor[1], r.fogColor[2])
	r.modelProg.Float(r.modelLoc.fogNear, r.fogNear)
	r.modelProg.Float(r.modelLoc.fogFar, r.fogFar)
	if r.textured {
		gl.ActiveTexture(gl.Texture0)
		gl.BindTexture(gl.Texture2D, r.texture)
		r.modelProg.Int(r.modelLoc.texture, 0)
		r.modelProg.Int(r.modelLoc.hasTexture, 1)
	} else {
		r.modelProg.Int(r.modelLoc.hasTexture, 0)
	}

	for _, p := range r.prims {
		gl.BindVAO(p.vao)
		gl.DrawElements(gl.Triangles, p.count, gl.UnsignedInt)
	}
	gl.BindVAO(0)
}

func (r *Renderer) drawSky(viewProj mgl32.Mat4) {
	gl.Disable(gl.CullFace)
	gl.DepthMask(false)
	gl.UseProgram(uint32(r.unlitProg))
	r.unlitProg.Mat4(r.unlitLoc.viewProj, viewProj)
	r.unlitProg.Mat4(r.unlitLoc.model, mgl32.Ident4())
	for _, p := range r.parts {
		if !p.unlit {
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
		if p.unlit {
			continue
		}
		gl.BindVAO(p.vao)
		r.staticProg.Vec4(r.staticLoc.tint, p.tint[0], p.tint[1], p.tint[2], p.tint[3])
		r.staticProg.Float(r.staticLoc.emissive, p.emissive)
		gl.DrawElements(gl.Triangles, p.count, gl.UnsignedInt)
	}
	gl.BindVAO(0)
}

const modelVertexShader = `#version 410 core
layout(location = 0) in vec3 aPos;
layout(location = 1) in vec3 aNormal;
layout(location = 2) in vec2 aUV;
layout(location = 3) in uvec4 aJoints;
layout(location = 4) in vec4 aWeights;

uniform mat4 uModel;
uniform mat4 uViewProj;
uniform mat4 uJoints[64];

out vec3 vNormal;
out vec3 vWorld;
out vec2 vUV;

void main() {
    mat4 skin = aWeights.x * uJoints[aJoints.x]
              + aWeights.y * uJoints[aJoints.y]
              + aWeights.z * uJoints[aJoints.z]
              + aWeights.w * uJoints[aJoints.w];
    vec4 world = uModel * skin * vec4(aPos, 1.0);
    vWorld = world.xyz;
    vNormal = mat3(uModel) * mat3(skin) * aNormal;
    vUV = aUV;
    gl_Position = uViewProj * world;
}
`

const modelFragmentShader = `#version 410 core
in vec3 vNormal;
in vec3 vWorld;
in vec2 vUV;

uniform sampler2D uTexture;
uniform vec4 uBaseColor;
uniform int uHasTexture;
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
    if (!gl_FrontFacing) {
        N = -N;
    }
    vec3 V = normalize(uCamPos - vWorld);

    float key = max(dot(N, normalize(uSunDir)), 0.0);
    float fill = max(dot(N, normalize(vec3(-uSunDir.x, 0.35, -uSunDir.z))), 0.0);

    vec3 base = uBaseColor.rgb;
    if (uHasTexture == 1) {
        base *= texture(uTexture, vec2(vUV.x, 1.0 - vUV.y)).rgb;
    }

    float rim = pow(1.0 - clamp(dot(N, V), 0.0, 1.0), 3.0);
    vec3 color = base * (uAmbient + uSunColor * (0.95 * key + 0.22 * fill));
    color += rim * vec3(0.10, 0.16, 0.26) + uSunColor * 0.06;

    float fog = clamp((length(uCamPos - vWorld) - uFogNear) / max(uFogFar - uFogNear, 1.0), 0.0, 1.0);
    fragColor = vec4(mix(color, uFogColor, fog), 1.0);
}
`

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
    fragColor = vec4(mix(color, uFogColor, fog), 1.0);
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
