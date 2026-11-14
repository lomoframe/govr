// Package gfx renders the human model and the ground plane with raw OpenGL.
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
)

// Renderer owns the GPU resources for one model plus the ground plane.
const maxJoints = 64

type Renderer struct {
	modelProg gl.Program
	floorProg gl.Program

	modelLoc struct {
		model, viewProj, joints, camPos, texture, baseColor, hasTexture int32
	}
	floorLoc struct {
		viewProj, camPos, bg int32
	}

	prims      []primGPU
	paletteBuf []float32
	floorVAO   uint32
	floorVBO   uint32
	texture    uint32
	baseColor  [4]float32
	textured   bool
	primitiveN int
}

type primGPU struct {
	vao, vbo, ibo uint32
	count         int32
}

// New uploads the model and compiles the shaders. A current GL context is required.
func New(m *model.Model, tex image.Image) (*Renderer, error) {
	r := &Renderer{baseColor: m.BaseColor}
	var err error

	r.modelProg, err = gl.NewProgram(modelVertexShader, modelFragmentShader)
	if err != nil {
		return nil, fmt.Errorf("model shader: %w", err)
	}
	r.floorProg, err = gl.NewProgram(floorVertexShader, floorFragmentShader)
	if err != nil {
		return nil, fmt.Errorf("floor shader: %w", err)
	}

	r.modelLoc.model = r.modelProg.Loc("uModel")
	r.modelLoc.viewProj = r.modelProg.Loc("uViewProj")
	r.modelLoc.joints = r.modelProg.Loc("uJoints")
	r.modelLoc.camPos = r.modelProg.Loc("uCamPos")
	r.modelLoc.texture = r.modelProg.Loc("uTexture")
	r.modelLoc.baseColor = r.modelProg.Loc("uBaseColor")
	r.modelLoc.hasTexture = r.modelProg.Loc("uHasTexture")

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

// Draw renders the ground and the model for one eye. palette holds one matrix
// per joint; an empty palette disables skinning.
func (r *Renderer) Draw(view, proj, placement mgl32.Mat4, palette []mgl32.Mat4, camPos mgl32.Vec3, bg [3]float32) {
	viewProj := proj.Mul4(view)

	gl.ClearColor(bg[0], bg[1], bg[2], 1)
	gl.Clear(gl.ColorBufferBit | gl.DepthBufferBit)
	gl.Enable(gl.DepthTest)
	gl.DepthFunc(gl.Lequal)
	gl.Enable(gl.CullFace)
	gl.CullFaceMode(gl.Back)
	gl.FrontFace(gl.CCW)

	gl.UseProgram(uint32(r.floorProg))
	gl.BindVAO(r.floorVAO)
	r.floorProg.Mat4(r.floorLoc.viewProj, viewProj)
	r.floorProg.Vec3(r.floorLoc.camPos, camPos[0], camPos[1], camPos[2])
	r.floorProg.Vec3(r.floorLoc.bg, bg[0], bg[1], bg[2])
	gl.DrawArrays(gl.Triangles, 0, 6)

	gl.UseProgram(uint32(r.modelProg))
	r.modelProg.Mat4(r.modelLoc.model, placement)
	r.modelProg.Mat4(r.modelLoc.viewProj, viewProj)
	r.modelProg.Mat4Array(r.modelLoc.joints, r.jointBuffer(palette))
	r.modelProg.Vec3(r.modelLoc.camPos, camPos[0], camPos[1], camPos[2])
	r.modelProg.Vec4(r.modelLoc.baseColor, r.baseColor[0], r.baseColor[1], r.baseColor[2], r.baseColor[3])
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

out vec4 fragColor;

void main() {
    vec3 N = normalize(vNormal);
    if (!gl_FrontFacing) {
        N = -N;
    }
    vec3 V = normalize(uCamPos - vWorld);

    vec3 keyDir = normalize(vec3(0.45, 0.85, 0.35));
    vec3 fillDir = normalize(vec3(-0.75, 0.2, -0.55));
    float key = max(dot(N, keyDir), 0.0);
    float fill = max(dot(N, fillDir), 0.0);

    vec3 base = uBaseColor.rgb;
    if (uHasTexture == 1) {
        base *= texture(uTexture, vec2(vUV.x, 1.0 - vUV.y)).rgb;
    }

    float rim = pow(1.0 - clamp(dot(N, V), 0.0, 1.0), 3.0);
    vec3 color = base * (0.20 + 0.80 * key + 0.25 * fill);
    color += rim * vec3(0.14, 0.26, 0.48);
    fragColor = vec4(color, 1.0);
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
