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

	b.disc(lakeCX, lakeWaterY(), lakeCZ, lakeWaterR(), 48, [3]float32{0.24, 0.47, 0.58})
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
		if nearCamp(x, z, 9) {
			continue // leave the camps clear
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

// LakeShore reports the ring where the grass and reeds meet the water: inner is
// just past the waterline, outer is where the basin flattens out. Shore life
// uses it so nothing hovers over the open water.
func LakeShore() (inner, outer float32) {
	return lakeWaterR() + 0.5, lakeDipR
}

// LakeCentre is the middle of the valley lake, used to place shore life.
func LakeCentre() (float32, float32) { return lakeCX, lakeCZ }

// lakeWaterY / lakeWaterR are the water plane and its radius, derived from the
// basin shape so the shoreline features can follow it.
func lakeWaterY() float32 { return valleyY - lakeWaterDrop }
func lakeWaterR() float32 { return lakeDipR * (1 - lakeWaterDrop/lakeDepth) }

// campSites are the camps on the meadow. Each one gets its own mix of tents and
// props, so they read as places different people stopped at.
var campSites = [][2]float32{
	{33, -22}, // east of the plaza, beside the footpath and the author's sign
	{58, 44},  // south-east, out across the meadow
	{-44, 30}, // south-west
}

// tentTrims are the accent colours of the tents: cloth is warm canvas, the trim
// is what makes each one read at a distance.
var tentTrims = [4][3]float32{
	{0.78, 0.30, 0.26},
	{0.20, 0.45, 0.56},
	{0.84, 0.62, 0.22},
	{0.34, 0.42, 0.30},
}

// nearCamp reports whether (x, z) is inside one of the camps.
func nearCamp(x, z, radius float32) bool {
	for _, c := range campSites {
		if hypotf(x-c[0], z-c[1]) < radius {
			return true
		}
	}
	return false
}

// addCamps builds every camp site, each with a different seed so the tent count,
// the tent styles and which props show up all vary.
func addCamps(b, fire *builder) {
	for i, site := range campSites {
		addCampAt(b, fire, site[0], site[1], 311+i*97)
	}
}

// addCampAt builds one camp: three or four tents in a ring, a campfire in the
// middle and a seeded pick of clothesline, motorcycle, cart and lanterns around
// the outside.
func addCampAt(b, fire *builder, x, z float32, seed int) {
	tents := 3
	if hash01(seed*3+1) > 0.45 {
		tents = 4
	}
	const ring float32 = 3.9
	for i := 0; i < tents; i++ {
		a := 2*math.Pi*float64(i)/float64(tents) + 0.5*float64(hash01(seed*7+i))
		tx := x + sinf(float32(a))*ring
		tz := z + cosf(float32(a))*ring
		kind := int(hash01(seed*11+i) * 3)
		if kind > 2 {
			kind = 2
		}
		addTent(b, tx, tz, float32(a), kind, seed*13+i)
	}
	addCampfire(b, fire, x, z+0.2)

	// Props sit outside the tent ring, one per slot, picked per camp.
	slot := func(k int, radius float32) (float32, float32) {
		a := 2*math.Pi*float64(k)/7.0 + 0.35*float64(hash01(seed*17+k))
		return x + sinf(float32(a))*radius, z + cosf(float32(a))*radius
	}
	if px, pz := slot(0, 6.2); hash01(seed*19+1) < 0.85 {
		addClothesline(b, px, pz, float32(hash01(seed*23+2))*math.Pi)
	}
	if px, pz := slot(1, 5.8); hash01(seed*29+3) < 0.65 {
		addMotorcycle(b, fire, px, pz, float32(hash01(seed*31+1))*2*math.Pi)
	}
	if px, pz := slot(2, 5.6); hash01(seed*37+5) < 0.65 {
		addCart(b, px, pz, float32(hash01(seed*41+2))*2*math.Pi)
	}
	lanterns := 1 + int(hash01(seed*43+7)*2)
	for i := 0; i < lanterns; i++ {
		px, pz := slot(3+i, 5.0)
		addCampLantern(b, fire, px, pz)
	}
	if px, pz := slot(5, 3.0); hash01(seed*47+9) < 0.9 {
		addWoodpile(b, px, pz, float32(hash01(seed*53+4))*math.Pi)
	}
	if px, pz := slot(6, 4.6); hash01(seed*59+6) < 0.8 {
		addBarrel(b, px, pz)
	}
	if px, pz := slot(4, 5.2); hash01(seed*61+8) < 0.7 {
		addCampTable(b, px, pz, float32(hash01(seed*67+3))*math.Pi)
	}
	if hash01(seed*71+2) < 0.9 {
		addPotStand(b, fire, x+2.2, z-2.4)
	}
	if px, pz := slot(2, 4.4); hash01(seed*73+4) < 0.75 {
		addBench(b, px, pz, float32(hash01(seed*79+1))*math.Pi)
	}
}

// addPotStand sets a cooking pot on three stones over a small fire.
func addPotStand(b, fire *builder, x, z float32) {
	base := valleyGround(x, z)
	stone := [3]float32{0.44, 0.43, 0.41}
	for i := 0; i < 3; i++ {
		a := 2 * math.Pi * float64(i) / 3
		sx := x + sinf(float32(a))*0.34
		sz := z + cosf(float32(a))*0.34
		b.sphere(sx, base+0.12, sz, 0.18, 3, 5, false, func(float32) [3]float32 { return stone })
	}
	b.cylinder([3]float32{x, base + 0.36, z}, 0.26, 0.26, 10, [3]float32{0.24, 0.24, 0.26})
	b.cylinder([3]float32{x, base + 0.50, z}, 0.27, 0.04, 10, [3]float32{0.32, 0.32, 0.34})
	fire.cone(x, base+0.12, z, 0.2, 0.34, 5, [3]float32{0.95, 0.5, 0.16})
}

// addBench puts a plain bench with a back rail beside the fire.
func addBench(b *builder, x, z, yaw float32) {
	base := valleyGround(x, z)
	at := func(lx, ly, lz float32) [3]float32 {
		o := rotateY([3]float32{lx, ly, lz}, yaw)
		return [3]float32{x + o[0], base + o[1], z + o[2]}
	}
	wood := [3]float32{0.46, 0.32, 0.20}
	dark := [3]float32{0.32, 0.22, 0.14}
	b.box(at(0, 0.42, 0), [3]float32{1.6, 0.09, 0.42}, yaw, wood)
	for _, sx := range []float32{-1, 1} {
		for _, sz := range []float32{-1, 1} {
			b.box(at(sx*0.68, 0.21, sz*0.14), [3]float32{0.08, 0.42, 0.08}, yaw, dark)
		}
	}
	b.box(at(0, 0.72, 0.2), [3]float32{1.6, 0.1, 0.07}, yaw, wood)
	for _, sx := range []float32{-1, 1} {
		b.box(at(sx*0.68, 0.58, 0.2), [3]float32{0.07, 0.3, 0.07}, yaw, dark)
	}
}

// addCreek runs a small stream away from the lake, with stones along the banks.
func addCreek(b *builder) {
	pts := [][2]float32{{-30, -42}, {-16, -44}, {-2, -46}, {12, -44}, {26, -40}, {40, -34}}
	water := [3]float32{0.30, 0.52, 0.60}
	const half float32 = 1.1
	for i := 1; i < len(pts); i++ {
		a, c := pts[i-1], pts[i]
		dx, dz := c[0]-a[0], c[1]-a[1]
		l := hypotf(dx, dz)
		if l == 0 {
			continue
		}
		px, pz := -dz/l*half, dx/l*half
		at := func(x, z float32) [3]float32 {
			return [3]float32{x, valleyGround(x, z) + 0.04, z}
		}
		tentQuad(b, at(a[0]-px, a[1]-pz), at(a[0]+px, a[1]+pz),
			at(c[0]+px, c[1]+pz), at(c[0]-px, c[1]-pz), water)
		// A few stones on each bank.
		for k := 0; k < 3; k++ {
			t := (float32(k) + 0.5) / 3
			for _, side := range []float32{-1, 1} {
				sx := a[0] + dx*t + px*side*1.5
				sz := a[1] + dz*t + pz*side*1.5
				r := 0.18 + 0.16*hash01(i*17+k+int(side+2)*7)
				b.sphere(sx, valleyGround(sx, sz)+r*0.4, sz, r, 3, 5, false,
					func(float32) [3]float32 { return [3]float32{0.5, 0.49, 0.46} })
			}
		}
	}
}

// addFence runs a post-and-rail fence alongside part of the footpath.
func addFence(b *builder) {
	wood := [3]float32{0.46, 0.33, 0.20}
	dark := [3]float32{0.32, 0.23, 0.14}
	from := [2]float32{18, -16}
	to := [2]float32{46, 2}
	dx, dz := to[0]-from[0], to[1]-from[1]
	l := hypotf(dx, dz)
	yaw := float32(math.Atan2(float64(dx), float64(dz)))
	const offset float32 = 3.2
	px, pz := -dz/l*offset, dx/l*offset
	const posts = 10
	for i := 0; i <= posts; i++ {
		t := float32(i) / posts
		x := from[0] + dx*t + px
		z := from[1] + dz*t + pz
		base := valleyGround(x, z)
		b.box([3]float32{x, base + 0.6, z}, [3]float32{0.12, 1.2, 0.12}, 0, dark)
		if i == 0 {
			continue
		}
		tx := from[0] + dx*(t-1/float32(posts)) + px
		tz := from[1] + dz*(t-1/float32(posts)) + pz
		segLen := l / posts
		for _, h := range []float32{0.55, 0.95} {
			b.box([3]float32{(x + tx) / 2, valleyGround((x+tx)/2, (z+tz)/2) + h, (z + tz) / 2},
				[3]float32{0.07, 0.09, segLen + 0.1}, yaw, wood)
		}
	}
}

// addBalloons floats a few hot-air balloons over the valley.
func addBalloons(b *builder) {
	type balloon struct{ x, z, y, r float32 }
	for i, bl := range []balloon{
		{70, 10, 64, 5.2},
		{-20, 84, 72, 6.0},
		{108, -60, 58, 4.6},
	} {
		colors := [][3]float32{
			{0.86, 0.36, 0.30}, {0.32, 0.48, 0.74}, {0.92, 0.76, 0.30},
		}
		cloth := colors[i%len(colors)]
		b.sphere(bl.x, bl.y+bl.r, bl.z, bl.r, 5, 9, false,
			func(t float32) [3]float32 { return lerp3(cloth, [3]float32{0.95, 0.93, 0.88}, 0.25+0.5*t) })
		b.cone(bl.x, bl.y+bl.r*0.15, bl.z, bl.r*0.42, bl.r*0.5, 8, shade(cloth, 0.85))
		basket := [3]float32{0.68, 0.52, 0.34}
		b.box([3]float32{bl.x, bl.y - 2.6, bl.z}, [3]float32{1.3, 0.9, 1.3}, 0, basket)
		for _, sx := range []float32{-1, 1} {
			for _, sz := range []float32{-1, 1} {
				b.box([3]float32{bl.x + sx*0.5, bl.y - 1.2, bl.z + sz*0.5},
					[3]float32{0.05, 2.1, 0.05}, 0, basket)
			}
		}
	}
}

// addWindmill builds a stone tower with four sails.
func addWindmill(b *builder, x, z float32) {
	base := valleyGround(x, z)
	stone := [3]float32{0.80, 0.78, 0.72}
	roof := [3]float32{0.46, 0.28, 0.20}
	b.cylinder([3]float32{x, base + 3.2, z}, 2.0, 6.4, 12, stone)
	b.cone(x, base+6.4, z, 2.3, 2.0, 12, roof)
	// Sails on the south face, built from thin quads so they read as cloth.
	const hubY, hubZ float32 = 4.6, -2.2
	b.sphere(x, base+hubY, z+hubZ, 0.35, 3, 6, false,
		func(float32) [3]float32 { return [3]float32{0.34, 0.26, 0.18} })
	sail := [3]float32{0.90, 0.88, 0.82}
	for i := 0; i < 4; i++ {
		a := math.Pi/2*float64(i) + 0.2
		c, s := float32(math.Cos(a)), float32(math.Sin(a))
		arm := [3]float32{x + c*3.0, base + hubY + s*3.0, z + hubZ}
		tentQuad(b, [3]float32{x + c*0.4, base + hubY + s*0.4, z + hubZ},
			[3]float32{x + c*3.0, base + hubY + s*3.0, z + hubZ},
			[3]float32{arm[0] - s*0.9, arm[1] + c*0.9, arm[2]},
			[3]float32{x + c*0.4 - s*0.9, base + hubY + s*0.4 + c*0.9, z + hubZ}, sail)
	}
}

// addWoodpile stacks split logs beside the fire.
func addWoodpile(b *builder, x, z, yaw float32) {
	base := valleyGround(x, z)
	at := func(lx, ly, lz float32) [3]float32 {
		o := rotateY([3]float32{lx, ly, lz}, yaw)
		return [3]float32{x + o[0], base + o[1], z + o[2]}
	}
	bark := [3]float32{0.40, 0.28, 0.17}
	cut := [3]float32{0.72, 0.58, 0.38}
	// Two rows of three logs, plus one resting on top.
	for row := 0; row < 2; row++ {
		for i := 0; i < 3; i++ {
			y := 0.14 + float32(row)*0.26
			lx := float32(i-1) * 0.28
			b.box(at(lx, y, 0), [3]float32{0.24, 0.24, 0.95}, yaw, bark)
			b.box(at(lx, y, 0.49), [3]float32{0.2, 0.2, 0.03}, yaw, cut)
		}
	}
	b.box(at(0, 0.68, 0), [3]float32{0.24, 0.24, 0.95}, yaw, bark)
	b.box(at(0, 0.68, 0.49), [3]float32{0.2, 0.2, 0.03}, yaw, cut)
}

// addBarrel plants a hooped water barrel.
func addBarrel(b *builder, x, z float32) {
	base := valleyGround(x, z)
	stave := [3]float32{0.46, 0.33, 0.20}
	hoop := [3]float32{0.28, 0.27, 0.26}
	b.cylinder([3]float32{x, base + 0.3, z}, 0.32, 0.6, 10, stave)
	for _, y := range []float32{0.12, 0.48} {
		b.cylinder([3]float32{x, base + y, z}, 0.34, 0.06, 10, hoop)
	}
	b.disc(x, base+0.6, z, 0.3, 10, [3]float32{0.22, 0.34, 0.42})
}

// addCampTable sets out a rough table with two stools.
func addCampTable(b *builder, x, z, yaw float32) {
	base := valleyGround(x, z)
	at := func(lx, ly, lz float32) [3]float32 {
		o := rotateY([3]float32{lx, ly, lz}, yaw)
		return [3]float32{x + o[0], base + o[1], z + o[2]}
	}
	wood := [3]float32{0.46, 0.32, 0.20}
	woodDark := [3]float32{0.32, 0.22, 0.14}
	b.box(at(0, 0.72, 0), [3]float32{1.5, 0.1, 0.85}, yaw, wood)
	for _, sx := range []float32{-1, 1} {
		for _, sz := range []float32{-1, 1} {
			b.box(at(sx*0.62, 0.35, sz*0.32), [3]float32{0.09, 0.7, 0.09}, yaw, woodDark)
		}
	}
	for _, side := range []float32{-1, 1} {
		b.box(at(side*1.15, 0.24, 0), [3]float32{0.34, 0.08, 0.34}, yaw, wood)
		for _, sx := range []float32{-1, 1} {
			for _, sz := range []float32{-1, 1} {
				b.box(at(side*1.15+sx*0.12, 0.11, sz*0.12), [3]float32{0.06, 0.24, 0.06}, yaw, woodDark)
			}
		}
	}
}

// addFlowers scatters small flower tufts over the open meadow.
func addFlowers(b *builder) {
	petals := [5][3]float32{
		{0.95, 0.93, 0.86}, {0.94, 0.80, 0.28}, {0.86, 0.52, 0.62},
		{0.62, 0.66, 0.92}, {0.78, 0.58, 0.86},
	}
	stem := [3]float32{0.34, 0.50, 0.24}
	for i, placed := 0, 0; placed < 140 && i < 900; i++ {
		x := (hash01(i*3+41)*2 - 1) * 130
		z := (hash01(i*5+53)*2 - 1) * 130
		if !ValleySpotFree(x, z, 2) {
			continue
		}
		col := petals[i%len(petals)]
		for k := 0; k < 4; k++ {
			fx := x + (hash01(i*7+k)-0.5)*1.1
			fz := z + (hash01(i*11+k)-0.5)*1.1
			fy := valleyGround(fx, fz)
			h := 0.18 + 0.12*hash01(i*13+k)
			b.cone(fx, fy, fz, 0.02, h, 3, stem)
			b.sphere(fx, fy+h+0.04, fz, 0.055, 2, 4, false,
				func(float32) [3]float32 { return col })
		}
		placed++
	}
}

// addWheel builds a vertical wheel whose axle runs along the local X axis.
func addWheel(b *builder, cx, cy, cz, radius, width, yaw float32, color [3]float32) {
	const seg = 12
	ring := func(a float64, side float32) [3]float32 {
		o := rotateY([3]float32{side * width / 2, float32(math.Cos(a)) * radius, float32(math.Sin(a)) * radius}, yaw)
		return [3]float32{cx + o[0], cy + o[1], cz + o[2]}
	}
	hub := func(side float32) [3]float32 {
		o := rotateY([3]float32{side * width / 2, 0, 0}, yaw)
		return [3]float32{cx + o[0], cy + o[1], cz + o[2]}
	}
	tread := shade(color, 0.72)
	for i := 0; i < seg; i++ {
		a0 := 2 * math.Pi * float64(i) / seg
		a1 := 2 * math.Pi * float64(i+1) / seg
		tentQuad(b, ring(a0, 1), ring(a1, 1), ring(a1, -1), ring(a0, -1), tread)
		tentTri(b, hub(1), ring(a0, 1), ring(a1, 1), color)
		tentTri(b, hub(-1), ring(a0, -1), ring(a1, -1), color)
	}
}

// addClothesline hangs a rope between two posts with a few cloths on it.
func addClothesline(b *builder, x, z, yaw float32) {
	base := valleyGround(x, z)
	at := func(lx, ly, lz float32) [3]float32 {
		o := rotateY([3]float32{lx, ly, lz}, yaw)
		return [3]float32{x + o[0], base + o[1], z + o[2]}
	}
	wood := [3]float32{0.36, 0.26, 0.16}
	rope := [3]float32{0.72, 0.68, 0.58}
	cloths := [3][3]float32{
		{0.78, 0.36, 0.32}, {0.34, 0.48, 0.58}, {0.88, 0.82, 0.70},
	}
	for _, side := range []float32{-1, 1} {
		b.box(at(side*1.75, 0.95, 0), [3]float32{0.11, 1.9, 0.11}, yaw, wood)
	}
	b.box(at(0, 1.82, 0), [3]float32{3.5, 0.035, 0.035}, yaw, rope)
	for i, x0 := range []float32{-1.0, 0.0, 0.95} {
		c := cloths[i%len(cloths)]
		// Hanging cloth: a double-sided quad in the plane of the rope.
		tentQuad(b, at(x0-0.28, 1.78, 0), at(x0+0.28, 1.78, 0),
			at(x0+0.28, 1.20, 0), at(x0-0.28, 1.20, 0), c)
	}
}

// addMotorcycle parks a low-poly bike: two wheels, a tank, a seat and a lamp.
func addMotorcycle(b, fire *builder, x, z, yaw float32) {
	base := valleyGround(x, z)
	at := func(lx, ly, lz float32) [3]float32 {
		o := rotateY([3]float32{lx, ly, lz}, yaw)
		return [3]float32{x + o[0], base + o[1], z + o[2]}
	}
	rubber := [3]float32{0.14, 0.14, 0.16}
	body := [3]float32{0.62, 0.18, 0.16}
	steel := [3]float32{0.55, 0.56, 0.58}
	seat := [3]float32{0.22, 0.18, 0.16}

	// Wheels sit with their axle across the bike, so the wheel plane runs along Z.
	for _, z0 := range []float32{-0.72, 0.72} {
		w := at(0, 0.35, z0)
		addWheel(b, w[0], w[1], w[2], 0.35, 0.12, yaw, rubber)
	}
	b.box(at(0, 0.72, -0.05), [3]float32{0.34, 0.26, 0.62}, yaw, body)
	b.box(at(0, 0.66, 0.42), [3]float32{0.30, 0.12, 0.55}, yaw, seat)
	b.box(at(0, 0.92, -0.58), [3]float32{0.72, 0.06, 0.06}, yaw, steel)
	for _, side := range []float32{-1, 1} {
		b.box(at(side*0.16, 0.66, -0.62), [3]float32{0.06, 0.62, 0.06}, yaw, steel)
	}
	b.box(at(0.2, 0.36, 0.42), [3]float32{0.05, 0.5, 0.05}, yaw, steel) // kickstand
	// Head lamp goes in the emissive batch.
	lamp := at(0, 0.9, -0.74)
	fire.sphere(lamp[0], lamp[1], lamp[2], 0.1, 3, 5, false,
		func(float32) [3]float32 { return [3]float32{1.0, 0.92, 0.62} })
}

// addCart parks a two-wheeled hand cart with a couple of crates in it.
func addCart(b *builder, x, z, yaw float32) {
	base := valleyGround(x, z)
	at := func(lx, ly, lz float32) [3]float32 {
		o := rotateY([3]float32{lx, ly, lz}, yaw)
		return [3]float32{x + o[0], base + o[1], z + o[2]}
	}
	wood := [3]float32{0.44, 0.31, 0.19}
	woodDark := [3]float32{0.30, 0.21, 0.13}
	for _, side := range []float32{-1, 1} {
		w := at(side*0.72, 0.42, 0.25)
		addWheel(b, w[0], w[1], w[2], 0.42, 0.1, yaw, woodDark)
	}
	b.box(at(0, 0.62, 0.25), [3]float32{1.35, 0.14, 1.9}, yaw, wood)
	for _, side := range []float32{-1, 1} {
		b.box(at(side*0.66, 0.80, 0.25), [3]float32{0.08, 0.3, 1.9}, yaw, wood)
	}
	b.box(at(0, 0.80, 1.16), [3]float32{1.35, 0.3, 0.08}, yaw, wood)
	for _, side := range []float32{-1, 1} {
		b.box(at(side*0.4, 0.58, -0.95), [3]float32{0.07, 0.07, 1.0}, yaw, woodDark) // shafts
	}
	b.box(at(-0.25, 0.86, 0.2), [3]float32{0.5, 0.42, 0.5}, yaw, [3]float32{0.55, 0.44, 0.26})
	b.box(at(0.3, 0.82, 0.55), [3]float32{0.42, 0.34, 0.42}, yaw, [3]float32{0.48, 0.40, 0.24})
}

// addCampLantern plants a post with a warm lamp on top. The glow goes into the
// emissive batch, the post stays lit.
func addCampLantern(b, fire *builder, x, z float32) {
	base := valleyGround(x, z)
	b.box([3]float32{x, base + 0.62, z}, [3]float32{0.09, 1.24, 0.09}, 0, [3]float32{0.30, 0.22, 0.14})
	b.box([3]float32{x, base + 1.26, z}, [3]float32{0.26, 0.05, 0.26}, 0, [3]float32{0.30, 0.22, 0.14})
	fire.box([3]float32{x, base + 1.40, z}, [3]float32{0.18, 0.24, 0.18}, 0, [3]float32{1.0, 0.86, 0.52})
	fire.sphere(x, base+1.40, z, 0.13, 3, 5, false,
		func(float32) [3]float32 { return [3]float32{1.0, 0.90, 0.60} })
}

// addCampfire builds the stone ring, the crossed logs and the flames. Flames go
// into their own emissive builder because the valley part is plain lit geometry.
func addCampfire(b, fire *builder, x, z float32) {
	base := valleyGround(x, z)
	ember := [3]float32{0.55, 0.22, 0.10}
	for i := 0; i < 9; i++ {
		a := 2 * math.Pi * float64(i) / 9
		sx := x + sinf(float32(a))*0.74
		sz := z + cosf(float32(a))*0.74
		b.sphere(sx, base+0.1, sz, 0.19, 3, 5, false,
			func(float32) [3]float32 { return [3]float32{0.46, 0.45, 0.43} })
	}
	// Logs laid across each other, plus the glowing embers under them.
	for i, yaw := range []float32{0.3, 1.35, 2.4} {
		b.box([3]float32{x, base + 0.17 + float32(i)*0.05, z}, [3]float32{1.25, 0.14, 0.14}, yaw, [3]float32{0.32, 0.22, 0.14})
	}
	fire.disc(x, base+0.06, z, 0.52, 10, ember)
	fire.cone(x, base+0.1, z, 0.36, 1.0, 6, [3]float32{0.95, 0.48, 0.14})
	fire.cone(x, base+0.24, z, 0.24, 0.72, 6, [3]float32{0.98, 0.72, 0.24})
	fire.cone(x, base+0.36, z, 0.12, 0.44, 5, [3]float32{1.0, 0.92, 0.66})
}

// ValleySpotFree reports whether (x, z) is open meadow: inside the floor, off
// the lake, the footpath and the tent camp. Used for animal grazing spots.
func ValleySpotFree(x, z, margin float32) bool {
	if hypotf(x, z+8) > valleyRadius-margin {
		return false
	}
	if hypotf(x-lakeCX, z-lakeCZ) < lakeDipR+margin {
		return false
	}
	if pathDist(x, z) < 3.5 {
		return false
	}
	if nearCamp(x, z, 8+margin) {
		return false
	}
	return true
}

// addSheep builds one sheep: a woolly body, dark head and four little legs.
func addSheep(b *builder, x, z, yaw float32) {
	base := valleyGround(x, z)
	fwd := rotateY([3]float32{0, 0, 0.62}, yaw)
	wool := [3]float32{0.93, 0.91, 0.86}
	dark := [3]float32{0.24, 0.22, 0.20}
	legs := [][2]float32{{0.3, 0.34}, {-0.3, 0.34}, {0.3, -0.34}, {-0.3, -0.34}}
	for _, l := range legs {
		off := rotateY([3]float32{l[0], 0, l[1]}, yaw)
		b.box([3]float32{x + off[0], base + 0.28, z + off[2]}, [3]float32{0.13, 0.56, 0.13}, yaw, dark)
	}
	b.sphere(x, base+0.82, z, 0.46, 4, 7, false, func(float32) [3]float32 { return wool })
	b.sphere(x+fwd[0], base+0.95, z+fwd[2], 0.24, 4, 6, false, func(float32) [3]float32 { return dark })
	for _, side := range []float32{-1, 1} {
		ear := rotateY([3]float32{side * 0.2, 0, 0.05}, yaw)
		b.sphere(x+fwd[0]+ear[0], base+1.06, z+fwd[2]+ear[2], 0.09, 3, 5, false,
			func(float32) [3]float32 { return [3]float32{0.72, 0.68, 0.62} })
	}
	back := rotateY([3]float32{0, 0, -0.5}, yaw)
	b.sphere(x+back[0], base+0.9, z+back[2], 0.14, 3, 5, false, func(float32) [3]float32 { return wool })
}

// addSquirrel builds one squirrel: a small body with a big curling tail.
func addSquirrel(b *builder, x, z, yaw float32) {
	base := valleyGround(x, z)
	fur := [3]float32{0.58, 0.36, 0.20}
	belly := [3]float32{0.78, 0.60, 0.40}
	fwd := rotateY([3]float32{0, 0, 0.24}, yaw)
	back := rotateY([3]float32{0, 0, -0.2}, yaw)
	b.sphere(x, base+0.24, z, 0.21, 3, 6, false, func(float32) [3]float32 { return fur })
	b.sphere(x+fwd[0], base+0.42, z+fwd[2], 0.14, 3, 6, false, func(float32) [3]float32 { return belly })
	// Tail: three blobs climbing behind the body.
	tail := [][3]float32{{-0.24, 0.34, 0.17}, {-0.38, 0.52, 0.14}, {-0.44, 0.70, 0.10}}
	for _, t := range tail {
		off := rotateY([3]float32{0, 0, t[0]}, yaw)
		b.sphere(x+off[0], base+t[1], z+off[2], t[2], 3, 6, false,
			func(float32) [3]float32 { return [3]float32{0.66, 0.44, 0.26} })
	}
	b.sphere(x+back[0]*0.5, base+0.52, z+back[2]*0.5, 0.05, 2, 4, false,
		func(float32) [3]float32 { return [3]float32{0.18, 0.14, 0.12} })
}

// addLakeGrass plants grass tufts and reeds along the shoreline.
func addLakeGrass(b *builder) {
	grass := [3]float32{0.30, 0.47, 0.22}
	reed := [3]float32{0.34, 0.42, 0.24}
	head := [3]float32{0.42, 0.30, 0.18}
	water := lakeWaterY()
	for i := 0; i < 220; i++ {
		a := 2 * math.Pi * float64(hash01(i*7+3))
		r := lakeWaterR()*0.8 + (lakeDipR-lakeWaterR()*0.8)*hash01(i*11+5)
		x := lakeCX + sinf(float32(a))*r
		z := lakeCZ + cosf(float32(a))*r
		h := valleyGround(x, z)
		if h < water-0.4 || h > water+2.2 {
			continue // only the band where the shore meets the water
		}
		if hash01(i*13+7) < 0.55 {
			for blade := 0; blade < 4; blade++ {
				bx := x + (hash01(i*17+blade)-0.5)*0.5
				bz := z + (hash01(i*19+blade)-0.5)*0.5
				bh := 0.35 + 0.35*hash01(i*23+blade)
				b.cone(bx, valleyGround(bx, bz), bz, 0.07, bh, 4, shade(grass, 0.9+0.2*hash01(i+blade)))
			}
			continue
		}
		// Reeds: thin stalks with a brown seed head.
		for stalk := 0; stalk < 3; stalk++ {
			bx := x + (hash01(i*29+stalk)-0.5)*0.6
			bz := z + (hash01(i*31+stalk)-0.5)*0.6
			bh := 0.9 + 0.5*hash01(i*37+stalk)
			by := valleyGround(bx, bz)
			b.cylinder([3]float32{bx, by + bh/2, bz}, 0.035, bh, 4, reed)
			b.cylinder([3]float32{bx, by + bh + 0.07, bz}, 0.075, 0.16, 4, head)
		}
	}
}

// tentQuad / tentTri emit both windings: a tent is a thin shell that has to read
// from every side, and the interior shows through the open door.
func tentQuad(b *builder, p0, p1, p2, p3 [3]float32, c [3]float32) {
	b.quad(p0, p1, p2, p3, c)
	b.quad(p0, p3, p2, p1, c)
}

func tentTri(b *builder, p0, p1, p2 [3]float32, c [3]float32) {
	b.tri(p0, p1, p2, c)
	b.tri(p0, p2, p1, c)
}

// addTent builds one canvas tent: kind 0 is a ridge tent, 1 a bell tent and 2 a
// cone teepee.
func addTent(b *builder, x, z float32, yaw float32, kind, seed int) {
	base := valleyGround(x, z)
	canvas := lerp3([3]float32{0.84, 0.80, 0.70}, [3]float32{0.95, 0.92, 0.84}, hash01(seed*17+5))
	trim := tentTrims[seed%len(tentTrims)]
	at := func(lx, ly, lz float32) [3]float32 {
		o := rotateY([3]float32{lx, ly, lz}, yaw)
		return [3]float32{x + o[0], base + o[1], z + o[2]}
	}

	switch kind {
	case 0: // ridge tent
		const w, l, h float32 = 1.25, 1.6, 1.9
		tentQuad(b, at(-w, 0, -l), at(-w, 0, l), at(0, h, l), at(0, h, -l), canvas)
		tentQuad(b, at(w, 0, -l), at(0, h, -l), at(0, h, l), at(w, 0, l), canvas)
		tentTri(b, at(w, 0, -l), at(-w, 0, -l), at(0, h, -l), canvas)
		tentTri(b, at(w, 0, l), at(0, h, l), at(-w, 0, l), canvas)
		// Door flap, hung slightly proud of the front face.
		tentTri(b, at(0.58, 0, -l-0.02), at(-0.58, 0, -l-0.02), at(0, 1.45, -l-0.02), levelColors.woodDark)
		// Ridge pole sticking out at both ends, plus a canvas skirt in trim.
		b.box(at(0, h+0.04, 0), [3]float32{0.07, 0.07, 2*l + 0.5}, yaw, levelColors.woodDark)
		b.box(at(0, 0.07, 0), [3]float32{2*w + 0.12, 0.14, 2*l + 0.12}, yaw, trim)
		tentFlag(b, at(0, h+0.08, -l-0.25), yaw, trim)

	case 1: // bell tent: canvas drum with a cone roof
		const r, skirt, roofH float32 = 1.45, 0.95, 1.0
		b.cylinder([3]float32{x, base + skirt/2, z}, r, skirt, 9, canvas)
		b.cone(x, base+skirt, z, r*1.03, roofH, 9, canvas)
		b.cylinder([3]float32{x, base + skirt, z}, r*1.04, 0.13, 9, trim)
		// Doorway: a dark panel facing the camp.
		b.box(at(0, 0.55, -r*0.99), [3]float32{0.8, 1.05, 0.06}, yaw, levelColors.woodDark)
		tentFlag(b, at(0, skirt+roofH+0.02, 0), yaw, trim)

	case 2: // teepee
		b.cone(x, base, z, 1.5, 2.5, 9, canvas)
		b.cone(x, base+2.05, z, 0.38, 0.55, 6, levelColors.woodDark)
		b.cylinder([3]float32{x, base + 0.07, z}, 1.52, 0.14, 9, trim)
		tentFlag(b, at(0, 2.62, 0), yaw, trim)
	}
}

// tentFlag plants a small pennant on a stick so the camp reads at a distance.
func tentFlag(b *builder, top [3]float32, yaw float32, color [3]float32) {
	const poleH float32 = 0.75
	b.box([3]float32{top[0], top[1] + poleH/2, top[2]}, [3]float32{0.045, poleH, 0.045}, yaw, levelColors.woodDark)
	base := [3]float32{top[0], top[1] + poleH, top[2]}
	dir := rotateY([3]float32{0.6, 0, 0}, yaw)
	low := [3]float32{base[0], base[1] - 0.36, base[2]}
	tip := [3]float32{base[0] + dir[0], base[1] - 0.06, base[2] + dir[2]}
	tentTri(b, base, low, tip, color)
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
