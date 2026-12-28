// Package config 负责应用的本地配置（版本根目录）。
//
// 配置放在 %LOCALAPPDATA%\GoSwitch 而不是 exe 同目录：程序可能被放到只读位置
// （例如 Program Files），写入会失败。
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const appDirName = "GoSwitch"

// DefaultRoot 是本机 Go 版本的实际存放位置。
const DefaultRoot = `D:\Develop\Work Files\Go Files\Go`

// 壁纸模式。
const (
	WallpaperPreset = "preset" // 预设壁纸库中的某一张
	WallpaperCustom = "custom" // 用户自选的本地图片
	WallpaperPure   = "pure"   // 纯色渐变背景
)

// Config 是持久化配置。
type Config struct {
	Root string `json:"root"`

	// 壁纸偏好：Fog / Blur 均为 0–100 的百分比。
	WallpaperMode string `json:"wallpaperMode"`
	WallpaperPath string `json:"wallpaperPath"`
	WallpaperFog  int    `json:"wallpaperFog"`
	WallpaperBlur int    `json:"wallpaperBlur"`
}

// Default 返回默认配置。
func Default() Config {
	return Config{
		Root:          DefaultRoot,
		WallpaperMode: WallpaperPreset,
		WallpaperFog:  60,
		WallpaperBlur: 20,
	}
}

// Normalize 补齐空字段并把数值收敛到合法范围。
func (c Config) Normalize() Config {
	if c.Root == "" {
		c.Root = DefaultRoot
	}
	switch c.WallpaperMode {
	case WallpaperPreset, WallpaperCustom, WallpaperPure:
	default:
		// 旧版本配置没有壁纸字段，回退默认壁纸与默认参数。
		c.WallpaperMode = WallpaperPreset
		c.WallpaperFog = 60
		c.WallpaperBlur = 20
	}
	c.WallpaperFog = clampPercent(c.WallpaperFog)
	c.WallpaperBlur = clampPercent(c.WallpaperBlur)
	return c
}

func clampPercent(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// LocalDir 返回配置与日志的根目录，不存在时创建。
func LocalDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("无法定位 LOCALAPPDATA：%w", err)
		}
		base = filepath.Join(home, "AppData", "Local")
	}
	dir := filepath.Join(base, appDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建配置目录失败：%w", err)
	}
	return dir, nil
}

// TmpDir 返回提权任务与临时文件的目录。
func TmpDir() (string, error) {
	dir, err := LocalDir()
	if err != nil {
		return "", err
	}
	tmp := filepath.Join(dir, "tmp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return "", fmt.Errorf("创建临时目录失败：%w", err)
	}
	return tmp, nil
}

// LogDir 返回日志目录。
func LogDir() (string, error) {
	dir, err := LocalDir()
	if err != nil {
		return "", err
	}
	logs := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		return "", fmt.Errorf("创建日志目录失败：%w", err)
	}
	return logs, nil
}

// FilePath 返回配置文件路径。
func FilePath() (string, error) {
	dir, err := LocalDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// Load 读取配置。文件不存在时返回默认值；内容损坏时备份并回退默认值。
func Load() (Config, error) {
	path, err := FilePath()
	if err != nil {
		return Default(), err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Default(), fmt.Errorf("读取配置失败：%w", err)
	}

	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		_ = os.Rename(path, path+".bak")
		return Default(), fmt.Errorf("配置文件损坏，已备份为 config.json.bak 并回退默认值：%w", err)
	}

	return c.Normalize(), nil
}

// Save 原子写入配置：先写临时文件再改名，避免断电留下半个文件。
func Save(c Config) error {
	path, err := FilePath()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置失败：%w", err)
	}
	data = append(data, '\n')

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("写入配置文件失败：%w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存配置文件失败：%w", err)
	}
	return nil
}

// ValidateRoot 校验版本根目录是否可用。
func ValidateRoot(root string) error {
	if root == "" {
		return errors.New("版本根目录不能为空")
	}
	if !filepath.IsAbs(root) {
		return fmt.Errorf("必须是绝对路径：%s", root)
	}
	fi, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("目录不存在或无法访问：%s", root)
	}
	if !fi.IsDir() {
		return fmt.Errorf("不是文件夹：%s", root)
	}
	return nil
}
