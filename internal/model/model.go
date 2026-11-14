// Package model loads a glTF/GLB scene into GPU-ready skinned geometry.
package model

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/qmuntal/gltf"
	"github.com/qmuntal/gltf/modeler"
)

// Vertex is the interleaved layout consumed by the model shader.
type Vertex struct {
	Pos    [3]float32
	Normal [3]float32
	UV     [2]float32
}

const VertexStride = 32

// Primitive is one draw call of the model.
type Primitive struct {
	Vertices []Vertex
	Indices  []uint32
}

// Bounds is the axis-aligned bounding box in model space.
type Bounds struct {
	Min, Max [3]float32
}

// Size returns the extent of the box on each axis.
func (b Bounds) Size() [3]float32 {
	return [3]float32{b.Max[0] - b.Min[0], b.Max[1] - b.Min[1], b.Max[2] - b.Min[2]}
}

// Model is a loaded scene. Geometry is baked into scene space in its bind
// pose; placement is up to the caller.
type Model struct {
	Primitives []Primitive
	Texture    image.Image
	BaseColor  [4]float32
	Bounds     Bounds
	// ZUp reports whether the asset was authored Z-up (CesiumMan is).
	ZUp bool
}

// Height returns the height of the model along its up axis.
func (m *Model) Height() float32 {
	size := m.Bounds.Size()
	if m.ZUp {
		return size[2]
	}
	return size[1]
}

// Load parses a .glb/.gltf file into a Model.
func Load(path string) (*Model, error) {
	doc, err := gltf.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if len(doc.Meshes) == 0 {
		return nil, fmt.Errorf("%s contains no meshes", path)
	}

	world, err := nodeWorldTransforms(doc)
	if err != nil {
		return nil, err
	}

	out := &Model{BaseColor: [4]float32{1, 1, 1, 1}}

	for _, nodeIdx := range reachableNodes(doc) {
		node := doc.Nodes[nodeIdx]
		if node.Mesh == nil {
			continue
		}

		mesh := doc.Meshes[*node.Mesh]
		for _, prim := range mesh.Primitives {
			if prim.Mode != gltf.PrimitiveTriangles {
				continue
			}
			v, err := readPrimitive(doc, prim, world[nodeIdx])
			if err != nil {
				return nil, err
			}
			out.Primitives = append(out.Primitives, v)
		}

		if out.Texture == nil {
			if tex, base, err := readMaterial(doc, mesh, path); err == nil {
				out.Texture = tex
				out.BaseColor = base
			}
		}
	}

	if len(out.Primitives) == 0 {
		return nil, fmt.Errorf("%s has no triangle primitives", path)
	}

	out.Bounds = computeBounds(out.Primitives)
	size := out.Bounds.Size()
	out.ZUp = size[2] > size[1]*1.15
	return out, nil
}

// reachableNodes lists every node actually instanced by the active scene.
func reachableNodes(doc *gltf.Document) []int {
	var out []int
	seen := make([]bool, len(doc.Nodes))
	var walk func(int)
	walk = func(idx int) {
		if idx < 0 || idx >= len(doc.Nodes) || seen[idx] {
			return
		}
		seen[idx] = true
		out = append(out, idx)
		for _, child := range doc.Nodes[idx].Children {
			walk(child)
		}
	}
	for _, root := range sceneNodes(doc) {
		walk(root)
	}
	return out
}

func sceneNodes(doc *gltf.Document) []int {
	if doc.Scene != nil && *doc.Scene >= 0 && *doc.Scene < len(doc.Scenes) {
		return doc.Scenes[*doc.Scene].Nodes
	}
	all := make([]int, len(doc.Nodes))
	for i := range all {
		all[i] = i
	}
	return all
}

