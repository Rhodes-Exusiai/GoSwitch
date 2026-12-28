package winapi

import "testing"

func TestFixedClientPixelsExact16x9(t *testing.T) {
	for _, dpi := range []uint{96, 120, 144, 168, 192, 240} {
		cw, ch := FixedClientPixels(1024, dpi)
		if cw*9 != ch*16 {
			t.Fatalf("DPI %d 下不是精确 16:9：%dx%d", dpi, cw, ch)
		}
		if (cw*96)%int(dpi) != 0 || (ch*96)%int(dpi) != 0 {
			t.Fatalf("DPI %d 下 CSS 尺寸非整数：%dx%d", dpi, cw, ch)
		}
	}

	cw, ch := FixedClientPixels(1024, 96)
	if cw != 1024 || ch != 576 {
		t.Fatalf("100%% DPI 下应为 1024x576，实际 %dx%d", cw, ch)
	}
	cw, ch = FixedClientPixels(1024, 144)
	if cw != 1536 || ch != 864 {
		t.Fatalf("150%% DPI 下应为 1536x864（对应逻辑 1024x576），实际 %dx%d", cw, ch)
	}
}
