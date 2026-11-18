package scene

import (
	"math"
	"testing"
)

// TestMotorcycleSpawnIsOnClearMeadow pins where the bike waits: down on the
// valley floor, off the water, out from under the floating plaza and not
// parked inside a tree or tent.
func TestMotorcycleSpawnIsOnClearMeadow(t *testing.T) {
	sc := Plaza()
	x, z, _ := MotorcycleSpawn()
	top, ok := ValleyTop(x, z)
	if !ok {
		t.Fatalf("motorcycle spawn (%.1f, %.1f) is off the landscape", x, z)
	}
	if top > -30 {
		t.Fatalf("spawn is not on the valley floor: y=%.1f", top)
	}
	if ValleyInWater(x, z) {
		t.Fatalf("spawn (%.1f, %.1f) is in the lake", x, z)
	}
	if hypotf(x, z+8) < 13.2 {
		t.Fatalf("spawn is under the floating plaza floor")
	}
	for _, o := range sc.Obstacles {
		if hypotf(x-o.X, z-o.Z) < o.Radius+1.5 {
			t.Fatalf("spawn overlaps obstacle at (%.1f, %.1f) r=%.2f", o.X, o.Z, o.Radius)
		}
	}
}

// TestValleyObstaclesCoverTreesRocksAndTents guards the collision data: the
// bike must hit what the scenery shows, so every tree, boulder and tent has to
// leave a footprint behind.
func TestValleyObstaclesCoverTreesRocksAndTents(t *testing.T) {
	sc := Plaza()
	if len(sc.Obstacles) < 470 {
		t.Fatalf("only %d obstacles recorded; the meadow has 350 trees, 120 rocks and the camp tents", len(sc.Obstacles))
	}
	for _, o := range sc.Obstacles {
		if o.Radius <= 0 || o.Radius > 4 {
			t.Fatalf("implausible obstacle radius %.2f at (%.1f, %.1f)", o.Radius, o.X, o.Z)
		}
		if _, ok := ValleyTop(o.X, o.Z); !ok {
			t.Fatalf("obstacle at (%.1f, %.1f) is off the landscape", o.X, o.Z)
		}
	}
	tents := 0
	for _, c := range campSites {
		for _, o := range sc.Obstacles {
			if hypotf(o.X-c[0], o.Z-c[1]) < 8 {
				tents++
			}
		}
	}
	if tents < 9 {
		t.Fatalf("only %d tent footprints near the three camps; each camp rings three or four tents", tents)
	}
}

// TestLakeIsWaterAndMeadowIsNot keeps the splash trigger honest: the lake
// centre must read as water, the bike spawn as dry ground, and the walkable
// surface on the lake must be the water plane rather than the basin bottom.
func TestLakeIsWaterAndMeadowIsNot(t *testing.T) {
	lx, lz := LakeCentre()
	if !ValleyInWater(lx, lz) {
		t.Fatalf("lake centre is not water")
	}
	if ValleyInWater(13, -3) {
		t.Fatalf("the meadow beside the plaza reads as water")
	}
	top, ok := ValleyTop(lx, lz)
	if !ok {
		t.Fatalf("lake centre is off the landscape")
	}
	if top != LakeSurfaceY() {
		t.Fatalf("lake surface %.2f, water plane %.2f", top, LakeSurfaceY())
	}
	if valleyGround(lx, lz) >= LakeSurfaceY() {
		t.Fatalf("lake basin is not below the water plane")
	}
}

// TestMotorcycleMeshStandsOnItsWheels checks the prop's authoring frame: tyres
// on y=0 so placing it on the terrain does not sink or float it.
func TestMotorcycleMeshStandsOnItsWheels(t *testing.T) {
	m := MotorcycleMesh()
	if len(m.Vertices) == 0 || len(m.Indices) == 0 {
		t.Fatalf("empty motorcycle mesh")
	}
	minY, maxY := float32(math.Inf(1)), float32(math.Inf(-1))
	minZ, maxZ := float32(math.Inf(1)), float32(math.Inf(-1))
	for _, v := range m.Vertices {
		if v.Pos[1] < minY {
			minY = v.Pos[1]
		}
		if v.Pos[1] > maxY {
			maxY = v.Pos[1]
		}
		if v.Pos[2] < minZ {
			minZ = v.Pos[2]
		}
		if v.Pos[2] > maxZ {
			maxZ = v.Pos[2]
		}
	}
	if minY < -0.05 || minY > 0.15 {
		t.Fatalf("mesh bottom at y=%.2f; tyres should touch y=0", minY)
	}
	if maxY < 0.8 {
		t.Fatalf("mesh only %.2f m tall; handlebars should stand above the tank", maxY)
	}
	if maxZ-minZ < 1.5 {
		t.Fatalf("mesh only %.2f m long; a bike needs two wheels apart", maxZ-minZ)
	}
}
