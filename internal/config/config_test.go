package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadCapAssetsDefaultsAndEnvOverride(t *testing.T) {
	p := writeTempConfig(t, `
bot:
  token: "123:abc"
captcha:
  cap:
    url: "https://cap.example.com/"
    site_key: "site"
    secret: "sec"
`)

	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Captcha.Cap.SelfAssets || cfg.Captcha.Cap.WidgetURL != "" || cfg.Captcha.Cap.WasmURL != "" || cfg.Captcha.Cap.HashWXURL != "" {
		t.Fatalf("unexpected non-empty defaults: %+v", cfg.Captcha.Cap)
	}
	if cfg.Captcha.Cap.URL != "https://cap.example.com" {
		t.Fatalf("URL not trimmed: %q", cfg.Captcha.Cap.URL)
	}

	t.Setenv("DBMTG_CAPTCHA_CAP_SELF_ASSETS", "true")
	t.Setenv("DBMTG_CAPTCHA_CAP_WIDGET_URL", " https://mirror.example.com/widget.js ")
	t.Setenv("DBMTG_CAPTCHA_CAP_WASM_URL", " https://mirror.example.com/cap.wasm ")
	t.Setenv("DBMTG_CAPTCHA_CAP_HASHWX_URL", " https://mirror.example.com/hashwx.wasm ")

	cfg, err = Load(p)
	if err != nil {
		t.Fatalf("Load() with env error = %v", err)
	}
	if !cfg.Captcha.Cap.SelfAssets {
		t.Fatal("expected SelfAssets=true from env")
	}
	if cfg.Captcha.Cap.WidgetURL != "https://mirror.example.com/widget.js" {
		t.Fatalf("WidgetURL = %q", cfg.Captcha.Cap.WidgetURL)
	}
	if cfg.Captcha.Cap.WasmURL != "https://mirror.example.com/cap.wasm" {
		t.Fatalf("WasmURL = %q", cfg.Captcha.Cap.WasmURL)
	}
	if cfg.Captcha.Cap.HashWXURL != "https://mirror.example.com/hashwx.wasm" {
		t.Fatalf("HashWXURL = %q", cfg.Captcha.Cap.HashWXURL)
	}
}

func TestLoadCapAssetsFromYAML(t *testing.T) {
	p := writeTempConfig(t, `
bot:
  token: "123:abc"
captcha:
  cap:
    url: "https://cap.example.com/"
    site_key: "site"
    secret: "sec"
    self_assets: true
    widget_url: "  https://cdn.example.com/widget.js  "
    wasm_url: "  https://cdn.example.com/cap_wasm_bg.wasm  "
    hashwx_url: "  https://cdn.example.com/hashwx.wasm  "
`)

	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !cfg.Captcha.Cap.SelfAssets {
		t.Fatal("expected SelfAssets=true")
	}
	if cfg.Captcha.Cap.WidgetURL != "https://cdn.example.com/widget.js" ||
		cfg.Captcha.Cap.WasmURL != "https://cdn.example.com/cap_wasm_bg.wasm" ||
		cfg.Captcha.Cap.HashWXURL != "https://cdn.example.com/hashwx.wasm" {
		t.Fatalf("unexpected parsed fields: %+v", cfg.Captcha.Cap)
	}
}
