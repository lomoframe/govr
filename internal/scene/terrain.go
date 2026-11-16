package scene

import "math"

// The valley is backdrop only. The plaza and all six sky courses float above it
// and nothing here is collidable, so a missed jump still puts the player back on
// the course start. The floor runs out well before the sky shell, so its edge
// dissolves into the painted horizon instead of showing a rim.
const (
	valleyY      float32 = -42
	valleyRadius float32 = 344

	lakeCX, lakeCZ float32 = -62, -38
	lakeDipR       float32 = 36
	lakeDepth      float32 = 7
	// The water plane sits this far below the valley floor, so the basin walls
	// rise out of the water as a shoreline.
	lakeWaterDrop float32 = 2.2
)

// valleyPath is the footpath: it crosses the eastern half of the valley and ends
// at the lake shore.
var valleyPath = [][2]float32{
	{230, 184}, {178, 140}, {120, 96}, {92, 62}, {68, 30}, {44, 4}, {20, -14}, {-4, -24}, {-26, -32},
}

// valleyGround is the height of the grass floor at (x, z): gentle rolling hills,
// a basin under the lake and a rim that climbs towards the mountains.
func valleyGround(x, z float32) float32 {
	h := valleyY
	h += 1.5*sinf(x*0.021)*cosf(z*0.017) + 0.7*sinf((x+z)*0.041)
	if d := hypotf(x-lakeCX, z-lakeCZ); d < lakeDipR {
		h -= lakeDepth * (1 - d/lakeDipR)
	}
	if r := hypotf(x, z+8); r > 260 {
		h += (r - 260) * 0.10
	}
	return h
}

// ValleyTop reports the walkable height of the landscape at (x, z), and whether
// (x, z) is over the valley at all. Out past the floor's edge there is nothing
// to stand on. The lake is shallow, so its surface counts as ground — the player
// wades at the waterline instead of sinking to the basin bottom.
func ValleyTop(x, z float32) (float32, bool) {
	if hypotf(x, z+8) > valleyRadius {
		return 0, false
	}
	h := valleyGround(x, z)
	if water := valleyY - lakeWaterDrop; h < water {
		h = water
	}
	return h, true
}

// addValleyFloor builds the grass surface as a polar grid so the hills, the lake
// basin and the rim all come from the same height function.
func addValleyFloor(b *builder) {
	const rings, sectors = 30, 60
	for ri := 0; ri < rings; ri++ {
		r0 := valleyRadius * float32(ri) / rings
		r1 := valleyRadius * float32(ri+1) / rings
		for s := 0; s < sectors; s++ {
			a0 := 2 * math.Pi * float64(s) / sectors
			a1 := 2 * math.Pi * float64(s+1) / sectors
			at := func(r float32, angle float64) [3]float32 {
				x := r * float32(math.Cos(angle))
				z := r * float32(math.Sin(angle))
				return [3]float32{x, valleyGround(x, z), z}
			}
			p00, p01 := at(r0, a0), at(r0, a1)
			p10, p11 := at(r1, a0), at(r1, a1)
			b.quadC(p00, p01, p11, p10,
				valleyColor(p00[0], p00[2]), valleyColor(p01[0], p01[2]),
				valleyColor(p11[0], p11[2]), valleyColor(p10[0], p10[2]))
		}
	}

	waterR := lakeDipR * (1 - lakeWaterDrop/lakeDepth)
	b.disc(lakeCX, valleyY-lakeWaterDrop, lakeCZ, waterR, 48, [3]float32{0.24, 0.47, 0.58})
}

// addValleyPath lays a sandy trail along valleyPath. Each span is split into
// short quads so the strip follows the hills instead of cutting through them.
func addValleyPath(b *builder) {
	const half float32 = 1.1
	sand := [3]float32{0.60, 0.52, 0.36}
	corner := func(x, z float32) [3]float32 {
		return [3]float32{x, valleyGround(x, z) + 0.06, z}
	}
	for i := 1; i < len(valleyPath); i++ {
		a, c := valleyPath[i-1], valleyPath[i]
		dx, dz := c[0]-a[0], c[1]-a[1]
		l := hypotf(dx, dz)
		if l == 0 {
			continue
		}
		px, pz := -dz/l*half, dx/l*half
		const steps = 5
		for s := 0; s < steps; s++ {
			t0 := float32(s) / steps
			t1 := float32(s+1) / steps
			x0, z0 := a[0]+dx*t0, a[1]+dz*t0
			x1, z1 := a[0]+dx*t1, a[1]+dz*t1
			// Wound so the quad faces +Y (the walkable side).
			b.quad(corner(x0-px, z0-pz), corner(x0+px, z0+pz),
				corner(x1+px, z1+pz), corner(x1-px, z1-pz), sand)
		}
	}
}

// scatter places count props on deterministic spots of the floor, skipping the
// lake and the footpath so the valley keeps clear water and a walkable trail.
func scatter(b *builder, count, seed int, place func(*builder, float32, float32, int)) {
	placed := 0
	for i := 0; placed < count && i < count*40; i++ {
		x := (hash01(seed+i*3)*2 - 1) * 330
		z := (hash01(seed+i*5+17)*2 - 1) * 330
		if hypotf(x, z+8) > 332 {
			continue
		}
		if hypotf(x-lakeCX, z-lakeCZ) < lakeDipR*0.85 {
			continue
		}
		if pathDist(x, z) < 3.5 {
			continue
		}
		place(b, x, z, i)
		placed++
	}
}

