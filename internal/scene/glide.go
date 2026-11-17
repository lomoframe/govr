package scene

// The fifth course drops away from a high launch pad: every platform sits
// four metres lower and about sixteen metres further north, weaving left and
// right, which is beyond even a double jump plus dash, so the player has to
// hold glide to get across. Floating stone spires stand between the platforms
// so a sloppy line runs into one.

const (
	// GlideStartX/Z/Top is where the player is put down after clearing level
	// four; it is also the respawn point for this course.
	GlideStartX   = 40.0
	GlideStartZ   = -18.0
	GlideStartTop = 26.0
)

// glideHalf is the walkable half-size of a glide platform.
const glideHalf float32 = 2.2

func glideLevel(rock, stoneTrim, goldTrim, glow *builder) []Platform {
	c := levelColors
	startX := float32(GlideStartX)
	startZ := float32(GlideStartZ)
	startTop := float32(GlideStartTop)

	var platforms []Platform

	// --- launch pad ---------------------------------------------------------
	rock.box([3]float32{startX, startTop - 0.4, startZ}, [3]float32{3.6, 0.8, 3.6}, 0, c.stone)
	stoneTrim.box([3]float32{startX, startTop + 0.02, startZ}, [3]float32{3.4, 0.08, 3.4}, 0, c.stoneLight)
	rock.box([3]float32{startX, startTop - 1.4, startZ}, [3]float32{2.4, 1.2, 2.4}, 0, c.stoneDark)
	rock.cone(startX, startTop-5.6, startZ, 1.5, 4.2, 8, c.stoneDark)
	for _, side := range []float32{-1, 1} {
		goldTrim.box([3]float32{startX + side*1.65, startTop + 0.06, startZ},
			[3]float32{0.1, 0.08, 3.4}, 0, c.gold)
		goldTrim.box([3]float32{startX, startTop + 0.06, startZ + side*1.65},
			[3]float32{3.4, 0.08, 0.1}, 0, c.gold)
	}
	// Teal posts point out over the drop, the way the glide goes. Keep them
	// wide of the signboard on the right.
	for _, side := range []float32{-1, 1} {
		stoneTrim.cylinder([3]float32{startX + side*1.7, startTop + 0.55, startZ - 1.5}, 0.08, 1.1, 6, c.iron)
		glow.sphere(startX+side*1.7, startTop+1.1, startZ-1.5, 0.16, 3, 6, false,
			func(float32) [3]float32 { return c.pad })
	}
	platforms = append(platforms, Platform{
		Center: [2]float32{startX, startZ},
		Half:   [2]float32{1.8, 1.8},
		Top:    startTop,
	})

	// A small board beside the pad explains the move this course introduces.
	addSign(rock, glow, startX+1.0, startTop, startZ-1.9, signYawTo(startX+1.0, startZ-1.9, startX, startZ), []string{"滑翔(长按A)"})

	// --- glide platforms ----------------------------------------------------
	// Each hop drops 4 m and spans 16-17 m while weaving +/-6 m sideways:
	// without the glide the best a player can do here is a double jump plus
	// dash (about 6.8 m), while a jump plus glide covers about 19 m of ground.
	slabs := []struct{ x, z, top float32 }{
		{46.0, -38.0, 22.0},
		{34.0, -58.0, 18.0},
		{46.0, -78.0, 14.0},
		{34.0, -98.0, 10.0},
	}
	for _, s := range slabs {
		sx := s.x
		rock.box([3]float32{sx, s.top - 0.35, s.z},
			[3]float32{glideHalf * 2, 0.7, glideHalf * 2}, 0, c.stone)
		stoneTrim.box([3]float32{sx, s.top + 0.02, s.z},
			[3]float32{glideHalf*2 - 0.16, 0.08, glideHalf*2 - 0.16}, 0, c.stoneLight)
		rock.box([3]float32{sx, s.top - 1.0, s.z},
			[3]float32{glideHalf * 1.35, 0.7, glideHalf * 1.35}, 0, c.stoneDark)
		rock.cone(sx, s.top-2.9, s.z, glideHalf*0.6, 1.8, 6, c.stoneDark)
		for _, side := range []float32{-1, 1} {
			goldTrim.box([3]float32{sx + side*(glideHalf-0.06), s.top + 0.06, s.z},
				[3]float32{0.1, 0.06, glideHalf * 2}, 0, c.gold)
			goldTrim.box([3]float32{sx, s.top + 0.06, s.z + side*(glideHalf-0.06)},
				[3]float32{glideHalf * 2, 0.06, 0.1}, 0, c.gold)
		}
		glow.sphere(sx, s.top-1.15, s.z, 0.12, 3, 6, false,
			func(float32) [3]float32 { return c.pad })

		platforms = append(platforms, Platform{
			Center: [2]float32{sx, s.z},
			Half:   [2]float32{glideHalf, glideHalf},
			Top:    s.top,
		})
	}

	// --- floating spires ----------------------------------------------------
	// Tall stone columns stand between the platforms, staggered off the direct
	// line: drift sideways during a glide and you hit one.
	spires := []struct{ x, z, top float32 }{
		{36.0, -26.0, 30.0},
		{45.5, -48.0, 28.0},
		{34.5, -68.0, 26.0},
		{45.5, -88.0, 24.0},
	}
	for _, s := range spires {
		rock.box([3]float32{s.x, s.top - 7, s.z}, [3]float32{2.2, 14, 2.2}, 0, c.stoneDark)
		rock.cone(s.x, s.top-19, s.z, 1.6, 6, 6, c.stoneDark)
		stoneTrim.box([3]float32{s.x, s.top + 0.03, s.z},
			[3]float32{2.4, 0.06, 2.4}, 0, c.stoneLight)
		glow.sphere(s.x, s.top+0.45, s.z, 0.18, 3, 6, false,
			func(float32) [3]float32 { return c.gold })

		platforms = append(platforms, Platform{
			Center:   [2]float32{s.x, s.z},
			Half:     [2]float32{1.1, 1.1},
			Top:      s.top,
			Obstacle: true,
		})
	}

	// --- goal ---------------------------------------------------------------
	const goalZ = float32(-119.2)
	const goalTop = float32(6.0)
	const goalRadius float32 = 1.7
	addGoalIsland(rock, stoneTrim, goldTrim, glow, startX, goalTop, goalZ, goalRadius)
	platforms = append(platforms, Platform{
		Center: [2]float32{startX, goalZ},
		Half:   [2]float32{goalRadius - 0.25, goalRadius - 0.25},
		Top:    goalTop,
		Level:  5,
	})
	return platforms
}
