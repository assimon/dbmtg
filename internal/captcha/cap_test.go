package captcha

import (
	"strings"
	"testing"

	"github.com/assimon/dbmtg/internal/config"
)

func TestCapWidgetDefault(t *testing.T) {
	c := &Cap{URL: "https://cap.example.com", SiteKey: "key123", Secret: "sec"}
	got := string(c.Widget())

	if !strings.Contains(got, `<script src="`+defaultCapWidgetURL+`"></script>`) {
		t.Fatalf("expected default widget URL %q, got:\n%s", defaultCapWidgetURL, got)
	}
	if strings.Contains(got, "CAP_CUSTOM_WASM_URL") || strings.Contains(got, "CAP_CUSTOM_HASHWX_URL") {
		t.Fatalf("unexpected custom wasm globals in default mode:\n%s", got)
	}
	if !strings.Contains(got, `data-cap-api-endpoint="https://cap.example.com/key123/"`) {
		t.Fatalf("missing api endpoint, got:\n%s", got)
	}
	if !strings.Contains(got, `addEventListener("solve"`) || !strings.Contains(got, "onCaptchaToken") {
		t.Fatalf("missing solve event listener, got:\n%s", got)
	}
	if !strings.Contains(got, `addEventListener("error"`) || !strings.Contains(got, "onCaptchaError") {
		t.Fatalf("missing error event listener, got:\n%s", got)
	}
}

func TestCapWidgetSelfAssets(t *testing.T) {
	c := &Cap{
		URL:        "https://cap.example.com/",
		SiteKey:    "key123",
		Secret:     "sec",
		SelfAssets: true,
	}
	got := string(c.Widget())

	wantWasm := `window.CAP_CUSTOM_WASM_URL="https://cap.example.com/assets/cap_wasm_bg.wasm";`
	wantHashWX := `window.CAP_CUSTOM_HASHWX_URL="https://cap.example.com/assets/hashwx.wasm";`
	wantWidget := `<script src="https://cap.example.com/assets/widget.js"></script>`

	wasmIdx := strings.Index(got, wantWasm)
	hashwxIdx := strings.Index(got, wantHashWX)
	widgetIdx := strings.Index(got, wantWidget)
	if wasmIdx < 0 || hashwxIdx < 0 || widgetIdx < 0 {
		t.Fatalf("missing self-hosted asset tags, got:\n%s", got)
	}
	if wasmIdx > widgetIdx || hashwxIdx > widgetIdx {
		t.Fatalf("custom wasm globals must appear before widget script, got:\n%s", got)
	}
	if !strings.Contains(got, `data-cap-api-endpoint="https://cap.example.com/key123/"`) {
		t.Fatalf("endpoint should not have double slash, got:\n%s", got)
	}
}

