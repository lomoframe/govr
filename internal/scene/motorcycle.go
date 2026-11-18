package scene

import "math"

// The drivable motorcycle parked on the meadow below the east gate. It is
// authored at the origin facing -Z with the tyres on y = 0, so the runtime can
// place it with one matrix (position, yaw and the cornering lean).
//
// The camps still build carts, benches and lanterns; the bike used to be one of
// their random props, but a baked bike you cannot ride reads as a bug, so the
// only motorcycle in the world is this one.

// MotorcycleSpawn is where the bike waits: on the grass a few metres from the
// spot a player lands when they walk out of the east gate.
func MotorcycleSpawn() (x, z, yaw float32) {
	return 13, -3, -math.Pi / 2 // heading east, out across the meadow
}

// MotorcycleMesh builds the bike as a runtime prop: two spoked wheels, a tank,
// a stepped seat, a fork and handlebars, mudguards and a headlamp.
func MotorcycleMesh() Part {
	var b builder
	rubber := [3]float32{0.13, 0.13, 0.15}
	body := [3]float32{0.60, 0.17, 0.15}
	steel := [3]float32{0.58, 0.59, 0.62}
	darkSteel := [3]float32{0.34, 0.35, 0.38}
	seat := [3]float32{0.20, 0.16, 0.14}
	glass := [3]float32{1.00, 0.93, 0.66}
	red := [3]float32{0.82, 0.16, 0.12}

	// Wheels: axle across X, wheel plane running along Z.
	for _, z0 := range []float32{-0.72, 0.72} {
		addWheel(&b, 0, 0.35, z0, 0.35, 0.12, 0, rubber)
		// Hub cap so the wheel does not read as a black disc.
		b.cylinder([3]float32{0, 0.35, z0}, 0.11, 0.14, 6, steel)
	}
	// Mudguards hug the top of each wheel.
	b.box([3]float32{0, 0.76, -0.70}, [3]float32{0.18, 0.06, 0.52}, 0, body)
	b.box([3]float32{0, 0.74, 0.72}, [3]float32{0.18, 0.06, 0.44}, 0, body)

	// Frame and engine block.
	b.box([3]float32{0, 0.50, 0.05}, [3]float32{0.18, 0.16, 1.10}, 0, darkSteel)
	b.box([3]float32{0, 0.52, -0.08}, [3]float32{0.30, 0.26, 0.34}, 0, steel)

	// Tank in front of the seat, seat behind it.
	b.box([3]float32{0, 0.78, -0.28}, [3]float32{0.38, 0.28, 0.52}, 0, body)
	b.box([3]float32{0, 0.72, 0.30}, [3]float32{0.32, 0.13, 0.62}, 0, seat)
	b.box([3]float32{0, 0.80, 0.44}, [3]float32{0.26, 0.09, 0.24}, 0, seat)

	// Front fork rakes forward from the steering head to the axle.
	b.box([3]float32{0, 0.62, -0.63}, [3]float32{0.07, 0.62, 0.07}, 0, steel)
	for _, side := range []float32{-1, 1} {
		b.box([3]float32{side * 0.13, 0.62, -0.66}, [3]float32{0.05, 0.60, 0.05}, 0, steel)
	}
	// Handlebar across the top, with grips and a small dash.
	b.box([3]float32{0, 0.97, -0.52}, [3]float32{0.76, 0.05, 0.05}, 0, steel)
	for _, side := range []float32{-1, 1} {
		b.box([3]float32{side * 0.36, 0.97, -0.52}, [3]float32{0.10, 0.07, 0.07}, 0, seat)
	}
	b.box([3]float32{0, 1.02, -0.55}, [3]float32{0.16, 0.10, 0.06}, 0, glass)

	// Headlamp, tail light and exhaust.
	b.sphere(0, 0.88, -0.78, 0.11, 3, 6, false, func(float32) [3]float32 { return glass })
	b.box([3]float32{0, 0.62, 0.88}, [3]float32{0.12, 0.08, 0.06}, 0, red)
	b.box([3]float32{0.20, 0.40, 0.45}, [3]float32{0.08, 0.08, 0.70}, 0, steel)

	return b.mesh([4]float32{1, 1, 1, 1}, 0, false)
}
