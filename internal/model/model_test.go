package model

import (
	"math"
	"testing"
	"unsafe"

	"github.com/go-gl/mathgl/mgl32"
)

const testModel = "../../assets/CesiumMan.glb"

func TestLoadCesiumMan(t *testing.T) {
	m, err := Load(testModel)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(m.Primitives) != 1 {
		t.Fatalf("primitives = %d, want 1", len(m.Primitives))
	}
	if got := len(m.Primitives[0].Vertices); got != 3273 {
		t.Errorf("vertices = %d, want 3273", got)
	}
	if m.Skin == nil || len(m.Skin.Joints) != 19 {
		t.Fatalf("skin = %+v, want 19 joints", m.Skin)
	}
	if len(m.Animations) != 1 {
		t.Fatalf("animations = %d, want 1", len(m.Animations))
	}
	if d := m.Animations[0].Duration; d < 1 || d > 10 {
		t.Errorf("animation duration = %v, want a couple of seconds", d)
	}
	if m.Texture == nil {
		t.Error("expected a base color texture")
	}
	if m.ZUp {
		t.Error("the Z_UP root node already converts CesiumMan to Y-up")
	}
	if h := m.Height(); math.Abs(float64(h)-1.5066) > 0.01 {
		t.Errorf("height = %.4f, want ~1.5066", h)
	}
}

func TestAnimationMovesJoints(t *testing.T) {
	m, err := Load(testModel)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	anim := &m.Animations[0]
	bind := m.Palette(nil, 0)
	mid := m.Palette(anim, anim.Duration*0.5)

	changed := 0
	for i := range bind {
		for k := 0; k < 16; k++ {
			if math.Abs(float64(mid[i][k]-bind[i][k])) > 1e-2 {
				changed++
				break
			}
		}
	}
	if changed == 0 {
		t.Fatal("sampling the animation produced no pose change")
	}
}

// Skinning a T-pose mesh with the animated palette must keep the character
// roughly where it was authored; a wrong matrix layout explodes it.
func TestSkinnedPoseStaysBounded(t *testing.T) {
	m, err := Load(testModel)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	anim := &m.Animations[0]
	for _, at := range []float32{0, anim.Duration * 0.25, anim.Duration * 0.5, anim.Duration * 0.75} {
		pal := m.Palette(anim, at)
		min := [3]float32{1e30, 1e30, 1e30}
		max := [3]float32{-1e30, -1e30, -1e30}
		for _, v := range m.Primitives[0].Vertices {
			skinned := mgl32.Vec3{}
			for k := 0; k < 4; k++ {
				w := v.Weights[k]
				if w == 0 {
					continue
				}
				j := int(v.Joints[k])
				if j >= len(pal) {
					t.Fatalf("vertex references joint %d, palette has %d", j, len(pal))
				}
				p := pal[j].Mul4x1(mgl32.Vec3{v.Pos[0], v.Pos[1], v.Pos[2]}.Vec4(1)).Vec3()
				skinned = skinned.Add(p.Mul(w))
			}
			for axis := 0; axis < 3; axis++ {
				if skinned[axis] < min[axis] {
					min[axis] = skinned[axis]
				}
				if skinned[axis] > max[axis] {
					max[axis] = skinned[axis]
				}
			}
		}
		for axis := 0; axis < 3; axis++ {
			if max[axis]-min[axis] > 4 {
				t.Fatalf("t=%.2f: skinned extent on axis %d is %.2f, the mesh exploded (min=%v max=%v)",
					at, axis, max[axis]-min[axis], min, max)
			}
		}
		if h := max[1] - min[1]; h < 0.5 || h > 3 {
			t.Fatalf("t=%.2f: skinned height along Y is %.2f, expected a human-sized figure", at, h)
		}
	}
}

func TestAnimationLoopsBackToStart(t *testing.T) {
	m, err := Load(testModel)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	anim := &m.Animations[0]
	start := m.Palette(anim, 0)
	end := m.Palette(anim, anim.Duration)
	for i := range start {
		for k := 0; k < 16; k++ {
			if math.Abs(float64(end[i][k]-start[i][k])) > 0.05 {
				t.Fatalf("joint %d differs between t=0 and t=duration (%f vs %f); the clip should loop cleanly",
					i, start[i][k], end[i][k])
			}
		}
	}
}

func TestVertexLayoutMatchesStride(t *testing.T) {
	if got := int(unsafe.Sizeof(Vertex{})); got != VertexStride {
		t.Fatalf("unsafe.Sizeof(Vertex) = %d, VertexStride = %d", got, VertexStride)
	}
}
