package scene

// GliderMesh is the paraglider canopy carried above the player while gliding.
// It is authored with the harness at the player's feet so the renderer can
// place it at the rig position and rotate it with the view.
func GliderMesh() Part {
	var g builder
	sky := [3]float32{0.16, 0.55, 0.92}
	red := [3]float32{0.94, 0.16, 0.12}
	orange := [3]float32{1.00, 0.48, 0.06}
	yellow := [3]float32{1.00, 0.86, 0.16}
	teal := [3]float32{0.05, 0.72, 0.62}
	violet := [3]float32{0.48, 0.22, 0.86}
	cream := [3]float32{1.00, 0.95, 0.80}
	colors := [][3]float32{red, orange, yellow, cream, teal, sky, violet}

	const half = 1.75
	const cols = 8
	// Two spanwise rows make the canopy read as a curved wing rather than a
	// flat billboard when the player looks up.
	for i := 0; i < cols; i++ {
		x0 := -half + 2*half*float32(i)/cols
		x1 := -half + 2*half*float32(i+1)/cols
		y0 := 2.55 + 0.42*(1-(x0/half)*(x0/half))
		y1 := 2.55 + 0.42*(1-(x1/half)*(x1/half))
		c0, c1 := colors[i%len(colors)], colors[(i+1)%len(colors)]
		g.quadC([3]float32{x0, y0, 0.62}, [3]float32{x1, y1, 0.62},
			[3]float32{x1, y1, 0.02}, [3]float32{x0, y0, 0.02}, c0, c1, c1, c0)
		g.quadC([3]float32{x0, y0, 0.02}, [3]float32{x1, y1, 0.02},
			[3]float32{x1, y1, -0.62}, [3]float32{x0, y0, -0.62}, c0, c1, c1, c0)
		// A bright leading edge catches the sun.
		g.quad([3]float32{x0, y0 + 0.015, 0.66}, [3]float32{x1, y1 + 0.015, 0.66},
			[3]float32{x1, y1, 0.62}, [3]float32{x0, y0, 0.62}, cream)
	}

	return g.mesh([4]float32{1, 1, 1, 1}, 0, false)
}