func addTree(b *builder, x, z float32, seed int) {
	base := valleyGround(x, z)
	trunkH := 4.0 + 3.0*hash01(seed*11+5)
	trunkR := 0.32 + 0.2*hash01(seed*13+3)
	b.cylinder([3]float32{x, base + trunkH/2 - 0.2, z}, trunkR, trunkH, 5, [3]float32{0.30, 0.23, 0.16})

	leaf := lerp3([3]float32{0.17, 0.32, 0.14}, [3]float32{0.30, 0.46, 0.19}, hash01(seed*17+7))
	if hash01(seed*19+2) < 0.45 {
		// Conifer: three cones shrinking upwards.
		for i := 0; i < 3; i++ {
			f := float32(i)
			b.cone(x, base+trunkH*0.4+f*1.7, z, 2.8-f*0.6, 3.2-f*0.4, 7, shade(leaf, 1-0.08*f))
		}
		return
	}
	// Broadleaf: a big blob with a smaller one leaning off it.
	r := 2.6 + 1.2*hash01(seed*23+11)
	b.sphere(x, base+trunkH+0.7*r, z, r, 3, 6, false, func(float32) [3]float32 { return leaf })
	b.sphere(x+r*0.5, base+trunkH+1.5*r, z-r*0.3, r*0.62, 3, 6, false, func(float32) [3]float32 {
		return shade(leaf, 1.1)
	})
}

func addBush(b *builder, x, z float32, seed int) {
	r := 0.8 + 1.0*hash01(seed*37+3)
	base := valleyGround(x, z)
	leaf := lerp3([3]float32{0.16, 0.30, 0.13}, [3]float32{0.26, 0.42, 0.17}, hash01(seed*41+9))
	b.sphere(x, base+r*0.55, z, r, 2, 5, false, func(float32) [3]float32 { return leaf })
}

func addRock(b *builder, x, z float32, seed int) {
	r := 0.9 + 2.2*hash01(seed*29+5)
	base := valleyGround(x, z)
	gray := lerp3([3]float32{0.42, 0.42, 0.40}, [3]float32{0.58, 0.58, 0.55}, hash01(seed*31+7))
	b.sphere(x, base+r*0.35, z, r, 3, 5, false, func(t float32) [3]float32 { return shade(gray, 0.9+0.2*t) })
}

// addClouds scatters low-poly puffs overhead. They are just spheres of slightly
// different sizes stacked into a lumpy cluster — at this altitude the flat
// shading reads as a cumulus cloud, and they give the sky some parallax the
// painted horizon cannot.
func addClouds(b *builder) {
	white := [3]float32{0.97, 0.98, 1.0}
	const clusters = 16
	for i := 0; i < clusters; i++ {
		a := 2*math.Pi*hash01(i*3+1) + 0.4
		dist := 60 + 240*hash01(i*5+2)
		cx := sinf(float32(a)) * dist
		cz := cosf(float32(a))*dist - 8
		cy := 62 + 46*hash01(i*7+3)
		scale := 0.8 + 0.7*hash01(i*11+5)
		puffs := 3 + int(hash01(i*13+7)*3)
		for k := 0; k < puffs; k++ {
			off := (float32(k) - float32(puffs-1)/2) * 9 * scale
			r := (7 + 5*hash01(i*17+k*7)) * scale
			b.sphere(cx+off, cy+2*hash01(i*19+k*3), cz+r*0.4, r, 4, 7, false,
				func(t float32) [3]float32 { return shade(white, 0.92+0.08*t) })
		}
	}
}

// valleyColor mixes grass shades and turns to sand where the floor meets water.
// The variation is low frequency on purpose: per-vertex noise on a polar grid
// smears into visible radial streaks.
func valleyColor(x, z float32) [3]float32 {
	t := 0.5 + 0.32*sinf(x*0.037+z*0.011) + 0.18*sinf(z*0.052-x*0.017)
	grass := lerp3([3]float32{0.22, 0.38, 0.16}, [3]float32{0.38, 0.50, 0.22}, clamp01(t))
	sandT := clamp01((valleyGround(x, z) - (valleyY - lakeWaterDrop)) / 2.6)
	return lerp3([3]float32{0.62, 0.57, 0.40}, grass, sandT)
}

// pathDist is the distance from (x, z) to the footpath centre line.
func pathDist(x, z float32) float32 {
	best := float32(1e9)
	for i := 1; i < len(valleyPath); i++ {
		a, c := valleyPath[i-1], valleyPath[i]
		if d := pointSegDist(x, z, a[0], a[1], c[0], c[1]); d < best {
			best = d
		}
	}
	return best
}

func pointSegDist(px, pz, ax, az, bx, bz float32) float32 {
	dx, dz := bx-ax, bz-az
	if dx == 0 && dz == 0 {
		return hypotf(px-ax, pz-az)
	}
	t := clamp01(((px-ax)*dx + (pz-az)*dz) / (dx*dx + dz*dz))
	return hypotf(px-(ax+t*dx), pz-(az+t*dz))
}

func sinf(x float32) float32 { return float32(math.Sin(float64(x))) }
func cosf(x float32) float32 { return float32(math.Cos(float64(x))) }

func hypotf(x, y float32) float32 { return float32(math.Hypot(float64(x), float64(y))) }

func clamp01(x float32) float32 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

// hash01 is a deterministic 0..1 value for a seed, so the valley looks the same
// on every run without shipping any data.
func hash01(seed int) float32 {
	v := uint32(seed)*2654435761 + 0x9e3779b9
	v ^= v >> 15
	v *= 2246822519
	v ^= v >> 13
	return float32(v&0xffff) / 65535
}
