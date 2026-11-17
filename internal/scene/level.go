package scene

import "math"

// The north gate opens onto a broken stone bridge and a chain of floating
// slabs over the void. The player jumps the gaps with the controller's A
// button and the last slab hosts the fireworks show.

const (
	// GateZ is the world Z of the north gate (plaza centre -8, radius 14).
	GateZ = -22.0

	// BridgeStartZ / BridgeEndZ are the stone walkway just outside the gate.
	BridgeStartZ = -21.0
	BridgeEndZ   = -33.6

	// RespawnZ is where a player who misses a jump is put back on the bridge.
	RespawnZ = -23.4

	// GoalX / GoalZ / GoalTop describe the fireworks platform.
	GoalX    = 0.0
	GoalZ    = -59.2
	GoalTop  = 2.1
	GoalHalf = 2.6
)

// levelPalette is shared by the sky courses so the bridge, the slabs and the
// trampolines all read as parts of the same world.
type levelPalette struct {
	stone, stoneLight, stoneDark, gold, iron, flame, pad [3]float32
	wood, woodDark, ink                                  [3]float32
}

var levelColors = levelPalette{
	stone:      [3]float32{0.80, 0.77, 0.70},
	stoneLight: [3]float32{0.86, 0.83, 0.76},
	stoneDark:  [3]float32{0.52, 0.49, 0.45},
	gold:       [3]float32{0.82, 0.64, 0.28},
	iron:       [3]float32{0.14, 0.14, 0.16},
	flame:      [3]float32{1.0, 0.72, 0.28},
	pad:        [3]float32{0.20, 0.78, 0.74},
	wood:       [3]float32{0.56, 0.40, 0.24},
	woodDark:   [3]float32{0.38, 0.26, 0.15},
	ink:        [3]float32{0.10, 0.08, 0.06},
}

// courseFrame drops a course that was authored at the origin heading north onto
// its own patch of world. Level two sits east of the plaza and level three to
// the south, so the six courses read as six separate places instead of one line
// running north.
type courseFrame struct {
	yaw float32
	at  [2]float32
}