func nodeWorldTransforms(doc *gltf.Document) ([]mgl32.Mat4, error) {
	world := make([]mgl32.Mat4, len(doc.Nodes))
	for i := range world {
		world[i] = mgl32.Ident4()
	}
	seen := make([]bool, len(doc.Nodes))

	var walk func(idx int, parent mgl32.Mat4) error
	walk = func(idx int, parent mgl32.Mat4) error {
		if idx < 0 || idx >= len(doc.Nodes) {
			return fmt.Errorf("node index %d out of range", idx)
		}
		if seen[idx] {
			return fmt.Errorf("node %d visited twice (cycle in scene graph?)", idx)
		}
		seen[idx] = true
		world[idx] = parent.Mul4(nodeLocal(doc.Nodes[idx]))
		for _, child := range doc.Nodes[idx].Children {
			if err := walk(child, world[idx]); err != nil {
				return err
			}
		}
		return nil
	}

	for _, root := range sceneNodes(doc) {
		if err := walk(root, mgl32.Ident4()); err != nil {
			return nil, err
		}
	}
	return world, nil
}

func nodeLocal(n *gltf.Node) mgl32.Mat4 {
	if !isZeroMatrix(n.Matrix) {
		return mgl32.Mat4{
			float32(n.Matrix[0]), float32(n.Matrix[1]), float32(n.Matrix[2]), float32(n.Matrix[3]),
			float32(n.Matrix[4]), float32(n.Matrix[5]), float32(n.Matrix[6]), float32(n.Matrix[7]),
			float32(n.Matrix[8]), float32(n.Matrix[9]), float32(n.Matrix[10]), float32(n.Matrix[11]),
			float32(n.Matrix[12]), float32(n.Matrix[13]), float32(n.Matrix[14]), float32(n.Matrix[15]),
		}
	}
	t := mgl32.Translate3D(float32(n.Translation[0]), float32(n.Translation[1]), float32(n.Translation[2]))
	// glTF stores quaternions as (x, y, z, w); mgl32 wants (w, x, y, z).
	r := mgl32.Quat{W: float32(n.Rotation[3]), V: mgl32.Vec3{
		float32(n.Rotation[0]), float32(n.Rotation[1]), float32(n.Rotation[2]),
	}}.Normalize().Mat4()
	s := mgl32.Scale3D(float32(n.Scale[0]), float32(n.Scale[1]), float32(n.Scale[2]))
	return t.Mul4(r).Mul4(s)
}

func isZeroMatrix(m [16]float64) bool {
	for _, v := range m {
		if v != 0 {
			return false
		}
	}
	return true
}

func readPrimitive(doc *gltf.Document, prim *gltf.Primitive, nodeWorld mgl32.Mat4) (Primitive, error) {
	posAttr, ok := prim.Attributes[gltf.POSITION]
	if !ok {
		return Primitive{}, fmt.Errorf("primitive without POSITION")
	}
	positions, err := modeler.ReadPosition(doc, doc.Accessors[posAttr], nil)
	if err != nil {
		return Primitive{}, fmt.Errorf("read POSITION: %w", err)
	}
	count := len(positions)
	if count == 0 {
		return Primitive{}, fmt.Errorf("primitive with no vertices")
	}

	var normals [][3]float32
	if idx, ok := prim.Attributes[gltf.NORMAL]; ok {
		normals, err = modeler.ReadNormal(doc, doc.Accessors[idx], nil)
		if err != nil {
			return Primitive{}, fmt.Errorf("read NORMAL: %w", err)
		}
	}

	var uvs [][2]float32
	if idx, ok := prim.Attributes[gltf.TEXCOORD_0]; ok {
		uvs, err = modeler.ReadTextureCoord(doc, doc.Accessors[idx], nil)
		if err != nil {
			return Primitive{}, fmt.Errorf("read TEXCOORD_0: %w", err)
		}
	}

	var indices []uint32
	if prim.Indices != nil {
		indices, err = modeler.ReadIndices(doc, doc.Accessors[*prim.Indices], nil)
		if err != nil {
			return Primitive{}, fmt.Errorf("read indices: %w", err)
		}
	} else {
		indices = make([]uint32, count)
		for i := range indices {
			indices[i] = uint32(i)
		}
	}

	verts := make([]Vertex, count)
	for i := 0; i < count; i++ {
		v := &verts[i]
		p := mgl32.Vec3{positions[i][0], positions[i][1], positions[i][2]}
		p = nodeWorld.Mul4x1(p.Vec4(1)).Vec3()
		v.Pos = [3]float32{p[0], p[1], p[2]}

		if i < len(normals) {
			n := nodeWorld.Mul4x1(mgl32.Vec3{normals[i][0], normals[i][1], normals[i][2]}.Vec4(0)).Vec3()
			if l := n.Len(); l > 0 {
				n = n.Mul(1 / l)
			}
			v.Normal = [3]float32{n[0], n[1], n[2]}
		}
		if i < len(uvs) {
			v.UV = uvs[i]
		}
	}

	if len(normals) != count {
		computeNormals(verts, indices)
	}

	for _, idx := range indices {
		if int(idx) >= count {
			return Primitive{}, fmt.Errorf("index %d out of range (vertex count %d)", idx, count)
		}
	}

	return Primitive{Vertices: verts, Indices: indices}, nil
}

