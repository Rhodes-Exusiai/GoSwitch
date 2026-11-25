// mkicon 生成应用图标 app.ico。
//
// 纯几何绘制（圆角方块 + 白色字母 G），不依赖任何字体或第三方库，
// 因此每次生成的结果完全一致，也方便调整视觉细节后重新生成。
//
// 用法（在项目根目录）：
//
//	go run ./tools/mkicon
//
// 产物：
//
//	assets/app.ico        多尺寸图标，供 rsrc 编进 exe
//	assets/preview.png    512px 预览图，方便直接看图确认
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

const (
	superSample   = 4 // 超采样倍数，用于抗锯齿
	bgR, bgG, bgB = 0x1F, 0x7A, 0x4D
	fgR, fgG, fgB = 0xFF, 0xFF, 0xFF
)

// 图标包含的尺寸，覆盖任务栏、资源管理器、Alt+Tab 等场景。
var iconSizes = []int{16, 24, 32, 48, 64, 128, 256}

func main() {
	outDir := "assets"
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "创建输出目录失败：", err)
		os.Exit(1)
	}

	frames := make([][]byte, 0, len(iconSizes))
	for _, size := range iconSizes {
		data, err := encodePNG(draw(size))
		if err != nil {
			fmt.Fprintln(os.Stderr, "编码 PNG 失败：", err)
			os.Exit(1)
		}
		frames = append(frames, data)
	}

	ico, err := buildICO(iconSizes, frames)
	if err != nil {
		fmt.Fprintln(os.Stderr, "打包 ICO 失败：", err)
		os.Exit(1)
	}

	icoPath := filepath.Join(outDir, "app.ico")
	if err := os.WriteFile(icoPath, ico, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "写入 ico 失败：", err)
		os.Exit(1)
	}

	preview, err := buildPreview(512)
	if err != nil {
		fmt.Fprintln(os.Stderr, "生成预览失败：", err)
		os.Exit(1)
	}
	previewPath := filepath.Join(outDir, "preview.png")
	if err := os.WriteFile(previewPath, preview, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "写入预览失败：", err)
		os.Exit(1)
	}

	fmt.Printf("已生成 %s（%d 个尺寸，%d 字节）\n", icoPath, len(iconSizes), len(ico))
	fmt.Printf("已生成 %s（预览用）\n", previewPath)
}

// draw 绘制指定边长的图标：先用 4 倍分辨率绘制，再盒式降采样得到平滑边缘。
func draw(size int) *image.NRGBA {
	hi := size * superSample
	buf := image.NewNRGBA(image.Rect(0, 0, hi, hi))

	for y := 0; y < hi; y++ {
		for x := 0; x < hi; x++ {
			// 归一化到以中心为原点、边长 1 的坐标系
			u := (float64(x)+0.5)/float64(hi) - 0.5
			v := (float64(y)+0.5)/float64(hi) - 0.5

			if !inRoundedSquare(u, v, 0.235) {
				continue // 圆角外保持透明
			}
			if inGlyph(u, v) {
				buf.SetNRGBA(x, y, color.NRGBA{fgR, fgG, fgB, 0xFF})
			} else {
				buf.SetNRGBA(x, y, color.NRGBA{bgR, bgG, bgB, 0xFF})
			}
		}
	}

	return downsample(buf, superSample)
}

// inRoundedSquare 判断点是否落在圆角方块内。
//
// half 略小于 0.5，让图标四周留出一点透明边距，与系统其它应用图标视觉一致。
func inRoundedSquare(u, v, radius float64) bool {
	const half = 0.470
	au, av := abs(u), abs(v)
	if au > half || av > half {
		return false
	}
	// 四角改用圆角判定
	cu, cv := half-radius, half-radius
	if au > cu && av > cv {
		du := au - cu
		dv := av - cv
		return du*du+dv*dv <= radius*radius
	}
	return true
}

