package ui

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"

	"GoSwitch/internal/config"
	"GoSwitch/internal/wallpaper"
	"GoSwitch/internal/winapi"
)

type presetPayload struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Thumb string `json:"thumb"`
}

type wallpaperPayload struct {
	Dir       string          `json:"dir"`
	Mode      string          `json:"mode"` // preset | custom | pure
	Path      string          `json:"path"`
	Name      string          `json:"name"`
	Index     int             `json:"index"` // 当前预设序号，非预设为 -1
	Count     int             `json:"count"`
	Presets   []presetPayload `json:"presets"`
	Fog       int             `json:"fog"`
	Blur      int             `json:"blur"`
	Image     string          `json:"image"` // data:image/jpeg;base64,...（纯色模式为空）
	Cancelled bool            `json:"cancelled"`
	Notice    string          `json:"notice,omitempty"`
}

// startThumbnailWorker 后台预生成预设缩略图，每生成一张就立刻推给前端，不拖慢首屏也不用等大图解码完。
func (a *App) startThumbnailWorker() {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("生成缩略图 panic：%v", r)
			}
		}()
		presets := wallpaper.ListPresets(wallpaper.ResolveDir())
		for _, p := range presets {
			t, err := wallpaper.EncodeThumb(p.Path)
			if err != nil {
				log.Printf("缩略图生成失败 %s：%v", p.Path, err)
				continue
			}
			a.mu.Lock()
			if a.thumbs == nil {
				a.thumbs = make(map[string]string)
			}
			a.thumbs[p.Path] = t
			a.mu.Unlock()

			a.emit(map[string]any{"type": "wpThumb", "path": p.Path, "thumb": t})
		}
	}()
}

// encodedWallpaper 带文件修改时间缓存地生成壁纸 data URL，避免每次刷新界面都重解码大图。
func (a *App) encodedWallpaper(path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	mod := fi.ModTime().UnixNano()

	a.mu.Lock()
	if a.wpCachePath == path && a.wpCacheMod == mod && a.wpCacheImg != "" {
		img := a.wpCacheImg
		a.mu.Unlock()
		return img, nil
	}
	a.mu.Unlock()

	img, err := wallpaper.EncodePreview(path)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	a.wpCachePath, a.wpCacheMod, a.wpCacheImg = path, mod, img
	a.mu.Unlock()
	return img, nil
}

func (a *App) currentWallpaperPayload() wallpaperPayload {
	a.mu.Lock()
	cfg := a.cfg
	thumbs := a.thumbs
	a.mu.Unlock()

	dir := wallpaper.ResolveDir()
	presets := wallpaper.ListPresets(dir)
	pList := make([]presetPayload, 0, len(presets))
	for _, p := range presets {
		pList = append(pList, presetPayload{Name: p.Name, Path: p.Path, Thumb: thumbs[p.Path]})
	}

	out := wallpaperPayload{
		Dir:     dir,
		Mode:    cfg.WallpaperMode,
		Fog:     cfg.WallpaperFog,
		Blur:    cfg.WallpaperBlur,
		Presets: pList,
		Count:   len(presets),
		Index:   -1,
	}

	toPure := func(notice string) wallpaperPayload {
		res := out
		res.Mode = config.WallpaperPure
		res.Path = ""
		res.Name = "纯色背景"
		res.Index = -1
		res.Image = ""
		if notice != "" {
			res.Notice = notice
		}
		return res
	}

	toPreset := func(idx int, notice string) wallpaperPayload {
		if idx < 0 || idx >= len(presets) {
			return toPure(notice)
		}
		p := presets[idx]
		img, err := a.encodedWallpaper(p.Path)
		if err != nil {
			return toPure("壁纸读取失败：" + err.Error())
		}
		res := out
		res.Mode = config.WallpaperPreset
		res.Path = p.Path
		res.Name = strings.TrimSuffix(p.Name, filepath.Ext(p.Name))
		res.Index = idx
		res.Image = img
		if notice != "" {
			res.Notice = notice
		}
		return res
	}

	switch cfg.WallpaperMode {
	case config.WallpaperPure:
		return toPure("")
	case config.WallpaperCustom:
		if cfg.WallpaperPath != "" {
			if fi, err := os.Stat(cfg.WallpaperPath); err == nil && !fi.IsDir() {
				if img, err := a.encodedWallpaper(cfg.WallpaperPath); err == nil {
					res := out
					res.Mode = config.WallpaperCustom
					res.Path = cfg.WallpaperPath
					res.Name = filepath.Base(cfg.WallpaperPath)
					res.Image = img
					res.Index = wallpaper.FindPreset(presets, out.Path)
					return res
				}
			}
		}
		return toPreset(0, "自选壁纸文件已失效，已回退默认壁纸")
	default: // preset
		idx := wallpaper.FindPreset(presets, cfg.WallpaperPath)
		if idx < 0 && len(presets) > 0 {
			idx = 0
		}
		if idx >= 0 {
			return toPreset(idx, "")
		}
		return toPure("预设壁纸库暂无图片，可点击「自选图片」选择本机图片")
	}
}

