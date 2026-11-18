// Package scene builds procedural backdrop geometry for govr.
package scene

import "math"

// Vertex is the interleaved layout for static scene geometry.
type Vertex struct {
	Pos    [3]float32
	Normal [3]float32
	UV     [2]float32
	Color  [3]float32
}

// Part is one draw call worth of geometry sharing a material.
type Part struct {
	Vertices []Vertex
	Indices  []uint32
	// Tint multiplies the per-vertex colors (useful for shared meshes).
	Tint [4]float32
	// Emissive adds a self-lit term (lamps, magic glow).
	Emissive float32
	// Unlit parts skip lighting entirely (sky dome).
	Unlit bool
	// FogNear / FogFar override the scene fog for this part when both are above
	// zero. The valley floor sits 40 m below the plaza, so the course fog (45 to
	// 125 m) would wash all of it out.
	FogNear, FogFar float32
	// Panorama marks the sky shell that samples Scene.Panorama instead of using
	// its vertex colours.
	Panorama bool
	// Coaster marks track/station geometry so the valley-clearance test does
	// not mistake its fog override for landscape.
	Coaster bool
	// Transparent marks glass drawn with alpha blending. Tint alpha is its
	// opacity; it is drawn after the opaque scene with depth writes on.
	Transparent bool
}

// Panorama is an equirectangular backdrop: Pixels is W*H RGBA bytes with row 0
// at the zenith. The valley skyline (hazy ridges over water) is painted into it
// at startup, so the horizon needs no geometry and no art assets.
type Panorama struct {
	W, H   int
	Pixels []uint8
}

// Ring is a boost hoop: the player flies through its plane inside Radius and
// gets a forward boost. The plane always faces the course axis (Z).
type Ring struct {
	Center [3]float32
	Radius float32
}

// Platform is a walkable axis-aligned slab top: the player stands on Top when
// their horizontal position falls inside the rectangle.
type Platform struct {
	Center [2]float32
	Half   [2]float32
	Top    float32
	// Level is 0 for ordinary platforms and the course number (1, 2, …) for
	// the goal slab that ends a course.
	Level int
	// Trampoline launches the player when they touch the deck.
	Trampoline bool
	// Obstacle marks a solid block that stands in the way rather than a
	// platform of the course; tests skip these when walking the course.
	Obstacle bool
}

// Obstacle is a solid round thing on the meadow (a tree trunk, a boulder, a
// tent) that the motorcycle must not drive through. The valley props are baked
// into one static mesh, so their footprints are recorded here while it is built.
type Obstacle struct {
	X, Z   float32
	Radius float32
}

// Scene is a set of parts plus the lighting and sky settings they expect.
type Scene struct {
	Parts     []Part
	Platforms []Platform
	// Rings are boost hoops the player flies through; they are triggers, not
	// collidable geometry.
	Rings []Ring
	// Obstacles are the meadow's solid props, for vehicle collision.
	Obstacles []Obstacle
	Name      string
	// Panorama is drawn on the sky shell when set; nil keeps the vertex-colour
	// gradient dome.
	Panorama *Panorama
	SunDir   [3]float32
	SunColor [3]float32
	Ambient  [3]float32
	FogColor [3]float32
	FogNear  float32
	FogFar   float32
}

type builder struct {
	verts []Vertex
	idx   []uint32
}

