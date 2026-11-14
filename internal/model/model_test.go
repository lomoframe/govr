package model

import (
	"math"
	"testing"
	"unsafe"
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

func TestVertexLayoutMatchesStride(t *testing.T) {
	if got := int(unsafe.Sizeof(Vertex{})); got != VertexStride {
		t.Fatalf("unsafe.Sizeof(Vertex) = %d, VertexStride = %d", got, VertexStride)
	}
}