func clampPct(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func (a *App) setWallpaper(raw json.RawMessage) string {
	var p struct {
		Mode *string `json:"mode"`
		Path *string `json:"path"`
		Fog  *int    `json:"fog"`
		Blur *int    `json:"blur"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return errJSON("壁纸参数格式错误")
	}

	a.mu.Lock()
	c := a.cfg
	a.mu.Unlock()

	if p.Mode != nil {
		switch *p.Mode {
		case config.WallpaperPreset, config.WallpaperCustom, config.WallpaperPure:
			c.WallpaperMode = *p.Mode
		default:
			return errJSON("未知的壁纸模式：" + *p.Mode)
		}
	}
	if p.Fog != nil {
		c.WallpaperFog = clampPct(*p.Fog)
	}
	if p.Blur != nil {
		c.WallpaperBlur = clampPct(*p.Blur)
	}
	if p.Path != nil {
		c.WallpaperPath = strings.TrimSpace(*p.Path)
	}

	if c.WallpaperMode == config.WallpaperPreset || c.WallpaperMode == config.WallpaperCustom {
		presets := wallpaper.ListPresets(wallpaper.ResolveDir())
		if c.WallpaperMode == config.WallpaperPreset {
			if c.WallpaperPath == "" && len(presets) > 0 {
				c.WallpaperPath = presets[0].Path
			} else if idx := wallpaper.FindPreset(presets, c.WallpaperPath); idx >= 0 {
				c.WallpaperPath = presets[idx].Path
			}
		}
		if c.WallpaperPath != "" {
			fi, err := os.Stat(c.WallpaperPath)
			if err != nil || fi.IsDir() {
				return errJSON("壁纸文件不存在或无法访问：" + c.WallpaperPath)
			}
			if !wallpaper.SupportedExt(c.WallpaperPath) {
				return errJSON("不支持的图片格式（请选 PNG / JPG / BMP）")
			}
		}
	}

	c = c.Normalize()
	if err := config.Save(c); err != nil {
		return errJSON(err.Error())
	}

	a.mu.Lock()
	a.cfg = c
	a.mu.Unlock()

	return okJSON(a.currentWallpaperPayload())
}

func (a *App) pickWallpaper() string {
	a.mu.Lock()
	w := a.wv
	cfg := a.cfg
	a.mu.Unlock()

	initialDir := wallpaper.ResolveDir()
	if cfg.WallpaperMode == config.WallpaperCustom && cfg.WallpaperPath != "" {
		if fi, err := os.Stat(filepath.Dir(cfg.WallpaperPath)); err == nil && fi.IsDir() {
			initialDir = filepath.Dir(cfg.WallpaperPath)
		}
	}

	var owner uintptr
	if w != nil {
		owner = uintptr(w.Window())
	}

	// 原生模态对话框自带消息循环，在 UI 线程调用不会卡死界面，且父窗口归属正确。
	path, err := winapi.PickImageFile(owner, initialDir)
	if err != nil {
		return errJSON(err.Error())
	}
	if path == "" {
		return okJSON(wallpaperPayload{Cancelled: true})
	}
	if !wallpaper.SupportedExt(path) {
		return errJSON("不支持该文件格式，请选择 PNG / JPG / JPEG / BMP 图片")
	}

	// 先验证能解码，再写入配置（顺便填充缓存）
	if _, err := a.encodedWallpaper(path); err != nil {
		return errJSON("所选图片无法读取：" + err.Error())
	}

	a.mu.Lock()
	c := a.cfg
	c.WallpaperMode = config.WallpaperCustom
	c.WallpaperPath = path
	a.mu.Unlock()

	c = c.Normalize()
	if err := config.Save(c); err != nil {
		return errJSON(err.Error())
	}
	a.mu.Lock()
	a.cfg = c
	a.mu.Unlock()

	return okJSON(a.currentWallpaperPayload())
}
