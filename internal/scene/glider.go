package scene

// GliderMesh is the paraglider canopy carried above the player while gliding.
// It is authored with the player's feet at the origin. The canopy is a real
// curved shell (not a flat billboard): its front edge is low enough to enter a
// level view, and the spanwise/depth camber gives the underside enough area to
// be seen while looking forward.
func GliderMesh() Part {
	var g builder
	canopyQuadC := func(p0, p1, p2, p3 [3]float32, c0, c1, c2, c3 [3]float32) {
		g.quadC(p0, p1, p2, p3, c0, c1, c2, c3)
	}
	canopyQuad := func(p0, p1, p2, p3 [3]float32, c [3]float32) {
		g.quad(p0, p1, p2, p3, c)
	}

	red := [3]float32{0.94, 0.16, 0.12}
	orange := [3]float32{1.00, 0.48, 0.06}
	yellow := [3]float32{1.00, 0.86, 0.16}
	teal := [3]float32{0.05, 0.72, 0.62}
	sky := [3]float32{0.16, 0.55, 0.92}
	violet := [3]float32{0.48, 0.22, 0.86}
	cream := [3]float32{1.00, 0.95, 0.80}
	colors := [][3]float32{red, orange, yellow, cream, teal, sky, violet}

	const half = 2.0
	const depth = 1.5
	const cols = 10
	const rows = 4
	const zFront = 0.45

	for r := 0; r < rows; r++ {
		v0 := float32(r) / rows
		v1 := float32(r+1) / rows
		z0 := zFront - depth*v0
		z1 := zFront - depth*v1
		for i := 0; i < cols; i++ {
			u0 := -1 + 2*float32(i)/cols
			u1 := -1 + 2*float32(i+1)/cols
			x0, x1 := half*u0, half*u1
			// Low at the rim/front, high over the middle: the underside is a
			// broad bowl rather than a line at eye level.
			y0 := 2.00 + 0.58*(1-u0*u0)*(1-0.55*(2*v0-1)*(2*v0-1))
			y1 := 2.00 + 0.58*(1-u1*u1)*(1-0.55*(2*v0-1)*(2*v0-1))
			yb0 := 2.00 + 0.58*(1-u0*u0)*(1-0.55*(2*v1-1)*(2*v1-1))
			yb1 := 2.00 + 0.58*(1-u1*u1)*(1-0.55*(2*v1-1)*(2*v1-1))
			c0, c1 := colors[(i+r)%len(colors)], colors[(i+r+1)%len(colors)]
			canopyQuadC([3]float32{x0, y0, z0}, [3]float32{x1, y1, z0},
				[3]float32{x1, yb1, z1}, [3]float32{x0, yb0, z1}, c0, c1, c1, c0)
		}
	}

	// A bright leading edge catches the sun and makes the front of the canopy
	// readable at a glance.
	for i := 0; i < cols; i++ {
		u0 := -1 + 2*float32(i)/cols
		u1 := -1 + 2*float32(i+1)/cols
		x0, x1 := half*u0, half*u1
		y0 := 2.00 + 0.58*(1-u0*u0)
		y1 := 2.00 + 0.58*(1-u1*u1)
		canopyQuad([3]float32{x0, y0 + 0.015, zFront - 0.04},
			[3]float32{x1, y1 + 0.015, zFront - 0.04},
			[3]float32{x1, y1, zFront}, [3]float32{x0, y0, zFront}, cream)
	}

	return g.mesh([4]float32{1, 1, 1, 1}, 0, false)
}
