// Package model loads a glTF/GLB scene into GPU-ready skinned geometry,
// together with its skeleton and animation tracks.
package model

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"sort"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/qmuntal/gltf"
	"github.com/qmuntal/gltf/modeler"
)

// Vertex is the interleaved layout consumed by the skinned shader.
type Vertex struct {
	Pos     [3]float32
	Normal  [3]float32
	UV      [2]float32
	Joints  [4]uint16
	Weights [4]float32
}

const VertexStride = 56

// Primitive is one draw call of the model. Vertices are in mesh space when the
// mesh is skinned, otherwise already in scene space.
type Primitive struct {
	Vertices []Vertex
	Indices  []uint32
}

// Bounds is the axis-aligned bounding box in scene space.
type Bounds struct {
	Min, Max [3]float32
}

// Size returns the extent of the box on each axis.
func (b Bounds) Size() [3]float32 {
	return [3]float32{b.Max[0] - b.Min[0], b.Max[1] - b.Min[1], b.Max[2] - b.Min[2]}
}

// Skin is the skeleton: the joint nodes and their inverse bind matrices.
type Skin struct {
	Joints []int
	IBM    []mgl32.Mat4
}

// VecTrack is a keyframed vec3 channel.
type VecTrack struct {
	Times  []float32
	Values []mgl32.Vec3
	Step   bool
}

// QuatTrack is a keyframed rotation channel.
type QuatTrack struct {
	Times  []float32
	Values []mgl32.Quat
	Step   bool
}

// Track holds the animated channels of one node.
type Track struct {
	Translation *VecTrack
	Rotation    *QuatTrack
	Scale       *VecTrack
}

// Animation is one glTF animation clip.
type Animation struct {
	Name     string
	Duration float32
	Tracks   map[int]*Track
}

type nodeState struct {
	parent int
	matrix mgl32.Mat4
	hasMat bool
	t, s   mgl32.Vec3
	r      mgl32.Quat
}

