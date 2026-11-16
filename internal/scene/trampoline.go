package scene

import "math"

// The second course floats north of the level-one goal: a stone landing pad,
// then six trampoline decks that throw the player higher with every hop, and
// a gold goal disc on top. It is entered by teleport, so it only shares the
// airspace with the sky bridge.

const (
	// TrampolineStartX/Z/Top is where the player is put down after clearing
	// level one; it is also the respawn point for this course.
	TrampolineStartX   = 0.0
	TrampolineStartZ   = -70.5
	TrampolineStartTop = 2.1
)

// trampolineDeck is the walkable half-size of a trampoline; it is also the
// radius of the glowing deck so the collision matches what the player sees.
const trampolineDeck float32 = 1.05

func trampolineLevel(rock, stoneTrim, goldTrim, glow *builder) []Platform {
	c := levelColors
	startZ := float32(TrampolineStartZ)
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
	// Two markers frame the first trampoline so the way on is obvious.
	for _, side := range []float32{-1, 1} {
		stoneTrim.cylinder([3]float32{side * 1.5, startTop + 0.55, startZ - 1.75}, 0.08, 1.1, 6, c.iron)
		glow.sphere(side*1.5, startTop+1.1, startZ-1.75, 0.16, 3, 6, false,
			func(float32) [3]float32 { return c.pad })
	}
	platforms = append(platforms, Platform{
		Center: [2]float32{0, startZ},
		Half:   [2]float32{2.0, 2.0},
		Top:    startTop,
	})

	// --- trampolines --------------------------------------------------------
	// Decks climb 0.6 m per hop with their centres 3.6 m apart: one bounce
	// (apex ~4.4 m) carries the player to the next deck even from its edge.
	decks := []struct{ x, z, top float32 }{
		{0.00, -73.45, 2.1},
		{0.00, -77.05, 2.7},
		{0.35, -80.65, 3.3},
		{-0.35, -84.25, 3.9},
		{0.35, -87.85, 4.5},
		{-0.35, -91.45, 5.1},
	}
	for _, d := range decks {
		// Steel ring, glowing elastic deck and the suspension under it.
		goldTrim.cylinder([3]float32{d.x, d.top - 0.12, d.z}, trampolineDeck+0.12, 0.24, 16, c.gold)
		glow.disc(d.x, d.top+0.02, d.z, trampolineDeck, 16, c.pad)
		stoneTrim.cylinder([3]float32{d.x, d.top - 0.44, d.z}, trampolineDeck*0.5, 0.4, 10, c.iron)
		rock.cone(d.x, d.top-2.6, d.z, trampolineDeck*0.8, 1.8, 8, c.stoneDark)
		for _, deg := range []float64{0, 90, 180, 270} {
			a := deg * math.Pi / 180
			sx := d.x + float32(math.Cos(a))*(trampolineDeck-0.1)
			sz := d.z + float32(math.Sin(a))*(trampolineDeck-0.1)
			goldTrim.cylinder([3]float32{sx, d.top - 0.36, sz}, 0.06, 0.45, 6, c.gold)
		}
		glow.sphere(d.x, d.top-0.78, d.z, 0.11, 3, 6, false,
			func(float32) [3]float32 { return c.pad })

		platforms = append(platforms, Platform{
			Center:     [2]float32{d.x, d.z},
			Half:       [2]float32{trampolineDeck, trampolineDeck},
			Top:        d.top,
			Trampoline: true,
		})
	}

	// --- goal ---------------------------------------------------------------
	const goalZ = float32(-95.45)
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
