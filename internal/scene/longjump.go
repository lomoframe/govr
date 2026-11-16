package scene

// The fourth course runs west from a lone launch pad. Its gaps are wider than
// a double jump can cross, so the player has to dash forward in mid-air.
//
// It heads west on purpose: the scene's sun comes from +X, so a westbound
// player sees the lit faces of the slabs instead of their shadow side.

const (
	// LongJumpStartX/Z/Top is where the player is put down after clearing
	// level three; it is also the respawn point for this course.
	LongJumpStartX   = -34.0
	LongJumpStartZ   = -8.0
	LongJumpStartTop = 6.0
)

// longJumpHalf is the walkable half-size of a long-jump slab.
const longJumpHalf float32 = 1.2

func longJumpLevel(rock, stoneTrim, goldTrim, glow *builder) []Platform {
	c := levelColors
	startX := float32(LongJumpStartX)
	startZ := float32(LongJumpStartZ)
	startTop := float32(LongJumpStartTop)

	var platforms []Platform

	// --- launch pad ---------------------------------------------------------
	rock.box([3]float32{startX, startTop - 0.4, startZ}, [3]float32{3.6, 0.8, 3.6}, 0, c.stone)
	stoneTrim.box([3]float32{startX, startTop + 0.02, startZ}, [3]float32{3.4, 0.08, 3.4}, 0, c.stoneLight)
	rock.box([3]float32{startX, startTop - 1.2, startZ}, [3]float32{2.4, 0.8, 2.4}, 0, c.stoneDark)
	rock.cone(startX, startTop-3.2, startZ, 1.5, 2.2, 8, c.stoneDark)
	for _, side := range []float32{-1, 1} {
		goldTrim.box([3]float32{startX + side*1.65, startTop + 0.06, startZ},
			[3]float32{0.1, 0.08, 3.4}, 0, c.gold)
		goldTrim.box([3]float32{startX, startTop + 0.06, startZ + side*1.65},
			[3]float32{3.4, 0.08, 0.1}, 0, c.gold)
	}
	// Teal posts on the dash side point the way the fourth course goes.
	for _, side := range []float32{-1, 1} {
		stoneTrim.cylinder([3]float32{startX - 1.5, startTop + 0.55, startZ + side*1.2}, 0.08, 1.1, 6, c.iron)
		glow.sphere(startX-1.5, startTop+1.1, startZ+side*1.2, 0.16, 3, 6, false,
			func(float32) [3]float32 { return c.pad })
	}
	platforms = append(platforms, Platform{
		Center: [2]float32{startX, startZ},
		Half:   [2]float32{1.8, 1.8},
		Top:    startTop,
	})

	// A small board beside the pad explains the move this course introduces.
	addSign(rock, glow, startX-1.9, startTop, startZ-1.9, signYawTo(startX-1.9, startZ-1.9, startX, startZ), []string{"前冲", "按 X 或 Shift"})

	// --- long-jump slabs ----------------------------------------------------
	// Centres are 6.6-6.8 m apart with 0.7 m rises: a double jump covers
	// 3.6 m of that gap and the air dash adds another 2 m, so every hop needs
	// the double jump and the dash together.
	slabs := []struct{ x, z, top float32 }{
		{-41.2, -8.0, 6.7},
		{-47.8, -7.6, 7.4},
		{-54.4, -8.4, 8.1},
		{-61.0, -7.6, 8.8},
		{-67.6, -8.4, 9.5},
	}
	for _, s := range slabs {
		rock.box([3]float32{s.x, s.top - 0.35, s.z},
			[3]float32{longJumpHalf * 2, 0.7, longJumpHalf * 2}, 0, c.stone)
		stoneTrim.box([3]float32{s.x, s.top + 0.02, s.z},
			[3]float32{longJumpHalf*2 - 0.16, 0.08, longJumpHalf*2 - 0.16}, 0, c.stoneLight)
		rock.box([3]float32{s.x, s.top - 1.0, s.z},
			[3]float32{longJumpHalf * 1.35, 0.7, longJumpHalf * 1.35}, 0, c.stoneDark)
		rock.cone(s.x, s.top-2.9, s.z, longJumpHalf*0.6, 1.8, 6, c.stoneDark)
		for _, side := range []float32{-1, 1} {
			goldTrim.box([3]float32{s.x + side*(longJumpHalf-0.06), s.top + 0.06, s.z},
				[3]float32{0.1, 0.06, longJumpHalf * 2}, 0, c.gold)
			goldTrim.box([3]float32{s.x, s.top + 0.06, s.z + side*(longJumpHalf-0.06)},
				[3]float32{longJumpHalf * 2, 0.06, 0.1}, 0, c.gold)
		}
		glow.sphere(s.x, s.top-1.15, s.z, 0.12, 3, 6, false,
			func(float32) [3]float32 { return c.pad })

		platforms = append(platforms, Platform{
			Center: [2]float32{s.x, s.z},
			Half:   [2]float32{longJumpHalf, longJumpHalf},
			Top:    s.top,
		})
	}

	// --- goal ---------------------------------------------------------------
	const goalX = float32(-74.4)
	const goalZ = float32(-8.0)
	const goalTop = float32(10.2)
	const goalRadius float32 = 1.7
	addGoalIsland(rock, stoneTrim, goldTrim, glow, goalX, goalTop, goalZ, goalRadius)
	platforms = append(platforms, Platform{
		Center: [2]float32{goalX, goalZ},
		Half:   [2]float32{goalRadius - 0.25, goalRadius - 0.25},
		Top:    goalTop,
		Level:  4,
	})
	return platforms
}
