package scene

import "math"

// Plaza is a stylised white-stone square inspired by classic fantasy cities:
// cobblestone floor, arched outer wall, blue-roofed towers and a central
// fountain. The visitor stands near one edge looking across the square.
func Plaza() *Scene {
	center := [3]float32{0, 0, -8}
	const radius float32 = 14.0
	const segments = 16

	stone := [3]float32{0.80, 0.77, 0.70}
	stoneDark := [3]float32{0.58, 0.55, 0.50}
	stoneTrim := [3]float32{0.83, 0.80, 0.73}
	gold := [3]float32{0.76, 0.60, 0.28}
	roofBlue := [3]float32{0.15, 0.27, 0.49}
	bannerBlue := [3]float32{0.12, 0.23, 0.46}
	iron := [3]float32{0.14, 0.14, 0.16}
	water := [3]float32{0.22, 0.46, 0.55}
	horizon := [3]float32{0.86, 0.90, 0.94}

	var sky, ground, walls, gates, towers, banners, fountain, lamps builder
	var valley, foliage, clouds, timber, lettering, fire builder

	// --- sky shell ----------------------------------------------------------
	// The horizon is a painted panorama (see panorama.go) wrapped on an inward
	// shell. The shell has to enclose every course — the boost-ring run ends at
	// z=-138 — and the doubled valley floor, so it sits well outside both.
	const skyRadius float32 = 600
	addPanoramaDome(&sky, center[0], center[1], center[2], skyRadius)

	// --- floor --------------------------------------------------------------
	ground.disc(center[0], -0.04, center[2], radius+0.3, 48, shade(stone, 0.55))

	const tile float32 = 1.15
	const gap float32 = 0.02
	limit := radius - 0.9
	for gx := -radius; gx <= radius; gx += tile {
		for gz := -radius; gz <= radius; gz += tile {
			px := center[0] + gx + tile/2
			pz := center[2] + gz + tile/2
			dx, dz := px-center[0], pz-center[2]
			if dx*dx+dz*dz > limit*limit {
				continue
			}
			// Deterministic per-tile tint so the paving reads as stone.
			hash := float32((int(gx*100)*73856093^int(gz*100)*19349663)&1023) / 1023
			tint := shade(stone, 0.88+0.16*hash)
			h := tile/2 - gap
			y := float32(0)
			ground.quad(
				[3]float32{px - h, y, pz - h},
				[3]float32{px - h, y, pz + h},
				[3]float32{px + h, y, pz + h},
				[3]float32{px + h, y, pz - h},
				tint,
			)
		}
	}

	// Extend the plaza paving through the south gate to the coaster boarding
	// strip. Same tile pattern as the floor, with no separate pad.
	for gx := float32(-2.3); gx < 2.3; gx += tile {
		for gz := float32(12.6); gz < 18.2; gz += tile {
			px := center[0] + gx + tile/2
			pz := center[2] + gz + tile/2
			hash := float32((int(gx*100)*73856093^int(gz*100)*19349663)&1023) / 1023
			tint := shade(stone, 0.88+0.16*hash)
			h := tile/2 - gap
			y := float32(0.002)
			ground.quad(
				[3]float32{px - h, y, pz - h},
				[3]float32{px - h, y, pz + h},
				[3]float32{px + h, y, pz + h},
				[3]float32{px + h, y, pz - h},
				tint,
			)
		}
	}

	// --- outer wall, gates and towers --------------------------------------
	segAngle := float32(2*math.Pi) / segments
	chord := 2 * radius * float32(math.Sin(float64(segAngle/2)))
	for i := 0; i < segments; i++ {
		a := float32(i) * segAngle
		dir := [3]float32{float32(math.Sin(float64(a))), 0, float32(math.Cos(float64(a)))}
		pos := [3]float32{center[0] + dir[0]*radius, 0, center[2] + dir[2]*radius}

		if i%4 == 0 {
			// Gate: two piers with a lintel above the opening.
			for _, side := range []float32{-1, 1} {
				pier := add(pos, rotateY([3]float32{side * 2.05, 0, 0}, a))
				pier[1] = 1.9
				gates.box(pier, [3]float32{1.6, 3.8, 1.5}, a, stone)
			}
			lintel := [3]float32{pos[0], 5.1, pos[2]}
			gates.box(lintel, [3]float32{chord, 2.6, 1.35}, a, shade(stone, 0.97))
			gates.box([3]float32{pos[0], 6.55, pos[2]}, [3]float32{chord + 0.5, 0.3, 1.6}, a, gold)
			// The north gate (i == 8) leads to the sky-bridge course; the other
			// three open onto the valley, so they stay clear — a backdrop slab
			// would block the landscape now that all four doors are walkable.
			continue
		}

		walls.box([3]float32{pos[0], 3.5, pos[2]}, [3]float32{chord + 0.05, 7, 1.2}, a, stone)
		walls.box([3]float32{pos[0], 7.15, pos[2]}, [3]float32{chord + 0.35, 0.4, 1.5}, a, stoneTrim)
		for k := -2; k <= 2; k++ {
			off := rotateY([3]float32{float32(k) * 1.05, 0, 0}, a)
			walls.box([3]float32{pos[0] + off[0], 7.75, pos[2] + off[2]}, [3]float32{0.55, 0.8, 1.1}, a, stone)
		}
		walls.box([3]float32{pos[0], 0.55, pos[2]}, [3]float32{chord + 0.1, 1.1, 1.45}, a, stoneDark)

		if i%2 == 1 {
			// Banner: gold backing plate with a blue cloth in front.
			inner := radius - 0.75
			bpos := [3]float32{center[0] + dir[0]*inner, 4.6, center[2] + dir[2]*inner}
			banners.box(bpos, [3]float32{1.55, 3.4, 0.05}, a, gold)
			cloth := [3]float32{center[0] + dir[0]*(inner-0.12), 4.55, center[2] + dir[2]*(inner-0.12)}
			banners.box(cloth, [3]float32{1.3, 3.05, 0.05}, a, bannerBlue)
		}
	}

	for _, deg := range []float64{45, 135, 225, 315} {
		a := deg * math.Pi / 180
		dir := [3]float32{float32(math.Sin(a)), 0, float32(math.Cos(a))}
		cx := center[0] + dir[0]*radius
		cz := center[2] + dir[2]*radius

		towers.cylinder([3]float32{cx, 1.1, cz}, 3.2, 2.2, 16, stoneDark)
		towers.cylinder([3]float32{cx, 6.0, cz}, 2.4, 7.8, 16, stone)
		towers.cylinder([3]float32{cx, 10.2, cz}, 2.85, 0.7, 16, stoneTrim)
		towers.cone(cx, 10.55, cz, 3.05, 4.2, 16, roofBlue)
		towers.sphere(cx, 15.1, cz, 0.32, 4, 8, false, func(float32) [3]float32 { return gold })

		// Arrow slits give the shaft some scale.
		for _, h := range []float32{3.8, 5.8, 7.8} {
			for k := 0; k < 4; k++ {
				ang := float32(k)*math.Pi/2 + float32(a)
				off := rotateY([3]float32{0, 0, 2.38}, ang)
				towers.box([3]float32{cx + off[0], h, cz + off[2]}, [3]float32{0.3, 0.9, 0.3}, ang, shade(stoneDark, 0.5))
			}
		}
	}

	// --- central fountain ---------------------------------------------------
	fountain.cylinder([3]float32{center[0], 0.45, center[2]}, 3.4, 0.9, 24, stoneTrim)
	fountain.disc(center[0], 0.82, center[2], 3.05, 24, water)
	fountain.cylinder([3]float32{center[0], 1.6, center[2]}, 0.45, 1.5, 12, stone)
	fountain.cylinder([3]float32{center[0], 2.55, center[2]}, 0.26, 0.45, 12, stoneTrim)
	fountain.sphere(center[0], 3.05, center[2], 0.3, 4, 8, false, func(float32) [3]float32 { return gold })

	// --- lamp posts ---------------------------------------------------------
	for _, deg := range []float64{45, 135, 225, 315} {
		a := deg * math.Pi / 180
		lx := center[0] + float32(math.Sin(a))*6.6
		lz := center[2] + float32(math.Cos(a))*6.6
		lamps.cylinder([3]float32{lx, 1.5, lz}, 0.1, 3.0, 6, iron)
		lamps.box([3]float32{lx, 3.25, lz}, [3]float32{0.5, 0.6, 0.5}, 0, [3]float32{1.0, 0.78, 0.40})
		lamps.cone(lx, 3.55, lz, 0.42, 0.35, 4, iron)
	}

	levelParts, platforms, rings := plazaLevel(center[0], center[2])
	coasterGlass, coasterGlow, coasterPlatforms := CoasterParts()
	platforms = append(platforms, coasterPlatforms...)

	// --- valley backdrop ----------------------------------------------------
	// Everything below floats: the plaza and the courses hang in the sky and the
	// landscape is scenery, never a collidable surface. The trees, boulders and
	// tents also record their footprints so the motorcycle can run into them.
	var obstacles []Obstacle
	addValleyFloor(&valley)
	addValleyPath(&valley)
	scatterObstacles(&foliage, 350, 101, addTree, &obstacles, treeObstacleRadius)
	scatter(&foliage, 220, 211, addBush)
	scatterObstacles(&foliage, 120, 307, addRock, &obstacles, rockObstacleRadius)
	addCamps(&foliage, &fire, &obstacles)
	addFlowers(&foliage)
	addCreek(&foliage)
	addFence(&foliage)
	addWindmill(&foliage, -96, 66)
	addLakeGrass(&foliage)
	addClouds(&clouds)

	// Author credit: a board under a tree on the grass below the east gate, where
	// a player who walks out of that gate lands.
	const creditX, creditZ float32 = 16.5, -11.5
	addTree(&foliage, 18.9, -9.4, 90210)
	obstacles = append(obstacles, Obstacle{X: 18.9, Z: -9.4, Radius: treeObstacleRadius(90210)})
	addSignSized(&timber, &lettering, creditX, valleyGround(creditX, creditZ), creditZ,
		signYawTo(creditX, creditZ, 14, -8), 1.9, 0.85,
		[]string{"作者", "lomoalbert@gmail.com"})
	// The floor and its props are 40 m below the plaza and up to 350 m out, so
	// they get their own fog range; the course fog would bleach them to the
	// horizon colour.
	valleyPart := valley.mesh([4]float32{1, 1, 1, 1}, 0, false)
	valleyPart.FogNear, valleyPart.FogFar = 120, 380
	foliagePart := foliage.mesh([4]float32{1, 1, 1, 1}, 0, false)
	foliagePart.FogNear, foliagePart.FogFar = 120, 380
	firePart := fire.mesh([4]float32{1, 1, 1, 1}, 1.35, false)
	firePart.FogNear, firePart.FogFar = 120, 380
	timberPart := timber.mesh([4]float32{1, 1, 1, 1}, 0, false)
	timberPart.FogNear, timberPart.FogFar = 120, 380
	letteringPart := lettering.mesh([4]float32{1, 1, 1, 1}, 1.1, false)
	letteringPart.FogNear, letteringPart.FogFar = 120, 380
	skyPart := sky.mesh([4]float32{1, 1, 1, 1}, 0, true)
	skyPart.Panorama = true

	return &Scene{
		Name:  "plaza",
		Rings: rings,
		Parts: append([]Part{
			skyPart,
			valleyPart,
			foliagePart,
			firePart,
			timberPart,
			letteringPart,
			clouds.mesh([4]float32{1, 1, 1, 1}, 0, false),
			ground.mesh([4]float32{1, 1, 1, 1}, 0, false),
			walls.mesh([4]float32{1, 1, 1, 1}, 0, false),
			gates.mesh([4]float32{1, 1, 1, 1}, 0, false),
			banners.mesh([4]float32{1, 1, 1, 1}, 0, false),
			towers.mesh([4]float32{1, 1, 1, 1}, 0, false),
			fountain.mesh([4]float32{1, 1, 1, 1}, 0, false),
			lamps.mesh([4]float32{1, 1, 1, 1}, 0.85, false),
			coasterGlow,
			coasterGlass,
		}, levelParts...),
		Platforms: platforms,
		Obstacles: obstacles,
		Panorama:  valleyPanorama(),
		SunDir:    [3]float32{0.35, 0.70, 0.60},
		SunColor:  [3]float32{1.00, 0.95, 0.84},
		Ambient:   [3]float32{0.34, 0.37, 0.44},
		FogColor:  horizon,
		FogNear:   45,
		FogFar:    125,
	}
}
