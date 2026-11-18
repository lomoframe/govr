package scene

// Animals are authored at the origin facing -Z with their feet on y=0, as two
// parts: a body and a head. Keeping the head separate lets the runtime pitch it
// down to graze, which is most of what makes a sheep read as alive.
//
// The first version of the sheep was a single big sphere with stubby legs and it
// looked like a turtle, so the body here is deliberately longer than it is tall
// with four clear legs and a woolly lumpy back.

// Critter is one animal mesh, ready to be uploaded by the renderer.
type Critter struct {
	Name string
	Body Part
	Head Part
	// Pivot is where the head hinges, in the body's local space.
	Pivot [3]float32
	// WingL and WingR are optional: flying critters flap them about WingPivot,
	// which sits on the body axis so both wings rotate around it.
	WingL, WingR Part
	WingPivot    [3]float32
	// Legs are optional: four upper legs hinged at Hips in body space, swung
	// fore/aft by CritterDraw.Gait. The horse needs them; the small animals bake
	// their legs into the body.
	Legs [4]Part
	Hips [4][3]float32
}

// SheepMesh builds a sheep about 1.35 m long and 1.15 m tall.
func SheepMesh() Critter {
	var body, head builder
	wool := [3]float32{0.93, 0.91, 0.86}
	woolDim := [3]float32{0.84, 0.82, 0.77}
	leg := [3]float32{0.24, 0.22, 0.20}
	face := [3]float32{0.27, 0.24, 0.21}

	// Four legs standing clear of the fleece.
	for _, lx := range []float32{-0.26, 0.26} {
		for _, lz := range []float32{-0.38, 0.38} {
			body.box([3]float32{lx, 0.3, lz}, [3]float32{0.11, 0.6, 0.11}, 0, leg)
		}
	}
	// Fleece: three lumps along the spine plus a few on top, so the silhouette
	// is bumpy instead of a smooth ball.
	for _, s := range []struct {
		x, y, z, r float32
	}{
		{0, 0.78, 0.34, 0.40},
		{0, 0.80, 0.00, 0.45},
		{0, 0.82, -0.34, 0.40},
		{0, 1.06, -0.06, 0.30},
		{0.22, 1.00, 0.20, 0.26},
		{-0.22, 1.00, 0.20, 0.26},
	} {
		c := wool
		if s.y < 0.9 {
			c = woolDim
		}
		body.sphere(s.x, s.y, s.z, s.r, 4, 7, false, func(float32) [3]float32 { return c })
	}
	body.sphere(0, 0.74, 0.72, 0.13, 3, 5, false, func(float32) [3]float32 { return wool })

	// Head in its own mesh, positioned so the pivot sits at the neck.
	const px, py, pz = 0, 0.88, -0.56
	head.sphere(0, 0.04, -0.10, 0.20, 4, 6, false, func(float32) [3]float32 { return face })
	head.sphere(0, -0.02, -0.28, 0.13, 3, 6, false, func(float32) [3]float32 { return face })
	for _, side := range []float32{-1, 1} {
		head.sphere(side*0.19, 0.10, -0.02, 0.075, 3, 5, false,
			func(float32) [3]float32 { return wool })
	}
	head.sphere(0, 0.16, -0.04, 0.16, 3, 6, false, func(float32) [3]float32 { return wool })

	// Move the head geometry into body space one last time so both parts share
	// one coordinate system; the renderer pivots it around Pivot.
	head.shift(px, py, pz)

	return Critter{
		Name:  "sheep",
		Body:  body.mesh([4]float32{1, 1, 1, 1}, 0, false),
		Head:  head.mesh([4]float32{1, 1, 1, 1}, 0, false),
		Pivot: [3]float32{px, py, pz},
	}
}

