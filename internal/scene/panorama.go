package scene

import "math"

// The horizon is a painted panorama rather than geometry: layered hazy ridges
// above a still water band, drawn into an equirectangular texture at startup.
// That keeps the "山水" backdrop flat and calm — real ridge geometry read as
// cardboard cones from the air.
const (
	panoW, panoH = 2048, 1024
	// Horizon is at v=0.5 in the texture (the sky shell's equator), so everything
	// below half height is water and everything above is sky plus ridges.
	panoHorizon = 0.5
)

// valleyPanorama paints the backdrop. Layers go far→near so each nearer ridge
// covers the base of the one behind it.
func valleyPanorama() *Panorama {
	p := &Panorama{W: panoW, H: panoH, Pixels: make([]uint8, panoW*panoH*4)}

	skyLow := [3]float32{0.86, 0.90, 0.94}
	skyHigh := [3]float32{0.27, 0.45, 0.71}
	water := [3]float32{0.60, 0.69, 0.76}
	waterDeep := [3]float32{0.46, 0.57, 0.68}
	ridge := [3][3]float32{
		{0.66, 0.71, 0.79}, // far range
		{0.55, 0.62, 0.72}, // middle range
		{0.42, 0.50, 0.62}, // near range
	}

	for x := 0; x < panoW; x++ {
		u := float64(x) / panoW
		// Wrapped sums of sines so the panorama meets itself at u=0/1.
		far := 0.5 + 0.075*ridgeNoise(u, 3, 7) + 0.045*ridgeNoise(u, 9, 2)
		mid := 0.5 + 0.050*ridgeNoise(u, 5, 11) + 0.030*ridgeNoise(u, 13, 4)
		near := 0.5 + 0.030*ridgeNoise(u, 7, 17) + 0.018*ridgeNoise(u, 19, 5)
		peaks := [3]float64{far, mid, near}

		for y := 0; y < panoH; y++ {
			v := 1 - float64(y)/panoH

			var c [3]float32
			if v < panoHorizon {
				// Still water: paler towards the horizon. Streaks were tried here
				// but a v-based sine turns into big arcs once the dome samples it.
				depth := (panoHorizon - v) / panoHorizon
				c = lerp3(water, waterDeep, float32(math.Pow(depth, 0.7)))
			} else {
				// Sky gradient, light at the horizon and deepening towards the zenith.
				t := (v - panoHorizon) / (1 - panoHorizon)
				c = lerp3(skyLow, skyHigh, float32(math.Pow(t, 0.55)))
				// Ridges: far layer first, each nearer one drawn after.
				for i, top := range peaks {
					if v >= top {
						continue
					}
					// Fade into the haze as the ridge meets the water line.
					fade := (v - panoHorizon) / (top - panoHorizon)
					c = lerp3(skyLow, ridge[i], clamp01(float32(1-0.55*(1-fade))))
				}
			}

			o := (y*panoW + x) * 4
			p.Pixels[o] = byte(clamp01(c[0]) * 255)
			p.Pixels[o+1] = byte(clamp01(c[1]) * 255)
			p.Pixels[o+2] = byte(clamp01(c[2]) * 255)
			p.Pixels[o+3] = 255
		}
	}
	return p
}

// ridgeNoise is a wrapping sum of sines in [0,1], used for the skyline profile.
func ridgeNoise(u float64, freq, seed int) float64 {
	a := math.Sin(2*math.Pi*u*float64(freq) + float64(seed))
	b := math.Sin(2*math.Pi*u*float64(freq*2+1) + float64(seed)*1.7)
	return 0.5 + 0.30*a + 0.20*b
}

// addPanoramaDome builds the inward sky shell with equirectangular UVs: u runs
// around the horizon, v is 0 at the zenith and 1 straight down — the same order
// as Panorama.Pixels, whose first row is the zenith.
func addPanoramaDome(b *builder, cx, cy, cz, radius float32) {
	const rings, segments = 24, 64
	idx := func(r, s int) uint32 { return uint32(r*(segments+1) + s) }
	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / rings
		v := float32(r) / rings
		for s := 0; s <= segments; s++ {
			theta := 2 * math.Pi * float64(s) / segments
			pos := spherePoint(cx, cy, cz, radius, phi, theta)
			b.verts = append(b.verts, Vertex{
				Pos:   pos,
				UV:    [2]float32{float32(s) / segments, v},
				Color: [3]float32{1, 1, 1},
			})
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segments; s++ {
			// Inward facing: the order is reversed relative to the outer sphere.
			b.idx = append(b.idx,
				idx(r, s), idx(r+1, s), idx(r+1, s+1),
				idx(r, s), idx(r+1, s+1), idx(r, s+1))
		}
	}
}
