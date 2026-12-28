// assetprep 把 ImageGen 生成的原始素材加工成应用图标与内嵌立绘：
//   - 图标：中心裁方 + 圆角遮罩 + 多尺寸 ICO（assets/app.ico）+ 页眉 PNG
//   - 立绘：绿幕抠图去绿溢色 + 透明边界裁剪 + 等比缩放至固定高度（web/assets/mascot.png）
//
// 用法（在项目根目录）：
//
//	go run ./tools/assetprep
//	"C:\Users\Liu\go\bin\rsrc.exe" -ico assets/app.ico -o rsrc.syso -arch amd64
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	iconSrc := flag.String("icon-src", "assets/anime-icon.png", "原始图标图片")
	mascotSrc := flag.String("mascot-src", "assets/mascot-green.png", "绿幕立绘图片")
	outDir := flag.String("out-dir", "assets", "图标输出目录")
	webDir := flag.String("web-dir", "web/assets", "前端内嵌素材输出目录")
	mascotH := flag.Int("mascot-height", 480, "立绘目标高度（像素）")
	flag.Parse()

	if err := os.MkdirAll(*webDir, 0o755); err != nil {
		panic(err)
	}

	iconRaw := loadNRGBA(*iconSrc)
	side := iconRaw.Bounds().Dx()
	if h := iconRaw.Bounds().Dy(); h < side {
		side = h
	}
	// 中心裁方
	x0 := (iconRaw.Bounds().Dx() - side) / 2
	y0 := (iconRaw.Bounds().Dy() - side) / 2
	square := cropNRGBA(iconRaw, x0, y0, side, side)

	// 页眉用 128px 圆角图标（内嵌 base64 体积小、清晰）
	headerIcon := roundedSquare(resizeNRGBA(square, 128, 128), 0.18)
	savePNG(filepath.Join(*webDir, "icon.png"), headerIcon)

	// 256px 主图标（保留一份 PNG 供查看/复用）
	icon256 := roundedSquare(resizeNRGBA(square, 256, 256), 0.18)
	savePNG(filepath.Join(*outDir, "icon.png"), icon256)

	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	frames := make([][]byte, len(sizes))
	for i, s := range sizes {
		frames[i] = encodePNG(roundedSquare(resizeNRGBA(square, s, s), 0.18))
	}
	ico, err := buildICO(sizes, frames)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(*outDir, "app.ico"), ico, 0o644); err != nil {
		panic(err)
	}

	// 立绘：绿幕去背后裁边并缩放到目标高度
	mascot := matteGreenScreen(loadNRGBA(*mascotSrc))
	mw, mh := mascot.Bounds().Dx(), mascot.Bounds().Dy()
	targetW := int(math.Round(float64(mw) * float64(*mascotH) / float64(mh)))
	mascotScaled := resizeNRGBA(mascot, targetW, *mascotH)
	savePNG(filepath.Join(*webDir, "mascot.png"), mascotScaled)

	fmt.Printf("app.ico 已生成（%d 尺寸，%d 字节）\n", len(sizes), len(ico))
	fmt.Printf("mascot.png 已生成：%dx%d（%s）\n", targetW, *mascotH, filepath.Join(*webDir, "mascot.png"))
}

func loadNRGBA(p string) *image.NRGBA {
	f, err := os.Open(p)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	im, _, err := image.Decode(f)
	if err != nil {
		panic(fmt.Errorf("解码 %s 失败：%w", p, err))
	}
	return toNRGBA(im)
}

func toNRGBA(im image.Image) *image.NRGBA {
	if n, ok := im.(*image.NRGBA); ok {
		return n
	}
	b := im.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := color.NRGBAModel.Convert(im.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			i := (y*b.Dx() + x) * 4
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = c.R, c.G, c.B, c.A
		}
	}
	return out
}

func cropNRGBA(src *image.NRGBA, x, y, w, h int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for row := 0; row < h; row++ {
		copy(dst.Pix[row*w*4:(row+1)*w*4], src.Pix[((y+row)*src.Bounds().Dx()+x)*4:((y+row)*src.Bounds().Dx()+x+w)*4])
	}
	return dst
}