// inGlyph 绘制白色字母 G：环 + 右上开口 + 中部横杠。
//
// 横杠用外圆裁剪（d <= outer），否则矩形的右上角会凸出圆环轮廓，
// 在 32px 以上能明显看到一个台阶。
func inGlyph(u, v float64) bool {
	const (
		outer   = 0.300
		inner   = 0.178
		barHalf = 0.062 // 横杠半高
	)

	d := sqrt(u*u + v*v)

	// 中部横杠：从圆心向右延伸，右端被外圆裁齐
	if u >= 0 && abs(v) <= barHalf && d <= outer {
		return true
	}

	if d < inner || d > outer {
		return false
	}

	// 右上开口：留出缺口，才能读成 G 而不是 O
	angle := atan2deg(v, u)
	return !(angle > -55 && angle < -4)
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func sqrt(x float64) float64 { return math.Sqrt(x) }

func atan2deg(v, u float64) float64 { return math.Atan2(v, u) * 180 / math.Pi }

// downsample 对 ss×ss 的块取平均，得到抗锯齿后的目标尺寸图。
func downsample(src *image.NRGBA, factor int) *image.NRGBA {
	w := src.Bounds().Dx() / factor
	dst := image.NewNRGBA(image.Rect(0, 0, w, w))

	for y := 0; y < w; y++ {
		for x := 0; x < w; x++ {
			var r, g, b, a uint32
			for dy := 0; dy < factor; dy++ {
				for dx := 0; dx < factor; dx++ {
					c := src.NRGBAAt(x*factor+dx, y*factor+dy)
					// 预乘 alpha，避免边缘出现黑边
					r += uint32(c.R) * uint32(c.A) / 255
					g += uint32(c.G) * uint32(c.A) / 255
					b += uint32(c.B) * uint32(c.A) / 255
					a += uint32(c.A)
				}
			}
			n := uint32(factor * factor)
			alpha := uint8(a / n)
			if alpha == 0 {
				continue
			}
			// 用平均 alpha 还原非预乘颜色
			avgA := uint32(alpha)
			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8(minU32(255, r/n*255/maxU32(1, avgA))),
				G: uint8(minU32(255, g/n*255/maxU32(1, avgA))),
				B: uint8(minU32(255, b/n*255/maxU32(1, avgA))),
				A: alpha,
			})
		}
	}
	return dst
}

func minU32(a, b uint32) uint32 {
	if a < b {
		return a
	}
	return b
}

func maxU32(a, b uint32) uint32 {
	if a > b {
		return a
	}
	return b
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// buildICO 按 ICO 规范打包：6 字节文件头 + 每帧 16 字节目录 + PNG 数据。
//
// Windows Vista 起支持 PNG 压缩的图标帧，因此这里不做 BMP/DIB 转换。
func buildICO(sizes []int, frames [][]byte) ([]byte, error) {
	if len(sizes) != len(frames) {
		return nil, fmt.Errorf("尺寸与帧数量不一致")
	}

	var buf bytes.Buffer
	writeLE := func(v any) error { return binary.Write(&buf, binary.LittleEndian, v) }

	if err := writeLE(uint16(0)); err != nil { // 保留字段
		return nil, err
	}
	if err := writeLE(uint16(1)); err != nil { // 类型 1 = 图标
		return nil, err
	}
	if err := writeLE(uint16(len(sizes))); err != nil {
		return nil, err
	}

	offset := 6 + 16*len(sizes)
	for i, size := range sizes {
		dim := byte(size)
		if size >= 256 {
			dim = 0 // 0 表示 256
		}
		entry := []any{
			dim, dim, byte(0), byte(0),
			uint16(1), uint16(32),
			uint32(len(frames[i])), uint32(offset),
		}
		for _, v := range entry {
			if err := writeLE(v); err != nil {
				return nil, err
			}
		}
		offset += len(frames[i])
	}

	for _, f := range frames {
		buf.Write(f)
	}
	return buf.Bytes(), nil
}

func buildPreview(size int) ([]byte, error) {
	return encodePNG(draw(size))
}