func TestCapWidgetOverrides(t *testing.T) {
	t.Run("widget_url alone", func(t *testing.T) {
		c := &Cap{
			URL:       "https://cap.example.com",
			SiteKey:   "k",
			WidgetURL: "https://cdn.example.com/cap/widget.js",
		}
		got := string(c.Widget())
		if !strings.Contains(got, `<script src="https://cdn.example.com/cap/widget.js"></script>`) {
			t.Fatalf("expected custom widget URL, got:\n%s", got)
		}
		if strings.Contains(got, "CAP_CUSTOM_WASM_URL") || strings.Contains(got, "CAP_CUSTOM_HASHWX_URL") {
			t.Fatalf("unexpected custom wasm globals:\n%s", got)
		}
	})

	t.Run("wasm_url and hashwx_url alone", func(t *testing.T) {
		c := &Cap{
			URL:       "https://cap.example.com",
			SiteKey:   "k",
			WasmURL:   "https://cdn.example.com/cap.wasm",
			HashWXURL: "https://cdn.example.com/hashwx.wasm",
		}
		got := string(c.Widget())
		if !strings.Contains(got, `window.CAP_CUSTOM_WASM_URL="https://cdn.example.com/cap.wasm";`) {
			t.Fatalf("missing custom wasm URL, got:\n%s", got)
		}
		if !strings.Contains(got, `window.CAP_CUSTOM_HASHWX_URL="https://cdn.example.com/hashwx.wasm";`) {
			t.Fatalf("missing custom hashwx URL, got:\n%s", got)
		}
		if !strings.Contains(got, `<script src="`+defaultCapWidgetURL+`"></script>`) {
			t.Fatalf("expected default widget URL, got:\n%s", got)
		}
	})

	t.Run("self_assets with explicit widget_url override", func(t *testing.T) {
		c := &Cap{
			URL:        "https://cap.example.com",
			SiteKey:    "k",
			SelfAssets: true,
			WidgetURL:  "https://mirror.example.com/widget.js",
		}
		got := string(c.Widget())
		if !strings.Contains(got, `<script src="https://mirror.example.com/widget.js"></script>`) {
			t.Fatalf("explicit widget_url should override self_assets, got:\n%s", got)
		}
		if !strings.Contains(got, `window.CAP_CUSTOM_WASM_URL="https://cap.example.com/assets/cap_wasm_bg.wasm";`) {
			t.Fatalf("wasm URL should still come from self_assets, got:\n%s", got)
		}
		if !strings.Contains(got, `window.CAP_CUSTOM_HASHWX_URL="https://cap.example.com/assets/hashwx.wasm";`) {
			t.Fatalf("hashwx URL should still come from self_assets, got:\n%s", got)
		}
	})
}

func TestCapWidgetEscaping(t *testing.T) {
	c := &Cap{
		URL:       `https://cap.example.com`,
		SiteKey:   `key"`,
		WidgetURL: `https://evil.example.com/w.js" onload="alert(1)`,
		WasmURL:   `https://evil.example.com/</script><script>alert(1)</script>`,
		HashWXURL: `https://evil.example.com/"</script>`,
	}
	got := string(c.Widget())

	// 内联配置脚本中不应出现未转义的 </script>
	inlineEnd := strings.Index(got, "</script>")
	if inlineEnd < 0 {
		t.Fatalf("missing closing script tag: %s", got)
	}
	inlineBody := got[:inlineEnd]
	if strings.Contains(inlineBody, "</script") || !strings.Contains(inlineBody, `\u003c/script\u003e`) {
		t.Fatalf("inline script must escape </script>, got:\n%s", inlineBody)
	}
	if !strings.Contains(got, `src="https://evil.example.com/w.js&#34; onload=&#34;alert(1)"`) {
		t.Fatalf("widget src attribute not HTML-escaped, got:\n%s", got)
	}
	if !strings.Contains(got, `data-cap-api-endpoint="https://cap.example.com/key&#34;/"`) {
		t.Fatalf("endpoint attribute not HTML-escaped, got:\n%s", got)
	}
}

func TestFromConfigPropagatesCapAssets(t *testing.T) {
	ps := FromConfig(config.Captcha{
		Cap: config.Cap{
			URL:        "https://cap.example.com",
			SiteKey:    "k",
			Secret:     "s",
			SelfAssets: true,
			WidgetURL:  "https://cdn.example.com/widget.js",
			WasmURL:    "https://cdn.example.com/cap.wasm",
			HashWXURL:  "https://cdn.example.com/hashwx.wasm",
		},
	})
	if len(ps) != 1 {
		t.Fatalf("len(ps) = %d, want 1", len(ps))
	}
	c, ok := ps[0].(*Cap)
	if !ok {
		t.Fatalf("provider type = %T, want *Cap", ps[0])
	}
	if !c.SelfAssets ||
		c.WidgetURL != "https://cdn.example.com/widget.js" ||
		c.WasmURL != "https://cdn.example.com/cap.wasm" ||
		c.HashWXURL != "https://cdn.example.com/hashwx.wasm" {
		t.Fatalf("fields not propagated: %+v", c)
	}
}