func savePNG(p string, im image.Image) {
	f, err := os.Create(p)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, im); err != nil {
		panic(err)
	}
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// resizeNRGBA 预乘 alpha 双线性缩放，避免透明边缘出现色边。
func resizeNRGBA(src *image.NRGBA, w, h int) *image.NRGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w <= 0 || h <= 0 || sw <= 0 || sh <= 0 {
		return dst
	}
	read := func(xx, yy int) (float64, float64, float64, float64) {
		i := (yy*sw + xx) * 4
		a := float64(src.Pix[i+3]) / 255.0
		return float64(src.Pix[i]) * a, float64(src.Pix[i+1]) * a, float64(src.Pix[i+2]) * a, a
	}
	for y := 0; y < h; y++ {
		sy := (float64(y)+0.5)*float64(sh)/float64(h) - 0.5
		y0 := int(math.Floor(sy))
		fy := sy - float64(y0)
		if y0 < 0 {
			y0, fy = 0, 0
		}
		if y0 >= sh-1 {
			y0, fy = sh-1, 0
		}
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		for x := 0; x < w; x++ {
			sx := (float64(x)+0.5)*float64(sw)/float64(w) - 0.5
			x0 := int(math.Floor(sx))
			fx := sx - float64(x0)
			if x0 < 0 {
				x0, fx = 0, 0
			}
			if x0 >= sw-1 {
				x0, fx = sw-1, 0
			}
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			r00, g00, b00, a00 := read(x0, y0)
			r10, g10, b10, a10 := read(x1, y0)
			r01, g01, b01, a01 := read(x0, y1)
			r11, g11, b11, a11 := read(x1, y1)
			r := (r00*(1-fx)+r10*fx)*(1-fy) + (r01*(1-fx)+r11*fx)*fy
			g := (g00*(1-fx)+g10*fx)*(1-fy) + (g01*(1-fx)+g11*fx)*fy
			b := (b00*(1-fx)+b10*fx)*(1-fy) + (b01*(1-fx)+b11*fx)*fy
			a := (a00*(1-fx)+a10*fx)*(1-fy) + (a01*(1-fx)+a11*fx)*fy
			i := (y*w + x) * 4
			if a > 1e-6 {
				dst.Pix[i] = uint8(clampF(r/a, 0, 255) + 0.5)
				dst.Pix[i+1] = uint8(clampF(g/a, 0, 255) + 0.5)
				dst.Pix[i+2] = uint8(clampF(b/a, 0, 255) + 0.5)
			}
			dst.Pix[i+3] = uint8(clampF(a*255, 0, 255) + 0.5)
		}
	}
	return dst
}

