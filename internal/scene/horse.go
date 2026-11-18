package scene

// Horse: about 2.2 m long and 1.75 m at the withers, authored facing -Z with
// its hooves on y=0. The four legs are separate meshes hinged at the hips so the
// runtime can swing them; the head is a separate mesh hinged at the neck so it
// can drop to graze or stretch out in a gallop. A saddle is part of the body:
// the player can glide down onto the back and ride.

// HorseMesh builds the chestnut horse used for riding.
func HorseMesh() Critter {
	var body, head builder
	var legs [4]builder
	coat := [3]float32{0.93, 0.92, 0.88}
	coatDark := [3]float32{0.82, 0.81, 0.78}
	mane := [3]float32{0.88, 0.87, 0.83}
	sock := [3]float32{0.98, 0.98, 0.96}
	muzzle := [3]float32{0.82, 0.72, 0.70}
	saddle := [3]float32{0.62, 0.13, 0.10}
	leather := [3]float32{0.33, 0.20, 0.12}
	hoof := [3]float32{0.18, 0.16, 0.15}

	// Barrel: a long body with chest, rump and belly bulges.
	body.box([3]float32{0, 1.18, 0.02}, [3]float32{0.42, 0.36, 0.86}, 0, coat)
	body.sphere(0, 1.20, -0.80, 0.46, 4, 7, false, func(float32) [3]float32 { return coat })
	body.sphere(0, 1.18, 0.82, 0.44, 4, 7, false, func(float32) [3]float32 { return coat })
	body.sphere(0, 1.14, 0.02, 0.42, 4, 7, false, func(float32) [3]float32 { return coatDark })
	body.sphere(0, 1.34, -0.42, 0.40, 4, 7, false, func(float32) [3]float32 { return coat })

	// Neck rising to the head, with a dark mane along its crest.
	for _, n := range []struct{ y, z, r float32 }{
		{1.46, -1.00, 0.30}, {1.62, -1.14, 0.27}, {1.77, -1.27, 0.24},
	} {
		body.sphere(0, n.y, n.z, n.r, 4, 6, false, func(float32) [3]float32 { return coat })
	}
	for _, m := range []struct{ y, z float32 }{
		{1.72, -1.02}, {1.86, -1.18}, {1.97, -1.33},
	} {
		body.box([3]float32{0, m.y, m.z}, [3]float32{0.06, 0.13, 0.14}, 0, mane)
	}
	// Tail hanging off the rump.
	for _, t := range []struct{ y, z, r float32 }{
		{1.40, 1.18, 0.12}, {1.12, 1.30, 0.10}, {0.84, 1.34, 0.08}, {0.62, 1.30, 0.06},
	} {
		body.sphere(0, t.y, t.z, t.r, 3, 5, false, func(float32) [3]float32 { return mane })
	}

	// Saddle: a pale pad under a red seat, sitting on the back.
	body.box([3]float32{0, 1.55, 0.02}, [3]float32{0.40, 0.05, 0.46}, 0, sock)
	body.box([3]float32{0, 1.61, 0.02}, [3]float32{0.30, 0.06, 0.34}, 0, saddle)
	body.box([3]float32{0, 1.68, 0.24}, [3]float32{0.22, 0.06, 0.07}, 0, leather)
	for _, side := range []float32{-1, 1} {
		body.box([3]float32{side * 0.36, 1.42, 0.02}, [3]float32{0.03, 0.16, 0.03}, 0, leather)
	}

	// Head in its own mesh, hinged at the top of the neck.
	const px, py, pz = 0, 1.80, -1.30
	head.sphere(0, 0.06, -0.10, 0.22, 4, 6, false, func(float32) [3]float32 { return coat })
	head.box([3]float32{0, -0.10, -0.34}, [3]float32{0.14, 0.14, 0.26}, 0, coat)
	head.sphere(0, -0.20, -0.58, 0.13, 3, 5, false, func(float32) [3]float32 { return muzzle })
	head.box([3]float32{0, -0.08, -0.40}, [3]float32{0.035, 0.10, 0.20}, 0, sock) // blaze
	for _, side := range []float32{-1, 1} {
		head.box([3]float32{side * 0.10, 0.26, -0.05}, [3]float32{0.045, 0.15, 0.05}, 0, coat)
		head.sphere(side*0.17, 0.09, -0.18, 0.04, 2, 4, false,
			func(float32) [3]float32 { return [3]float32{0.08, 0.06, 0.05} })
	}
	head.shift(px, py, pz)

	// Legs: authored around each hip at (0,0,0), hanging to y=-1.12 so the hooves
	// touch the ground when the hip sits at 1.12 m.
	hips := [4][3]float32{
		{-0.30, 1.12, -0.62}, {0.30, 1.12, -0.62},
		{-0.32, 1.12, 0.72}, {0.32, 1.12, 0.72},
	}
	for i := range legs {
		l := &legs[i]
		lower := coat
		if i < 2 {
			lower = sock // white socks on the front legs
		}
		// Three overlapping segments so the leg reads as one limb from the hip to
		// the hoof instead of a set of floating blocks.
		l.box([3]float32{0, -0.34, 0}, [3]float32{0.14, 0.34, 0.15}, 0, coat)
		l.box([3]float32{0, -0.78, 0}, [3]float32{0.11, 0.20, 0.12}, 0, lower)
		l.box([3]float32{0, -1.02, -0.01}, [3]float32{0.13, 0.08, 0.15}, 0, hoof)
	}

	meshes := [4]Part{}
	for i := range legs {
		meshes[i] = legs[i].mesh([4]float32{1, 1, 1, 1}, 0, false)
	}

	return Critter{
		Name:  "horse",
		Body:  body.mesh([4]float32{1, 1, 1, 1}, 0, false),
		Head:  head.mesh([4]float32{1, 1, 1, 1}, 0, false),
		Pivot: [3]float32{px, py, pz},
		Legs:  meshes,
		Hips:  hips,
	}
}