// Model is a loaded scene: geometry, skeleton, animation clips and material.
type Model struct {
	Primitives []Primitive
	Skin       *Skin
	Animations []Animation
	Texture    image.Image
	BaseColor  [4]float32
	Bounds     Bounds
	// ZUp reports whether the scene is authored Z-up (measured after the node
	// hierarchy has been applied).
	ZUp bool
	// MeshWorld is the world transform of the skinned mesh node. With the bind
	// pose active the joint palette reproduces exactly this matrix.
	MeshWorld mgl32.Mat4

	nodes []nodeState
	order []int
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

	nodes, order := buildNodes(doc)
	world := worldTransforms(nodes, order)

	out := &Model{
		BaseColor: [4]float32{1, 1, 1, 1},
		MeshWorld: mgl32.Ident4(),
		nodes:     nodes,
		order:     order,
	}
	skinIndex := -1
	// primWorld[i] maps primitive i's vertices into scene space for measuring.
	var primWorld []mgl32.Mat4

	for _, nodeIdx := range reachableNodes(doc) {
		node := doc.Nodes[nodeIdx]
		if node.Mesh == nil {
			continue
		}
		skinned := node.Skin != nil
		if skinned && skinIndex < 0 {
			skinIndex = *node.Skin
			out.MeshWorld = world[nodeIdx]
		}

		mesh := doc.Meshes[*node.Mesh]
		for _, prim := range mesh.Primitives {
			if prim.Mode != gltf.PrimitiveTriangles {
				continue
			}
			p, err := readPrimitive(doc, prim, world[nodeIdx], skinned)
			if err != nil {
				return nil, err
			}
			out.Primitives = append(out.Primitives, p)

			measure := world[nodeIdx]
			if !skinned {
				measure = mgl32.Ident4() // already baked into the vertices
			}
			primWorld = append(primWorld, measure)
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

	if skinIndex >= 0 {
		out.Skin, err = readSkin(doc, skinIndex)
		if err != nil {
			return nil, err
		}
	}

	out.Animations, err = readAnimations(doc)
	if err != nil {
		return nil, err
	}

	out.Bounds = computeBounds(out.Primitives, primWorld)
	size := out.Bounds.Size()
	out.ZUp = size[2] > size[1]*1.15
	return out, nil
}

// Palette evaluates the joint matrices at time t of anim; nil means the bind
// pose. The returned matrices map mesh-space vertices into scene space.
func (m *Model) Palette(anim *Animation, t float32) []mgl32.Mat4 {
	if m.Skin == nil {
		return nil
	}
	world := make([]mgl32.Mat4, len(m.nodes))
	for _, idx := range m.order {
		st := m.nodes[idx]
		local := nodeLocal(st)
		if anim != nil {
			if tr, ok := anim.Tracks[idx]; ok {
				local = animatedLocal(st, tr, t)
			}
		}
		if st.parent >= 0 {
			world[idx] = world[st.parent].Mul4(local)
		} else {
			world[idx] = local
		}
	}

	pal := make([]mgl32.Mat4, len(m.Skin.Joints))
	for i, joint := range m.Skin.Joints {
		pal[i] = world[joint].Mul4(m.Skin.IBM[i])
	}
	return pal
}

func nodeLocal(st nodeState) mgl32.Mat4 {
	if st.hasMat {
		return st.matrix
	}
	return localTRS(st.t, st.r, st.s)
}

func localTRS(t mgl32.Vec3, r mgl32.Quat, s mgl32.Vec3) mgl32.Mat4 {
	return mgl32.Translate3D(t[0], t[1], t[2]).Mul4(r.Mat4()).Mul4(mgl32.Scale3D(s[0], s[1], s[2]))
}

func animatedLocal(st nodeState, tr *Track, t float32) mgl32.Mat4 {
	pos, rot, scale := st.t, st.r, st.s
	if tr.Translation != nil {
		if v, ok := tr.Translation.sample(t); ok {
			pos = v
		}
	}
	if tr.Rotation != nil {
		if q, ok := tr.Rotation.sample(t); ok {
			rot = q
		}
	}
	if tr.Scale != nil {
		if v, ok := tr.Scale.sample(t); ok {
			scale = v
		}
	}
	return localTRS(pos, rot, scale)
}

func (tr *VecTrack) sample(t float32) (mgl32.Vec3, bool) {
	if len(tr.Times) == 0 || len(tr.Values) == 0 {
		return mgl32.Vec3{}, false
	}
	i, frac := keyIndex(tr.Times, t)
	if tr.Step || i >= len(tr.Values)-1 {
		return tr.Values[i], true
	}
	return tr.Values[i].Mul(1 - frac).Add(tr.Values[i+1].Mul(frac)), true
}

func (tr *QuatTrack) sample(t float32) (mgl32.Quat, bool) {
	if len(tr.Times) == 0 || len(tr.Values) == 0 {
		return mgl32.Quat{}, false
	}
	i, frac := keyIndex(tr.Times, t)
	if tr.Step || i >= len(tr.Values)-1 {
		return tr.Values[i], true
	}
	return mgl32.QuatNlerp(tr.Values[i], tr.Values[i+1], frac).Normalize(), true
}

// keyIndex returns the key at or before t plus the fraction towards the next.
func keyIndex(times []float32, t float32) (int, float32) {
	if t <= times[0] {
		return 0, 0
	}
	last := len(times) - 1
	if t >= times[last] {
		return last, 0
	}
	i := sort.Search(len(times), func(i int) bool { return times[i] > t }) - 1
	if i < 0 {
		i = 0
	}
	span := times[i+1] - times[i]
	if span <= 0 {
		return i, 0
	}
	return i, (t - times[i]) / span
}

func buildNodes(doc *gltf.Document) ([]nodeState, []int) {
	nodes := make([]nodeState, len(doc.Nodes))
	for i := range nodes {
		nodes[i].parent = parentOfNode(doc, i)
	}
	for i, n := range doc.Nodes {
		st := nodeState{
			parent: nodes[i].parent,
			matrix: mat4FromArray(n.Matrix),
			hasMat: !isZeroMatrix(n.Matrix),
			t:      mgl32.Vec3{float32(n.Translation[0]), float32(n.Translation[1]), float32(n.Translation[2])},
			r:      quatFromGLTF(n.Rotation),
			s:      mgl32.Vec3{float32(n.Scale[0]), float32(n.Scale[1]), float32(n.Scale[2])},
		}
		if st.s == (mgl32.Vec3{}) {
			st.s = mgl32.Vec3{1, 1, 1}
		}
		nodes[i] = st
	}

	// Parents must be processed before their children.
	var order []int
	for _, nodeIdx := range reachableNodes(doc) {
		var chain []int
		for cur := nodeIdx; cur >= 0; cur = nodes[cur].parent {
			chain = append(chain, cur)
		}
		for i := len(chain) - 1; i >= 0; i-- {
			order = appendUnique(order, chain[i])
		}
	}
	return nodes, order
}

func appendUnique(dst []int, v int) []int {
	for _, x := range dst {
		if x == v {
			return dst
		}
	}
	return append(dst, v)
}

func worldTransforms(nodes []nodeState, order []int) []mgl32.Mat4 {
	world := make([]mgl32.Mat4, len(nodes))
	for i := range world {
		world[i] = mgl32.Ident4()
	}
	for _, idx := range order {
		local := nodeLocal(nodes[idx])
		if nodes[idx].parent >= 0 {
			world[idx] = world[nodes[idx].parent].Mul4(local)
		} else {
			world[idx] = local
		}
	}
	return world
}

func mat4FromArray(m [16]float64) mgl32.Mat4 {
	return mgl32.Mat4{
		float32(m[0]), float32(m[1]), float32(m[2]), float32(m[3]),
		float32(m[4]), float32(m[5]), float32(m[6]), float32(m[7]),
		float32(m[8]), float32(m[9]), float32(m[10]), float32(m[11]),
		float32(m[12]), float32(m[13]), float32(m[14]), float32(m[15]),
	}
}

// mat4FromRowMajor converts the accessor reader's [row][col] layout into
// mgl32's column-major storage.
func mat4FromRowMajor(m [4][4]float32) mgl32.Mat4 {
	return mgl32.Mat4{
		m[0][0], m[1][0], m[2][0], m[3][0],
		m[0][1], m[1][1], m[2][1], m[3][1],
		m[0][2], m[1][2], m[2][2], m[3][2],
		m[0][3], m[1][3], m[2][3], m[3][3],
	}
}

func quatFromGLTF(q [4]float64) mgl32.Quat {
	// glTF stores (x, y, z, w); mgl32 wants (w, x, y, z).
	quat := mgl32.Quat{
		W: float32(q[3]),
		V: mgl32.Vec3{float32(q[0]), float32(q[1]), float32(q[2])},
	}
	if quat.Len() == 0 {
		return mgl32.Quat{W: 1}
	}
	return quat.Normalize()
}

func isZeroMatrix(m [16]float64) bool {
	for _, v := range m {
		if v != 0 {
			return false
		}
	}
	return true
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

func parentOfNode(doc *gltf.Document, node int) int {
	for i, n := range doc.Nodes {
		for _, child := range n.Children {
			if child == node {
				return i
			}
		}
	}
	return -1
}

func readPrimitive(doc *gltf.Document, prim *gltf.Primitive, nodeWorld mgl32.Mat4, skinned bool) (Primitive, error) {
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

	var joints [][4]uint16
	if idx, ok := prim.Attributes[gltf.JOINTS_0]; ok {
		joints, err = modeler.ReadJoints(doc, doc.Accessors[idx], nil)
		if err != nil {
			return Primitive{}, fmt.Errorf("read JOINTS_0: %w", err)
		}
	}

	var weights [][4]float32
	if idx, ok := prim.Attributes[gltf.WEIGHTS_0]; ok {
		weights, err = modeler.ReadWeights(doc, doc.Accessors[idx], nil)
		if err != nil {
			return Primitive{}, fmt.Errorf("read WEIGHTS_0: %w", err)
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
		if !skinned {
			// Unskinned geometry is baked into scene space; skinned geometry
			// stays in mesh space and is deformed by the joint palette.
			p = nodeWorld.Mul4x1(p.Vec4(1)).Vec3()
		}
		v.Pos = [3]float32{p[0], p[1], p[2]}

		if i < len(normals) {
			n := mgl32.Vec3{normals[i][0], normals[i][1], normals[i][2]}
			if !skinned {
				n = nodeWorld.Mul4x1(n.Vec4(0)).Vec3()
			}
			if l := n.Len(); l > 0 {
				n = n.Mul(1 / l)
			}
			v.Normal = [3]float32{n[0], n[1], n[2]}
		}
		if i < len(uvs) {
			v.UV = uvs[i]
		}
		if i < len(weights) {
			v.Weights = weights[i]
		} else {
			v.Weights = [4]float32{1, 0, 0, 0}
		}
		if i < len(joints) {
			v.Joints = joints[i]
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

func readSkin(doc *gltf.Document, skinIdx int) (*Skin, error) {
	skin := doc.Skins[skinIdx]
	out := &Skin{Joints: skin.Joints, IBM: make([]mgl32.Mat4, len(skin.Joints))}
	for i := range out.IBM {
		out.IBM[i] = mgl32.Ident4()
	}
	if skin.InverseBindMatrices == nil {
		return out, nil
	}
	ibm, err := modeler.ReadInverseBindMatrices(doc, doc.Accessors[*skin.InverseBindMatrices], nil)
	if err != nil {
		return nil, fmt.Errorf("read inverse bind matrices: %w", err)
	}
	for i := range out.IBM {
		if i < len(ibm) {
			out.IBM[i] = mat4FromRowMajor(ibm[i])
		}
	}
	return out, nil
}

func readAnimations(doc *gltf.Document) ([]Animation, error) {
	var out []Animation
	for i := range doc.Animations {
		src := doc.Animations[i]
		anim := Animation{Name: src.Name, Tracks: map[int]*Track{}}
		for _, ch := range src.Channels {
			if ch.Target.Node == nil || ch.Sampler < 0 || ch.Sampler >= len(src.Samplers) {
				continue
			}
			node := *ch.Target.Node
			sampler := src.Samplers[ch.Sampler]
			if sampler.Interpolation == gltf.InterpolationCubicSpline {
				continue // unsupported; the node keeps its default pose
			}
			step := sampler.Interpolation == gltf.InterpolationStep

			timesAny, err := modeler.ReadAccessor(doc, doc.Accessors[sampler.Input], nil)
			if err != nil {
				return nil, fmt.Errorf("animation %d input: %w", i, err)
			}
			times, ok := timesAny.([]float32)
			if !ok || len(times) == 0 {
				continue
			}
			values, err := modeler.ReadAccessor(doc, doc.Accessors[sampler.Output], nil)
			if err != nil {
				return nil, fmt.Errorf("animation %d output: %w", i, err)
			}

			track := anim.Tracks[node]
			if track == nil {
				track = &Track{}
				anim.Tracks[node] = track
			}

			switch ch.Target.Path {
			case gltf.TRSTranslation, gltf.TRSScale:
				vals, ok := values.([][3]float32)
				if !ok {
					continue
				}
				vt := &VecTrack{Times: times, Step: step}
				for _, v := range vals {
					vt.Values = append(vt.Values, mgl32.Vec3{v[0], v[1], v[2]})
				}
				if ch.Target.Path == gltf.TRSTranslation {
					track.Translation = vt
				} else {
					track.Scale = vt
				}
			case gltf.TRSRotation:
				vals, ok := values.([][4]float32)
				if !ok {
					continue
				}
				qt := &QuatTrack{Times: times, Step: step}
				for _, v := range vals {
					q := mgl32.Quat{W: v[3], V: mgl32.Vec3{v[0], v[1], v[2]}}
					if q.Len() == 0 {
						q = mgl32.Quat{W: 1}
					}
					qt.Values = append(qt.Values, q.Normalize())
				}
				track.Rotation = qt
			}

			if last := times[len(times)-1]; last > anim.Duration {
				anim.Duration = last
			}
		}
		if len(anim.Tracks) > 0 {
			out = append(out, anim)
		}
	}
	return out, nil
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

func computeBounds(prims []Primitive, primWorld []mgl32.Mat4) Bounds {
	b := Bounds{
		Min: [3]float32{1e30, 1e30, 1e30},
		Max: [3]float32{-1e30, -1e30, -1e30},
	}
	for i, p := range prims {
		world := mgl32.Ident4()
		if i < len(primWorld) {
			world = primWorld[i]
		}
		for _, v := range p.Vertices {
			wp := world.Mul4x1(mgl32.Vec3{v.Pos[0], v.Pos[1], v.Pos[2]}.Vec4(1)).Vec3()
			for axis := 0; axis < 3; axis++ {
				if wp[axis] < b.Min[axis] {
					b.Min[axis] = wp[axis]
				}
				if wp[axis] > b.Max[axis] {
					b.Max[axis] = wp[axis]
				}
			}
		}
	}
	return b
}
