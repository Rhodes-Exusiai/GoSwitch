package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigRoundTripPreservesWallpaper(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("LOCALAPPDATA", tmp)

	orig := Default()
	orig.Root = `D:\Go`
	orig.WallpaperMode = WallpaperCustom
	orig.WallpaperPath = `C:\pics\mine.jpg`
	orig.WallpaperFog = 35
	orig.WallpaperBlur = 42

	if err := Save(orig); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got != orig {
		t.Fatalf("配置往返不一致：got %+v want %+v", got, orig)
	}

	// 模拟只修改 Root 后写回（修复 setRoot 覆盖壁纸配置的场景）
	got.Root = `E:\OtherGo`
	if err := Save(got); err != nil {
		t.Fatal(err)
	}
	again, _ := Load()
	if again.WallpaperPath != orig.WallpaperPath || again.WallpaperFog != 35 || again.WallpaperBlur != 42 {
		t.Fatalf("修改 Root 后壁纸配置丢失：%+v", again)
	}
}

func TestLoadLegacyConfigGetsWallpaperDefaults(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("LOCALAPPDATA", tmp)
	dir := filepath.Join(tmp, appDirName)
	os.MkdirAll(dir, 0o755)
	// 旧版只有 root 字段
	os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"root":"D:\\Go"}`), 0o644)

	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Root != `D:\Go` {
		t.Fatalf("Root 不应被覆盖：%q", c.Root)
	}
	if c.WallpaperMode != WallpaperPreset || c.WallpaperFog != 60 || c.WallpaperBlur != 20 {
		t.Fatalf("旧配置应获得默认壁纸参数：%+v", c)
	}
}

func TestNormalizeClampsPercentAndInvalidMode(t *testing.T) {
	c := Config{WallpaperMode: "weird", WallpaperFog: -5, WallpaperBlur: 999}.Normalize()
	if c.WallpaperMode != WallpaperPreset || c.WallpaperFog != 60 || c.WallpaperBlur != 20 {
		t.Fatalf("非法模式应整体回退默认：%+v", c)
	}
	c2 := Config{WallpaperMode: WallpaperPure, WallpaperFog: 150, WallpaperBlur: -1}.Normalize()
	if c2.WallpaperFog != 100 || c2.WallpaperBlur != 0 {
		t.Fatalf("百分比应被收敛到 0-100：%+v", c2)
	}
}