// matteGreenScreen 抠绿幕并去绿边。蓝绿发色的 G 与 B 接近，g-max(r,b) 很小，不会被误判为背景。
func matteGreenScreen(src *image.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	gdiff := func(i int) int {
		j := i * 4
		r, g, b := int(src.Pix[j]), int(src.Pix[j+1]), int(src.Pix[j+2])
		m := r
		if b > m {
			m = b
		}
		return g - m
	}

	// 从四角采样真实背景绿
	var kr, kg, kb float64
	n := 0
	sample := func(x0, y0 int) {
		for y := y0; y < y0+24 && y < h; y++ {
			for x := x0; x < x0+24 && x < w; x++ {
				j := (y*w + x) * 4
				kr += float64(src.Pix[j])
				kg += float64(src.Pix[j+1])
				kb += float64(src.Pix[j+2])
				n++
			}
		}
	}
	sample(0, 0)
	sample(w-24, 0)
	sample(0, h-24)
	sample(w-24, h-24)
	if n > 0 {
		kr, kg, kb = kr/float64(n), kg/float64(n), kb/float64(n)
	}

	bg := make([]bool, w*h)
	for i := range bg {
		bg[i] = gdiff(i) > 95 && int(src.Pix[i*4+1]) > 130
	}
	nearBg := make([]bool, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			found := false
		scan:
			for dy := -3; dy <= 3; dy++ {
				for dx := -3; dx <= 3; dx++ {
					nx, ny := x+dx, y+dy
					if nx >= 0 && ny >= 0 && nx < w && ny < h && bg[ny*w+nx] {
						found = true
						break scan
					}
				}
			}
			nearBg[y*w+x] = found
		}
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	copy(out.Pix, src.Pix)
	minX, minY, maxX, maxY := w, h, -1, -1

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			j := i * 4
			a := 1.0
			if bg[i] {
				a = 0
			} else if nearBg[i] {
				gd := float64(gdiff(i))
				if gd > 15 {
					a = clampF(1-(gd-15)/(95-15), 0, 1)
				}
			}
			if a <= 0.01 {
				out.Pix[j], out.Pix[j+1], out.Pix[j+2], out.Pix[j+3] = 0, 0, 0, 0
				continue
			}
			if a < 0.99 {
				// 反解前景色，消除半透明边缘里的绿幕成分
				ia := 1 - a
				out.Pix[j] = uint8(clampF((float64(src.Pix[j])-ia*kr)/a, 0, 255) + 0.5)
				out.Pix[j+1] = uint8(clampF((float64(src.Pix[j+1])-ia*kg)/a, 0, 255) + 0.5)
				out.Pix[j+2] = uint8(clampF((float64(src.Pix[j+2])-ia*kb)/a, 0, 255) + 0.5)
			} else if nearBg[i] {
				r, g, b := int(out.Pix[j]), int(out.Pix[j+1]), int(out.Pix[j+2])
				mx := r
				if b > mx {
					mx = b
				}
				if g > mx+8 {
					out.Pix[j+1] = uint8(mx + 8)
				}
			}
			out.Pix[j+3] = uint8(a*255 + 0.5)
			if out.Pix[j+3] > 10 {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return src
	}
	pad := 12
	if minX > pad {
		minX -= pad
	} else {
		minX = 0
	}
	if minY > pad {
		minY -= pad
	} else {
		minY = 0
	}
	if maxX+1+pad < w {
		maxX += pad
	} else {
		maxX = w - 1
	}
	if maxY+1+pad < h {
		maxY += pad
	} else {
		maxY = h - 1
	}
	return cropNRGBA(out, minX, minY, maxX-minX+1, maxY-minY+1)
}

// roundedSquare 为图标叠加圆角矩形 alpha 遮罩（带 1px 抗锯齿过渡）。
func roundedSquare(src *image.NRGBA, ratio float64) *image.NRGBA {
	size := src.Bounds().Dx()
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	copy(out.Pix, src.Pix)
	radius := float64(size) * ratio
	w := float64(size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			qx := math.Max(math.Max(radius-px, px-(w-radius)), 0)
			qy := math.Max(math.Max(radius-py, py-(w-radius)), 0)
			d := math.Hypot(qx, qy) - radius
			cov := clampF(0.5-d, 0, 1)
			i := (y*size + x) * 4
			out.Pix[i+3] = uint8(float64(out.Pix[i+3])*cov + 0.5)
		}
	}
	return out
}

func encodePNG(im image.Image) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, im); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// buildICO 打包 PNG 帧 ICO（Vista 起原生支持，rsrc.exe 与 LoadImageW 均可正确读取）。
func buildICO(sizes []int, frames [][]byte) ([]byte, error) {
	if len(sizes) != len(frames) {
		return nil, fmt.Errorf("尺寸与帧数量不一致")
	}
	var buf bytes.Buffer
	var b16 [2]byte
	var b32 [4]byte
	put16 := func(v uint16) { binary.LittleEndian.PutUint16(b16[:], v); buf.Write(b16[:]) }
	put32 := func(v uint32) { binary.LittleEndian.PutUint32(b32[:], v); buf.Write(b32[:]) }
	put16(0)
	put16(1)
	put16(uint16(len(sizes)))
	offset := 6 + 16*len(sizes)
	for i, s := range sizes {
		dim := byte(s)
		if s >= 256 {
			dim = 0
		}
		buf.WriteByte(dim)
		buf.WriteByte(dim)
		buf.WriteByte(0)
		buf.WriteByte(0)
		put16(1)
		put16(32)
		put32(uint32(len(frames[i])))
		put32(uint32(offset))
		offset += len(frames[i])
	}
	for _, f := range frames {
		buf.Write(f)
	}
	return buf.Bytes(), nil
}