func computeNormals(verts []Vertex, indices []uint32) {
	acc := make([][3]float32, len(verts))
	for i := 0; i+2 < len(indices); i += 3 {
		a, b, c := indices[i], indices[i+1], indices[i+2]
		pa := mgl32.Vec3{verts[a].Pos[0], verts[a].Pos[1], verts[a].Pos[2]}
		pb := mgl32.Vec3{verts[b].Pos[0], verts[b].Pos[1], verts[b].Pos[2]}
		pc := mgl32.Vec3{verts[c].Pos[0], verts[c].Pos[1], verts[c].Pos[2]}
		n := pb.Sub(pa).Cross(pc.Sub(pa))
		for _, idx := range []uint32{a, b, c} {
			acc[idx][0] += n[0]
			acc[idx][1] += n[1]
			acc[idx][2] += n[2]
		}
	}
	for i := range verts {
		n := mgl32.Vec3{acc[i][0], acc[i][1], acc[i][2]}
		if l := n.Len(); l > 0 {
			n = n.Mul(1 / l)
		}
		verts[i].Normal = [3]float32{n[0], n[1], n[2]}
	}
}

func readMaterial(doc *gltf.Document, mesh *gltf.Mesh, modelPath string) (image.Image, [4]float32, error) {
	base := [4]float32{1, 1, 1, 1}
	if len(mesh.Primitives) == 0 || mesh.Primitives[0].Material == nil {
		return nil, base, nil
	}
	matIdx := *mesh.Primitives[0].Material
	if matIdx < 0 || matIdx >= len(doc.Materials) {
		return nil, base, nil
	}
	mat := doc.Materials[matIdx]
	if mat.PBRMetallicRoughness == nil {
		return nil, base, nil
	}
	pbr := mat.PBRMetallicRoughness
	if pbr.BaseColorFactor != nil {
		for i := 0; i < 4; i++ {
			base[i] = float32(pbr.BaseColorFactor[i])
		}
	}
	if pbr.BaseColorTexture == nil {
		return nil, base, nil
	}
	texIdx := pbr.BaseColorTexture.Index
	if texIdx < 0 || texIdx >= len(doc.Textures) {
		return nil, base, nil
	}
	src := doc.Textures[texIdx].Source
	if src == nil || *src < 0 || *src >= len(doc.Images) {
		return nil, base, nil
	}
	img := doc.Images[*src]

	var raw []byte
	switch {
	case img.BufferView != nil:
		bv := doc.BufferViews[*img.BufferView]
		data, err := modeler.ReadBufferView(doc, bv)
		if err != nil {
			return nil, base, fmt.Errorf("read texture buffer: %w", err)
		}
		raw = data
	case img.URI != "":
		data, err := os.ReadFile(filepath.Join(filepath.Dir(modelPath), img.URI))
		if err != nil {
			return nil, base, fmt.Errorf("read texture %s: %w", img.URI, err)
		}
		raw = data
	default:
		return nil, base, nil
	}

	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, base, fmt.Errorf("decode texture: %w", err)
	}
	return decoded, base, nil
}

func computeBounds(prims []Primitive) Bounds {
	b := Bounds{
		Min: [3]float32{1e30, 1e30, 1e30},
		Max: [3]float32{-1e30, -1e30, -1e30},
	}
	for _, p := range prims {
		for _, v := range p.Vertices {
			for axis := 0; axis < 3; axis++ {
				if v.Pos[axis] < b.Min[axis] {
					b.Min[axis] = v.Pos[axis]
				}
				if v.Pos[axis] > b.Max[axis] {
					b.Max[axis] = v.Pos[axis]
				}
			}
		}
	}
	return b
}
