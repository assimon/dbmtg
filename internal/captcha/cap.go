package captcha

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"strings"
)

const defaultCapWidgetURL = "https://cdn.jsdelivr.net/npm/cap-widget@0.1.65"

// Cap 自建的 Cap Standalone / capd 服务
// https://github.com/tiagozip/cap
type Cap struct {
	URL, SiteKey, Secret string
	SelfAssets           bool   // 从自建 Cap 的 /assets/ 加载 widget.js 与 wasm（需在 Cap 开启 Widget files / Asset Server）
	WidgetURL            string // 可选：自定义 widget 脚本完整地址，覆盖默认 CDN 与 self_assets
	WasmURL              string // 可选：自定义 cap_wasm_bg.wasm 地址（window.CAP_CUSTOM_WASM_URL）
	HashWXURL            string // 可选：自定义 hashwx.wasm 地址（window.CAP_CUSTOM_HASHWX_URL）
}

func (c *Cap) Name() string { return "cap" }

// assetURLs 计算最终加载的 widget 脚本与可选 WASM 地址。
// 优先级：显式自定义地址 > self_assets（自建 Cap /assets/）> 默认 jsDelivr CDN。
func (c *Cap) assetURLs() (widgetURL, wasmURL, hashwxURL string) {
	base := strings.TrimRight(c.URL, "/")
	widgetURL = defaultCapWidgetURL
	if c.SelfAssets && base != "" {
		widgetURL = base + "/assets/widget.js"
		wasmURL = base + "/assets/cap_wasm_bg.wasm"
		hashwxURL = base + "/assets/hashwx.wasm"
	}
	if c.WidgetURL != "" {
		widgetURL = c.WidgetURL
	}
	if c.WasmURL != "" {
		wasmURL = c.WasmURL
	}
	if c.HashWXURL != "" {
		hashwxURL = c.HashWXURL
	}
	return widgetURL, wasmURL, hashwxURL
}

func (c *Cap) Widget() template.HTML {
	widgetURL, wasmURL, hashwxURL := c.assetURLs()
	var b strings.Builder
	// 必须在加载 widget 脚本前设置自定义 WASM 全局变量，否则 solver 会回退到 jsDelivr
	if wasmURL != "" || hashwxURL != "" {
		b.WriteString("<script>")
		if wasmURL != "" {
			raw, _ := json.Marshal(wasmURL)
			b.WriteString("window.CAP_CUSTOM_WASM_URL=")
			b.Write(raw)
			b.WriteByte(';')
		}
		if hashwxURL != "" {
			raw, _ := json.Marshal(hashwxURL)
			b.WriteString("window.CAP_CUSTOM_HASHWX_URL=")
			b.Write(raw)
			b.WriteByte(';')
		}
		b.WriteString("</script>")
	}
	endpoint := strings.TrimRight(c.URL, "/") + "/" + c.SiteKey + "/"
	fmt.Fprintf(&b,
		`<script src="%s"></script>`+
			`<cap-widget id="cap" data-cap-api-endpoint="%s"></cap-widget>`+
			`<script>(()=>{const el=document.getElementById("cap");el.addEventListener("solve",(e)=>onCaptchaToken(e.detail.token));el.addEventListener("error",(e)=>{const d=e.detail||{};onCaptchaError([d.code,d.message].filter(Boolean).join(": "));});})();</script>`,
		html.EscapeString(widgetURL),
		html.EscapeString(endpoint),
	)
	return template.HTML(b.String())
}

func (c *Cap) Verify(ctx context.Context, token, _ string) (bool, error) {
	body, _ := json.Marshal(map[string]string{"secret": c.Secret, "response": token})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(c.URL, "/")+"/"+c.SiteKey+"/siteverify", bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	return siteverify(req)
}
