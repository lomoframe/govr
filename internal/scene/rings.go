package scene

import "math"

// The sixth course has no platforms at all: from a high pad the player glides
// north through a chain of boost rings that shove them forward and stop the
// fall for a moment, then lands on the goal island below.

const (
	// RingStartX/Z/Top is where the player is put down after clearing level
	// five; it is also the respawn point for this course.
	RingStartX   = -40.0
	RingStartZ   = 20.0
	RingStartTop = 40.0
)

// ringRadius is both the visual hoop radius and the trigger radius.
const ringRadius float32 = 1.4

func ringLevel(rock, stoneTrim, goldTrim, glow *builder, rings *[]Ring) []Platform {
	c := levelColors
	startX := float32(RingStartX)
	startZ := float32(RingStartZ)
	startTop := float32(RingStartTop)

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
	// Teal posts frame the run-up to the first hoop. Keep them wide of the
	// signboard on the right.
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

	// --- boost rings --------------------------------------------------------
	// Heights follow the natural hold-glide trajectory: each hoop sits where a
	// player who holds glide and runs forward will pass, three metres wide.
	hoops := []struct{ x, y, z float32 }{
		{-42.5, 31.8, -16.0},
		{-37.5, 25.3, -52.0},
		{-42.5, 18.0, -88.0},
		{-37.5, 9.9, -124.0},
	}
	for _, h := range hoops {
		*rings = append(*rings, Ring{
			Center: [3]float32{h.x, h.y, h.z},
			Radius: ringRadius,
		})
		// A dotted hoop of glowing orbs; spheres overlap so it reads as a ring.
		const orbs = 24
		for i := 0; i < orbs; i++ {
			a := float64(i) * 2 * math.Pi / orbs
			glow.sphere(
				h.x+float32(math.Cos(a))*ringRadius,
				h.y+float32(math.Sin(a))*ringRadius,
				h.z, 0.3, 4, 8, false,
				func(float32) [3]float32 { return c.flame })
		}
	}

	// A small board beside the pad explains the move this course introduces.
	addSign(rock, glow, startX+1.0, startTop, startZ-1.9, signYawTo(startX+1.0, startZ-1.9, startX, startZ), []string{"加速环"})

	// --- goal ---------------------------------------------------------------
	const goalX = float32(-40.0)
	const goalZ = float32(-138.0)
	const goalTop = float32(6.0)
	const goalRadius float32 = 3.5
	addGoalIsland(rock, stoneTrim, goldTrim, glow, goalX, goalTop, goalZ, goalRadius)
	// The finish board greets the player on the last goal.
	addSign(rock, glow, goalX, goalTop, goalZ-2.4, 0, []string{"全部通关", "恭喜！"})

	platforms = append(platforms, Platform{
		Center: [2]float32{goalX, goalZ},
		Half:   [2]float32{goalRadius - 0.25, goalRadius - 0.25},
		Top:    goalTop,
		Level:  6,
	})
	return platforms
}
