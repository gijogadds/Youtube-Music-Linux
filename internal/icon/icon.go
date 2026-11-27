package icon

import (
	"math"
)

// RenderRGBA renders a crisp 4x4 supersampled anti-aliased YouTube Music icon
// (red gradient disc, white inner ring, white play triangle) as RGBA bytes.
func RenderRGBA(size int) []byte {
	buf := make([]byte, size*size*4)
	const samples = 4
	invSamples := 1.0 / float64(samples)
	invTotal := 1.0 / float64(samples*samples)

	// Normalized coordinates in [-1, 1]
	const (
		outerR    = 0.92
		ringInner = 0.50
		ringOuter = 0.59
	)

	// Play triangle vertices in normalized [-1, 1] space
	const (
		ax, ay = -0.16, -0.27
		bx, by = -0.16, 0.27
		cx, cy = 0.30, 0.0
	)

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var rSum, gSum, bSum, aSum float64
			for sy := 0; sy < samples; sy++ {
				ny := (float64(y)+(float64(sy)+0.5)*invSamples)/float64(size)*2.0 - 1.0
				for sx := 0; sx < samples; sx++ {
					nx := (float64(x)+(float64(sx)+0.5)*invSamples)/float64(size)*2.0 - 1.0
					dist := math.Hypot(nx, ny)
					if dist > outerR {
						continue
					}

					// Red gradient from top-left (#FF1E1E) to bottom-right (#CC0000)
					t := (nx + ny + 2.0) * 0.25
					if t < 0 {
						t = 0
					} else if t > 1 {
						t = 1
					}
					cr := 255.0 - 51.0*t
					cg := 30.0 * (1.0 - t)
					cb := 30.0 * (1.0 - t)

					// White inner ring or white play triangle
					inRing := dist >= ringInner && dist <= ringOuter
					inTri := pointInTriangle(nx, ny, ax, ay, bx, by, cx, cy)
					if inRing || inTri {
						cr, cg, cb = 255.0, 255.0, 255.0
					}

					rSum += cr
					gSum += cg
					bSum += cb
					aSum += 255.0
				}
			}

			a := aSum * invTotal
			idx := (y*size + x) * 4
			if a > 0 {
				// Un-premultiply color by alpha coverage for crisp edges
				scale := 255.0 / a
				buf[idx+0] = clampByte(rSum * invTotal * scale)
				buf[idx+1] = clampByte(gSum * invTotal * scale)
				buf[idx+2] = clampByte(bSum * invTotal * scale)
				buf[idx+3] = clampByte(a)
			}
		}
	}
	return buf
}

// RenderARGB32 renders the icon in ARGB32 network byte order (A, R, G, B)
// as required by org.kde.StatusNotifierItem IconPixmap.
func RenderARGB32(size int) []byte {
	rgba := RenderRGBA(size)
	argb := make([]byte, len(rgba))
	for i := 0; i < len(rgba); i += 4 {
		argb[i+0] = rgba[i+3] // A
		argb[i+1] = rgba[i+0] // R
		argb[i+2] = rgba[i+1] // G
		argb[i+3] = rgba[i+2] // B
	}
	return argb
}

func pointInTriangle(px, py, ax, ay, bx, by, cx, cy float64) bool {
	d1 := (px-bx)*(ay-by) - (ax-bx)*(py-by)
	d2 := (px-cx)*(by-cy) - (bx-cx)*(py-cy)
	d3 := (px-ax)*(cy-ay) - (cx-ax)*(py-ay)
	hasNeg := (d1 < 0) || (d2 < 0) || (d3 < 0)
	hasPos := (d1 > 0) || (d2 > 0) || (d3 > 0)
	return !(hasNeg && hasPos)
}

func clampByte(v float64) byte {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return byte(math.Round(v))
}