// SquirrelMesh builds a squirrel about 0.55 m tall including the tail.
func SquirrelMesh() Critter {
	var body, head builder
	fur := [3]float32{0.58, 0.36, 0.20}
	light := [3]float32{0.80, 0.62, 0.42}
	dark := [3]float32{0.20, 0.15, 0.12}

	for _, lx := range []float32{-0.11, 0.11} {
		for _, lz := range []float32{-0.12, 0.10} {
			body.box([3]float32{lx, 0.09, lz}, [3]float32{0.06, 0.18, 0.06}, 0, dark)
		}
	}
	body.sphere(0, 0.26, 0.02, 0.20, 4, 6, false, func(float32) [3]float32 { return fur })
	body.sphere(0, 0.24, -0.12, 0.15, 3, 6, false, func(float32) [3]float32 { return light })
	// Tail: blobs curling up behind the back.
	for _, t := range []struct{ y, z, r float32 }{
		{0.42, 0.22, 0.16}, {0.58, 0.30, 0.15}, {0.72, 0.34, 0.12}, {0.84, 0.33, 0.09},
	} {
		body.sphere(0, t.y, t.z, t.r, 3, 6, false,
			func(float32) [3]float32 { return [3]float32{0.66, 0.44, 0.26} })
	}

	const px, py, pz = 0, 0.38, -0.12
	head.sphere(0, 0.02, -0.04, 0.13, 3, 6, false, func(float32) [3]float32 { return fur })
	head.sphere(0, -0.01, -0.15, 0.07, 3, 5, false, func(float32) [3]float32 { return light })
	head.sphere(0, 0.0, -0.20, 0.03, 2, 4, false, func(float32) [3]float32 { return dark })
	for _, side := range []float32{-1, 1} {
		head.sphere(side*0.08, 0.11, -0.02, 0.045, 2, 4, false,
			func(float32) [3]float32 { return fur })
	}
	head.shift(px, py, pz)

	return Critter{
		Name:  "squirrel",
		Body:  body.mesh([4]float32{1, 1, 1, 1}, 0, false),
		Head:  head.mesh([4]float32{1, 1, 1, 1}, 0, false),
		Pivot: [3]float32{px, py, pz},
	}
}

// RabbitMesh builds a rabbit: a long low body, a small head with two upright
// ears and a bob tail. It hops rather than walks, which the runtime drives.
func RabbitMesh() Critter {
	var body, head builder
	fur := [3]float32{0.72, 0.63, 0.54}
	light := [3]float32{0.86, 0.80, 0.72}
	dark := [3]float32{0.30, 0.24, 0.20}

	for _, lx := range []float32{-0.09, 0.09} {
		for _, lz := range []float32{-0.10, 0.16} {
			body.box([3]float32{lx, 0.08, lz}, [3]float32{0.06, 0.16, 0.06}, 0, fur)
		}
	}
	body.sphere(0, 0.21, 0.14, 0.15, 3, 6, false, func(float32) [3]float32 { return fur })
	body.sphere(0, 0.23, -0.02, 0.16, 4, 6, false, func(float32) [3]float32 { return fur })
	body.sphere(0, 0.18, -0.02, 0.12, 3, 6, false, func(float32) [3]float32 { return light })
	body.sphere(0, 0.24, 0.30, 0.07, 2, 4, false, func(float32) [3]float32 { return light })

	const px, py, pz = 0, 0.30, -0.14
	head.sphere(0, 0.0, -0.06, 0.11, 3, 6, false, func(float32) [3]float32 { return fur })
	head.sphere(0, -0.03, -0.15, 0.06, 2, 5, false, func(float32) [3]float32 { return light })
	head.sphere(0, -0.02, -0.19, 0.025, 2, 4, false, func(float32) [3]float32 { return dark })
	// Ears: two long blades standing up, the thing that says "rabbit".
	for _, side := range []float32{-1, 1} {
		head.box([3]float32{side * 0.06, 0.20, -0.02}, [3]float32{0.055, 0.34, 0.05}, 0, fur)
		head.box([3]float32{side * 0.06, 0.20, -0.045}, [3]float32{0.03, 0.28, 0.02}, 0, light)
	}
	head.shift(px, py, pz)

	return Critter{
		Name:  "rabbit",
		Body:  body.mesh([4]float32{1, 1, 1, 1}, 0, false),
		Head:  head.mesh([4]float32{1, 1, 1, 1}, 0, false),
		Pivot: [3]float32{px, py, pz},
	}
}

// flyerScale shrinks the shore insects to half the size they are authored at:
// at valley scale a life-size butterfly looked like a kite hanging over the
// reeds.
const flyerScale float32 = 0.5