// place builds the course into scratch builders, turns it and merges the result
// into the scene's shared builders.
func (f courseFrame) place(rock, stone, gold, glow *builder,
	build func(*builder, *builder, *builder, *builder) []Platform) []Platform {
	var r, s, g, l builder
	platforms := build(&r, &s, &g, &l)
	for _, b := range []*builder{&r, &s, &g, &l} {
		b.place(f.yaw, f.at)
	}
	rock.appendFrom(&r)
	stone.appendFrom(&s)
	gold.appendFrom(&g)
	glow.appendFrom(&l)

	c, sn := float32(math.Cos(float64(f.yaw))), float32(math.Sin(float64(f.yaw)))
	quarter := abs32(sn) > 0.5
	for i := range platforms {
		p := &platforms[i]
		x, z := p.Center[0], p.Center[1]
		p.Center = [2]float32{f.at[0] + c*x + sn*z, f.at[1] - sn*x + c*z}
		if quarter {
			p.Half[0], p.Half[1] = p.Half[1], p.Half[0]
		}
	}
	return platforms
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

func plazaLevel(cx, cz float32) ([]Part, []Platform, []Ring) {
	stone := levelColors.stone
	stoneLight := levelColors.stoneLight
	stoneDark := levelColors.stoneDark
	gold := levelColors.gold

	var rock, stoneTrim, goldTrim, glow builder
	var platforms []Platform

	// --- approach bridge ----------------------------------------------------
	const halfWidth float32 = 1.2
	bridgeLen := float32(BridgeStartZ - BridgeEndZ)
	bridgeMid := float32(BridgeStartZ+BridgeEndZ) / 2
	rock.box([3]float32{cx, -0.35, bridgeMid}, [3]float32{halfWidth * 2, 0.7, bridgeLen}, 0, stoneDark)

	// Paving on top so the bridge matches the plaza floor.
	const tile = 1.0
	for i, z := 0, float32(BridgeEndZ+0.5); z < BridgeStartZ; i, z = i+1, z+tile {
		tint := shade(stone, 0.94+0.1*float32(i%2))
		stoneTrim.quad(
			[3]float32{cx - halfWidth + 0.1, 0.005, z - tile/2 + 0.04},
			[3]float32{cx - halfWidth + 0.1, 0.005, z + tile/2 - 0.04},
			[3]float32{cx + halfWidth - 0.1, 0.005, z + tile/2 - 0.04},
			[3]float32{cx + halfWidth - 0.1, 0.005, z - tile/2 + 0.04},
			tint,
		)
	}
	for _, side := range []float32{-1, 1} {
		stoneTrim.box(
			[3]float32{cx + side*(halfWidth-0.06), 0.16, bridgeMid},
			[3]float32{0.14, 0.32, bridgeLen}, 0, stoneLight)
	}

	platforms = append(platforms, Platform{
		Center: [2]float32{cx, bridgeMid},
		Half:   [2]float32{halfWidth, bridgeLen / 2},
		Top:    0,
	})

	// --- floating slabs -----------------------------------------------------
	type slab struct {
		x, z, top, half float32
	}
	slabs := []slab{
		{cx + 0.0, cz - 28.6, 0.00, 1.40},
		{cx - 2.0, cz - 32.4, 0.45, 1.25},
		{cx + 0.8, cz - 36.2, 0.95, 1.20},
		{cx + 3.2, cz - 39.8, 0.55, 1.15},
		{cx + 0.4, cz - 43.4, 1.15, 1.20},
		{cx - 2.2, cz - 46.8, 1.75, 1.25},
	}
	for _, s := range slabs {
		// Slab body, a slightly overhanging cap and a rocky underside.
		rock.box([3]float32{s.x, s.top - 0.3, s.z},
			[3]float32{s.half * 2, 0.6, s.half * 2}, 0, stone)
		stoneTrim.box([3]float32{s.x, s.top + 0.02, s.z},
			[3]float32{s.half*2 - 0.12, 0.08, s.half*2 - 0.12}, 0, stoneLight)
		rock.box([3]float32{s.x, s.top - 0.85, s.z},
			[3]float32{s.half * 1.1, 0.55, s.half * 1.1}, 0, stoneDark)
		rock.cone(s.x, s.top-2.4, s.z, s.half*0.55, 1.55, 6, stoneDark)

		// Gold rim on the walking surface; it reads as a border from a distance.
		for _, side := range []float32{-1, 1} {
			goldTrim.box([3]float32{s.x + side*(s.half-0.05), s.top + 0.05, s.z},
				[3]float32{0.1, 0.08, s.half * 2}, 0, gold)
			goldTrim.box([3]float32{s.x, s.top + 0.05, s.z + side*(s.half-0.05)},
				[3]float32{s.half * 2, 0.08, 0.1}, 0, gold)
		}
		glow.sphere(s.x, s.top-1.05, s.z, 0.13, 3, 6, false,
			func(float32) [3]float32 { return gold })

		platforms = append(platforms, Platform{
			Center: [2]float32{s.x, s.z},
			Half:   [2]float32{s.half, s.half},
			Top:    s.top,
		})
	}

	// A small board just inside the north gate, on the player's right.
	addSign(&rock, &glow, 1.9, 0, -20.6,
		signYawTo(1.9, -20.6, 0.4, -15.0), []string{"跳跃", "按 A 起跳"})

	// --- goal platform ------------------------------------------------------
	goalZ := float32(GoalZ)
	addGoalIsland(&rock, &stoneTrim, &goldTrim, &glow, GoalX, GoalTop, goalZ, 2.85)
	// A board on the player's right explains the short wait before the warp.
	addSign(&rock, &glow, GoalX+2.35, GoalTop, goalZ+0.35, 0,
		[]string{"稍等", "传送到下一关"})

	platforms = append(platforms, Platform{
		Center: [2]float32{GoalX, goalZ},
		Half:   [2]float32{GoalHalf, GoalHalf},
		Top:    GoalTop,
		Level:  1,
	})

	// Level two runs east of the plaza, level three south of it.
	platforms = append(platforms, courseFrame{
		yaw: -math.Pi / 2,
		at:  [2]float32{TrampolineStartX, TrampolineStartZ},
	}.place(&rock, &stoneTrim, &goldTrim, &glow, trampolineLevel)...)
	platforms = append(platforms, courseFrame{
		yaw: math.Pi,
		at:  [2]float32{StepsStartX, StepsStartZ},
	}.place(&rock, &stoneTrim, &goldTrim, &glow, stepsLevel)...)
	platforms = append(platforms, longJumpLevel(&rock, &stoneTrim, &goldTrim, &glow)...)
	platforms = append(platforms, glideLevel(&rock, &stoneTrim, &goldTrim, &glow)...)
	var rings []Ring
	platforms = append(platforms, ringLevel(&rock, &stoneTrim, &goldTrim, &glow, &rings)...)

	return []Part{
		rock.mesh([4]float32{1, 1, 1, 1}, 0, false),
		stoneTrim.mesh([4]float32{1, 1, 1, 1}, 0, false),
		goldTrim.mesh([4]float32{1, 1, 1, 1}, 0, false),
		glow.mesh([4]float32{1, 1, 1, 1}, 1.1, false),
	}, platforms, rings
}

// addGoalIsland builds the gold disc that ends a course: a stone plinth, a
// glowing gold walking surface, four braziers and a central beacon. radius is
// the walking disc; the rest of the island scales with it.
func addGoalIsland(rock, stoneTrim, goldTrim, glow *builder, cx, top, cz, radius float32) {
	c := levelColors
	stoneTrim.cylinder([3]float32{cx, top - 0.35, cz}, radius, 0.7, 20, c.stoneLight)
	rock.cylinder([3]float32{cx, top - 1.2, cz}, radius*0.667, 1.0, 16, c.stoneDark)
	rock.cone(cx, top-3.6, cz, radius*0.526, 2.1, 8, c.stoneDark)
	goldTrim.cylinder([3]float32{cx, top + 0.01, cz}, radius*1.024, 0.1, 20, c.gold)
	// Cylinder caps face down in this builder, so the walking surface needs an
	// explicit upward disc.
	goldTrim.disc(cx, top+0.02, cz, radius, 20, c.gold)

	// Landing here starts the show.
	for _, deg := range []float64{45, 135, 225, 315} {
		a := deg * math.Pi / 180
		fx := cx + float32(math.Cos(a))*radius*0.737
		fz := cz + float32(math.Sin(a))*radius*0.737
		stoneTrim.cylinder([3]float32{fx, top + 0.6, fz}, 0.14, 1.2, 6, c.iron)
		glow.cone(fx, top+1.2, fz, 0.3, 0.55, 6, c.flame)
	}
}
