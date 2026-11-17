package scene

// The third course climbs north of the trampoline goal: a stone launch pad
// and six floating platforms whose gaps are wider than a single hop can
// cover, so the player has to spend the air jump (double jump) mid-flight.

const (
	// StepsStartX/Z/Top is where the course begins in the world: south of the
	// plaza, running further south. Authored at the origin heading north and
	// turned into place by courseFrame.
	StepsStartX   = 0.0
	StepsStartZ   = 95.0
	StepsStartTop = 5.7
)

// stepsHalf is the walkable half-size of a stone step.
const stepsHalf float32 = 1.2

func stepsLevel(rock, stoneTrim, goldTrim, glow *builder) []Platform {
	c := levelColors
	startX := float32(0)
	startZ := float32(0)
	startTop := float32(StepsStartTop)

	var platforms []Platform

	// --- launch pad ---------------------------------------------------------
	rock.box([3]float32{0, startTop - 0.4, startZ}, [3]float32{4.2, 0.8, 4.2}, 0, c.stone)
	stoneTrim.box([3]float32{0, startTop + 0.02, startZ}, [3]float32{4.0, 0.08, 4.0}, 0, c.stoneLight)
	rock.box([3]float32{0, startTop - 1.2, startZ}, [3]float32{2.6, 0.8, 2.6}, 0, c.stoneDark)
	rock.cone(0, startTop-3.2, startZ, 1.6, 2.2, 8, c.stoneDark)
	for _, side := range []float32{-1, 1} {
		goldTrim.box([3]float32{side * 1.95, startTop + 0.06, startZ},
			[3]float32{0.1, 0.08, 4.0}, 0, c.gold)
		goldTrim.box([3]float32{0, startTop + 0.06, startZ + side*1.95},
			[3]float32{4.0, 0.08, 0.1}, 0, c.gold)
	}
	// Gold posts mark the first gap, mirroring the teal pair on the
	// trampoline pad. Keep them wide enough that the right post clears the
	// signboard instead of covering its last word.
	for _, side := range []float32{-1, 1} {
		stoneTrim.cylinder([3]float32{side * 1.9, startTop + 0.55, startZ - 1.75}, 0.08, 1.1, 6, c.iron)
		glow.sphere(side*1.9, startTop+1.1, startZ-1.75, 0.16, 3, 6, false,
			func(float32) [3]float32 { return c.gold })
	}
	platforms = append(platforms, Platform{
		Center: [2]float32{0, startZ},
		Half:   [2]float32{2.0, 2.0},
		Top:    startTop,
	})

	// A small board on the right of the pad; it sits in front of the gold post
	// and close enough to the spawn that the post cannot hide it.
	addSign(rock, glow, startX+1.1, startTop, startZ-1.9, signYawTo(startX+1.1, startZ-1.9, startX, startZ), []string{"二段跳", "空中再按 A"})

	// --- stone steps --------------------------------------------------------
	// Centres are 4.6-5.2 m apart with 1.0 m rises: a single hop covers at
	// most 1.7 m of that, while a jump plus an air jump at the apex covers
	// about 3.5 m, so the gaps force the double jump.
	// Offsets are relative to the pad so moving the course only means editing
	// StepsStartZ.
	steps := []struct{ x, dz, top float32 }{
		{0.0, -5.5, 6.7},
		{0.5, -10.5, 7.7},
		{-0.4, -15.4, 8.7},
		{0.5, -20.2, 9.7},
		{-0.4, -24.9, 10.7},
	}
	for _, s := range steps {
		z := startZ + s.dz
		rock.box([3]float32{s.x, s.top - 0.35, z},
			[3]float32{stepsHalf * 2, 0.7, stepsHalf * 2}, 0, c.stone)
		stoneTrim.box([3]float32{s.x, s.top + 0.02, z},
			[3]float32{stepsHalf*2 - 0.16, 0.08, stepsHalf*2 - 0.16}, 0, c.stoneLight)
		rock.box([3]float32{s.x, s.top - 1.0, z},
			[3]float32{stepsHalf * 1.35, 0.7, stepsHalf * 1.35}, 0, c.stoneDark)
		rock.cone(s.x, s.top-2.9, z, stepsHalf*0.6, 1.8, 6, c.stoneDark)
		for _, side := range []float32{-1, 1} {
			goldTrim.box([3]float32{s.x + side*(stepsHalf-0.06), s.top + 0.06, z},
				[3]float32{0.1, 0.06, stepsHalf * 2}, 0, c.gold)
			goldTrim.box([3]float32{s.x, s.top + 0.06, z + side*(stepsHalf-0.06)},
				[3]float32{stepsHalf * 2, 0.06, 0.1}, 0, c.gold)
		}
		glow.sphere(s.x, s.top-1.15, z, 0.12, 3, 6, false,
			func(float32) [3]float32 { return c.gold })

		platforms = append(platforms, Platform{
			Center: [2]float32{s.x, z},
			Half:   [2]float32{stepsHalf, stepsHalf},
			Top:    s.top,
		})
	}

	// --- goal ---------------------------------------------------------------
	// The goal disc is smaller than the first two courses' so the last gap
	// still needs the air jump instead of being bridged by its own radius.
	goalZ := startZ - 30.3
	const goalTop = float32(11.7)
	const goalRadius float32 = 1.7
	addGoalIsland(rock, stoneTrim, goldTrim, glow, 0, goalTop, goalZ, goalRadius)
	platforms = append(platforms, Platform{
		Center: [2]float32{0, goalZ},
		Half:   [2]float32{goalRadius - 0.25, goalRadius - 0.25},
		Top:    goalTop,
		Level:  3,
	})
	return platforms
}