// ButterflyMesh builds a butterfly about 0.28 m across: a slim body, two
// antennae and a pair of four-lobed wings that flap around the body axis.
func ButterflyMesh() Critter {
	var body, head, left, right builder
	chitin := [3]float32{0.22, 0.18, 0.16}
	wingMain := [3]float32{0.92, 0.52, 0.22}
	wingTip := [3]float32{0.86, 0.34, 0.30}

	body.box([3]float32{0, 0, 0}, [3]float32{0.055, 0.05, 0.26}, 0, chitin)
	head.sphere(0, 0.01, -0.15, 0.045, 2, 5, false, func(float32) [3]float32 { return chitin })
	for _, side := range []float32{-1, 1} {
		head.box([3]float32{side * 0.04, 0.07, -0.19}, [3]float32{0.015, 0.09, 0.015}, 0, chitin)
	}

	// Wings lie flat in the XZ plane so a roll about Z lifts them.
	for _, side := range []float32{-1, 1} {
		w := &left
		if side < 0 {
			w = &right
		}
		// Fore wing: long, swept back a little.
		tentQuad(w,
			[3]float32{side * 0.02, 0, -0.06},
			[3]float32{side * 0.30, 0, -0.14},
			[3]float32{side * 0.30, 0, 0.02},
			[3]float32{side * 0.03, 0, 0.05}, wingMain)
		// Hind wing: shorter lobe behind it.
		tentQuad(w,
			[3]float32{side * 0.03, 0, 0.04},
			[3]float32{side * 0.24, 0, 0.06},
			[3]float32{side * 0.20, 0, 0.20},
			[3]float32{side * 0.03, 0, 0.14}, wingTip)
	}

	body.scale(flyerScale)
	head.scale(flyerScale)
	left.scale(flyerScale)
	right.scale(flyerScale)

	return Critter{
		Name:      "butterfly",
		Body:      body.mesh([4]float32{1, 1, 1, 1}, 0, false),
		Head:      head.mesh([4]float32{1, 1, 1, 1}, 0, false),
		Pivot:     [3]float32{0, 0.01 * flyerScale, -0.15 * flyerScale},
		WingL:     left.mesh([4]float32{1, 1, 1, 1}, 0, false),
		WingR:     right.mesh([4]float32{1, 1, 1, 1}, 0, false),
		WingPivot: [3]float32{0, 0, 0.02 * flyerScale},
	}
}

// DragonflyMesh builds a dragonfly about 0.45 m long with two pairs of long
// wings: the shape is thin and angular so it reads even at a distance.
func DragonflyMesh() Critter {
	var body, head, left, right builder
	shell := [3]float32{0.24, 0.52, 0.56}
	eye := [3]float32{0.16, 0.22, 0.20}
	wing := [3]float32{0.90, 0.94, 0.96}

	body.box([3]float32{0, 0, -0.12}, [3]float32{0.07, 0.07, 0.36}, 0, shell)
	body.box([3]float32{0, 0, 0.24}, [3]float32{0.045, 0.045, 0.42}, 0, shade(shell, 0.85))
	head.sphere(0, 0.01, -0.32, 0.07, 3, 6, false, func(float32) [3]float32 { return eye })
	head.sphere(0, 0.02, -0.30, 0.05, 2, 5, false, func(float32) [3]float32 { return shade(eye, 1.3) })

	for _, side := range []float32{-1, 1} {
		w := &left
		if side < 0 {
			w = &right
		}
		// Fore and hind wings, both long and narrow.
		tentQuad(w,
			[3]float32{side * 0.02, 0.01, -0.16},
			[3]float32{side * 0.44, 0.01, -0.20},
			[3]float32{side * 0.44, 0.01, -0.08},
			[3]float32{side * 0.02, 0.01, -0.06}, wing)
		tentQuad(w,
			[3]float32{side * 0.02, 0.01, 0.02},
			[3]float32{side * 0.40, 0.01, 0.00},
			[3]float32{side * 0.40, 0.01, 0.10},
			[3]float32{side * 0.02, 0.01, 0.10}, shade(wing, 0.95))
	}

	body.scale(flyerScale)
	head.scale(flyerScale)
	left.scale(flyerScale)
	right.scale(flyerScale)

	return Critter{
		Name:      "dragonfly",
		Body:      body.mesh([4]float32{1, 1, 1, 1}, 0, false),
		Head:      head.mesh([4]float32{1, 1, 1, 1}, 0, false),
		Pivot:     [3]float32{0, 0.01 * flyerScale, -0.32 * flyerScale},
		WingL:     left.mesh([4]float32{1, 1, 1, 1}, 0, false),
		WingR:     right.mesh([4]float32{1, 1, 1, 1}, 0, false),
		WingPivot: [3]float32{0, 0.01 * flyerScale, -0.06 * flyerScale},
	}
}
