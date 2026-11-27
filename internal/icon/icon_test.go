package icon

import "testing"

func TestRenderRGBAAndARGB32(t *testing.T) {
	rgba := RenderRGBA(48)
	if len(rgba) != 48*48*4 {
		t.Fatalf("expected %d RGBA bytes, got %d", 48*48*4, len(rgba))
	}
	// Center pixel (24,24) should be opaque white (inside the play triangle)
	center := (24*48 + 24) * 4
	if rgba[center+3] != 255 {
		t.Fatalf("expected center alpha=255, got %d", rgba[center+3])
	}
	// Corner pixel (0,0) should be fully transparent (outside circle)
	if rgba[3] != 0 {
		t.Fatalf("expected corner alpha=0, got %d", rgba[3])
	}

	argb := RenderARGB32(48)
	if len(argb) != len(rgba) {
		t.Fatalf("expected matching ARGB32 size, got %d", len(argb))
	}
	if argb[center+0] != rgba[center+3] || argb[center+1] != rgba[center+0] {
		t.Fatalf("ARGB32 channel swizzle mismatch")
	}
}