func (b *builder) tri(p0, p1, p2 [3]float32, color [3]float32) {
	n := normalOf(p0, p1, p2)
	c := color
	base := uint32(len(b.verts))
	b.verts = append(b.verts,
		Vertex{Pos: p0, Normal: n, UV: [2]float32{0, 0}, Color: c},
		Vertex{Pos: p1, Normal: n, UV: [2]float32{1, 0}, Color: c},
		Vertex{Pos: p2, Normal: n, UV: [2]float32{0.5, 1}, Color: c},
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *builder) triC(p0, p1, p2 [3]float32, c0, c1, c2 [3]float32) {
	n := normalOf(p0, p1, p2)
	base := uint32(len(b.verts))
	b.verts = append(b.verts,
		Vertex{Pos: p0, Normal: n, Color: c0},
		Vertex{Pos: p1, Normal: n, Color: c1},
		Vertex{Pos: p2, Normal: n, Color: c2},
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

// quad adds a planar quad, counter-clockwise when seen from the front.
func (b *builder) quad(p0, p1, p2, p3 [3]float32, color [3]float32) {
	b.tri(p0, p1, p2, color)
	b.tri(p0, p2, p3, color)
}

func (b *builder) quadC(p0, p1, p2, p3 [3]float32, c0, c1, c2, c3 [3]float32) {
	b.triC(p0, p1, p2, c0, c1, c2)
	b.triC(p0, p2, p3, c0, c2, c3)
}

// box adds an axis-aligned box rotated around Y by angle.
func (b *builder) box(center, size [3]float32, angle float32, color [3]float32) {
	hx, hy, hz := size[0]/2, size[1]/2, size[2]/2
	local := [8][3]float32{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	var p [8][3]float32
	for i, v := range local {
		p[i] = add(center, rotateY(v, angle))
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +z
		{1, 0, 3, 2}, // -z
		{0, 4, 7, 3}, // -x
		{5, 1, 2, 6}, // +x
		{3, 7, 6, 2}, // +y
		{0, 1, 5, 4}, // -y
	}
	for _, f := range faces {
		b.quad(p[f[0]], p[f[1]], p[f[2]], p[f[3]], color)
	}
}

// cylinder adds a Y-aligned cylinder with caps.
func (b *builder) cylinder(center [3]float32, radius, height float32, sides int, color [3]float32) {
	y0 := center[1] - height/2
	y1 := center[1] + height/2
	for i := 0; i < sides; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(sides)
		a1 := 2 * math.Pi * float64(i+1) / float64(sides)
		p0 := [3]float32{center[0] + radius*float32(math.Cos(a0)), y0, center[2] + radius*float32(math.Sin(a0))}
		p1 := [3]float32{center[0] + radius*float32(math.Cos(a1)), y0, center[2] + radius*float32(math.Sin(a1))}
		p2 := [3]float32{p1[0], y1, p1[2]}
		p3 := [3]float32{p0[0], y1, p0[2]}
		b.quad(p0, p3, p2, p1, color)

		topMid := [3]float32{center[0], y1, center[2]}
		b.tri(topMid, p3, p2, color)
		botMid := [3]float32{center[0], y0, center[2]}
		b.tri(botMid, p0, p1, color)
	}
}

// cone adds a Y-aligned cone sitting on baseY.
func (b *builder) cone(cx, baseY, cz, radius, height float32, sides int, color [3]float32) {
	apex := [3]float32{cx, baseY + height, cz}
	for i := 0; i < sides; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(sides)
		a1 := 2 * math.Pi * float64(i+1) / float64(sides)
		p0 := [3]float32{cx + radius*float32(math.Cos(a0)), baseY, cz + radius*float32(math.Sin(a0))}
		p1 := [3]float32{cx + radius*float32(math.Cos(a1)), baseY, cz + radius*float32(math.Sin(a1))}
		b.tri(p0, apex, p1, color)
		mid := [3]float32{cx, baseY, cz}
		b.tri(mid, p1, p0, color)
	}
}

// disc adds a flat disc facing +Y at height y.
func (b *builder) disc(cx, y, cz, radius float32, sides int, color [3]float32) {
	mid := [3]float32{cx, y, cz}
	for i := 0; i < sides; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(sides)
		a1 := 2 * math.Pi * float64(i+1) / float64(sides)
		p0 := [3]float32{cx + radius*float32(math.Cos(a0)), y, cz + radius*float32(math.Sin(a0))}
		p1 := [3]float32{cx + radius*float32(math.Cos(a1)), y, cz + radius*float32(math.Sin(a1))}
		b.tri(mid, p1, p0, color)
	}
}

// sphere adds a low-poly sphere; inward flips the winding for sky domes.
func (b *builder) sphere(cx, cy, cz, radius float32, rings, segments int, inward bool, colorAt func(t float32) [3]float32) {
	for r := 0; r < rings; r++ {
		t0 := float32(r) / float32(rings)
		t1 := float32(r+1) / float32(rings)
		phi0 := math.Pi * float64(t0)
		phi1 := math.Pi * float64(t1)
		for s := 0; s < segments; s++ {
			th0 := 2 * math.Pi * float64(s) / float64(segments)
			th1 := 2 * math.Pi * float64(s+1) / float64(segments)
			p00 := spherePoint(cx, cy, cz, radius, phi0, th0)
			p01 := spherePoint(cx, cy, cz, radius, phi0, th1)
			p10 := spherePoint(cx, cy, cz, radius, phi1, th0)
			p11 := spherePoint(cx, cy, cz, radius, phi1, th1)
			// Elevation drives the gradient: 1 at the zenith, 0 at the horizon.
			c00 := colorAt(1 - t0)
			c01 := c00
			c10 := colorAt(1 - t1)
			c11 := c10
			if inward {
				b.quadC(p00, p10, p11, p01, c00, c10, c11, c01)
			} else {
				b.quadC(p00, p01, p11, p10, c00, c01, c11, c10)
			}
		}
	}
}

// shift moves every vertex of a builder, used to put a sub-mesh (an animal's
// head) into the parent's coordinate space.
func (b *builder) shift(dx, dy, dz float32) {
	for i := range b.verts {
		b.verts[i].Pos[0] += dx
		b.verts[i].Pos[1] += dy
		b.verts[i].Pos[2] += dz
	}
}

// scale grows or shrinks a builder about the origin, used to keep a mesh at the
// size it reads best at from the player's usual distance.
func (b *builder) scale(f float32) {
	for i := range b.verts {
		for k := 0; k < 3; k++ {
			b.verts[i].Pos[k] *= f
		}
	}
}

// place turns a builder about the Y axis through the origin, then moves it to
// at. Courses are authored at the origin heading north, so this is what puts
// each one on its own side of the plaza.
func (b *builder) place(yaw float32, at [2]float32) {
	c, s := float32(math.Cos(float64(yaw))), float32(math.Sin(float64(yaw)))
	for i := range b.verts {
		p := b.verts[i].Pos
		b.verts[i].Pos = [3]float32{at[0] + c*p[0] + s*p[2], p[1], at[1] - s*p[0] + c*p[2]}
		n := b.verts[i].Normal
		b.verts[i].Normal = [3]float32{c*n[0] + s*n[2], n[1], -s*n[0] + c*n[2]}
	}
}

// appendFrom appends another builder's geometry, rebasing its indices.
func (b *builder) appendFrom(src *builder) {
	base := uint32(len(b.verts))
	b.verts = append(b.verts, src.verts...)
	for _, i := range src.idx {
		b.idx = append(b.idx, i+base)
	}
}

// mesh finalises a builder into a Part.
func (b *builder) mesh(tint [4]float32, emissive float32, unlit bool) Part {
	return Part{Vertices: b.verts, Indices: b.idx, Tint: tint, Emissive: emissive, Unlit: unlit}
}

func spherePoint(cx, cy, cz, r float32, phi, theta float64) [3]float32 {
	return [3]float32{
		cx + r*float32(math.Sin(phi)*math.Cos(theta)),
		cy + r*float32(math.Cos(phi)),
		cz + r*float32(math.Sin(phi)*math.Sin(theta)),
	}
}

func normalOf(a, b, c [3]float32) [3]float32 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	n := [3]float32{uy*vz - uz*vy, uz*vx - ux*vz, ux*vy - uy*vx}
	l := float32(math.Sqrt(float64(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])))
	if l == 0 {
		return [3]float32{0, 1, 0}
	}
	return [3]float32{n[0] / l, n[1] / l, n[2] / l}
}

func add(a, b [3]float32) [3]float32 {
	return [3]float32{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func rotateY(v [3]float32, angle float32) [3]float32 {
	c, s := float32(math.Cos(float64(angle))), float32(math.Sin(float64(angle)))
	return [3]float32{c*v[0] + s*v[2], v[1], -s*v[0] + c*v[2]}
}

func lerp3(a, b [3]float32, t float32) [3]float32 {
	return [3]float32{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

func shade(c [3]float32, f float32) [3]float32 {
	return [3]float32{c[0] * f, c[1] * f, c[2] * f}
}
