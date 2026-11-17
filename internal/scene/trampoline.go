package scene

import "math"

// The second course floats north of the level-one goal: a stone landing pad,
// then six trampoline decks that throw the player higher with every hop, and
// a gold goal disc on top. It is entered by teleport, so it only shares the
// airspace with the sky bridge.

const (
	// TrampolineStartX/Z/Top is where the course begins in the world: east of the
	// plaza, running further east. The geometry below is authored at the origin
	// heading north and courseFrame turns it into place.
	TrampolineStartX   = 95.0
	TrampolineStartZ   = -8.0
	TrampolineStartTop = 2.1
)

// trampolineDeck is the walkable half-size of a trampoline; it is also the
// radius of the glowing deck so the collision matches what the player sees.
const trampolineDeck float32 = 1.05

func trampolineLevel(rock, stoneTrim, goldTrim, glow *builder) []Platform {
	c := levelColors
	startZ := float32(0)
	startTop := float32(TrampolineStartTop)

	var platforms []Platform

	// --- landing pad --------------------------------------------------------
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
	// Two markers frame the first trampoline so the way on is obvious. Keep
	// them wide enough for the signboard on the right.
	for _, side := range []float32{-1, 1} {
		stoneTrim.cylinder([3]float32{side * 1.9, startTop + 0.55, startZ - 1.75}, 0.08, 1.1, 6, c.iron)
		glow.sphere(side*1.9, startTop+1.1, startZ-1.75, 0.16, 3, 6, false,
			func(float32) [3]float32 { return c.pad })
	}
	platforms = append(platforms, Platform{
		Center: [2]float32{0, startZ},
		Half:   [2]float32{2.0, 2.0},
		Top:    startTop,
	})

	// A small board introduces the trampoline course.
	addSign(rock, glow, 1.1, startTop, startZ-1.9, signYawTo(1.1, startZ-1.9, 0, startZ), []string{"跳床"})

	// --- trampolines --------------------------------------------------------
	// Decks climb 0.6 m per hop with their centres 3.6 m apart: one bounce
	// (apex ~4.4 m) carries the player to the next deck even from its edge.
	// Offsets are relative to the pad so moving the course only means editing
	// TrampolineStartZ.
	decks := []struct{ x, dz, top float32 }{
		{0.00, -2.95, 2.1},
		{0.00, -6.55, 2.7},
		{0.35, -10.15, 3.3},
		{-0.35, -13.75, 3.9},
		{0.35, -17.35, 4.5},
		{-0.35, -20.95, 5.1},
	}
	for _, d := range decks {
		z := startZ + d.dz
		// Steel ring, glowing elastic deck and the suspension under it.
		goldTrim.cylinder([3]float32{d.x, d.top - 0.12, z}, trampolineDeck+0.12, 0.24, 16, c.gold)
		glow.disc(d.x, d.top+0.02, z, trampolineDeck, 16, c.pad)
		stoneTrim.cylinder([3]float32{d.x, d.top - 0.44, z}, trampolineDeck*0.5, 0.4, 10, c.iron)
		rock.cone(d.x, d.top-2.6, z, trampolineDeck*0.8, 1.8, 8, c.stoneDark)
		for _, deg := range []float64{0, 90, 180, 270} {
			a := deg * math.Pi / 180
			sx := d.x + float32(math.Cos(a))*(trampolineDeck-0.1)
			sz := z + float32(math.Sin(a))*(trampolineDeck-0.1)
			goldTrim.cylinder([3]float32{sx, d.top - 0.36, sz}, 0.06, 0.45, 6, c.gold)
		}
		glow.sphere(d.x, d.top-0.78, z, 0.11, 3, 6, false,
			func(float32) [3]float32 { return c.pad })

		platforms = append(platforms, Platform{
			Center:     [2]float32{d.x, z},
			Half:       [2]float32{trampolineDeck, trampolineDeck},
			Top:        d.top,
			Trampoline: true,
		})
	}

	// --- goal ---------------------------------------------------------------
	goalZ := startZ - 24.95
	const goalTop = float32(5.7)
	addGoalIsland(rock, stoneTrim, goldTrim, glow, 0, goalTop, goalZ, 2.85)
	platforms = append(platforms, Platform{
		Center: [2]float32{0, goalZ},
		Half:   [2]float32{2.6, 2.6},
		Top:    goalTop,
		Level:  2,
	})
	return platforms
}
