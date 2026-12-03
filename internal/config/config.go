// Package config 负责加载和校验启动配置。
// 运行时可修改的开关不在这里，见 service.SettingService。
package config

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	Bot     Bot     `mapstructure:"bot"`
	Web     Web     `mapstructure:"web"`
	Captcha Captcha `mapstructure:"captcha"`
	DB      DB      `mapstructure:"db"`
}

type Bot struct {
	Token        string  `mapstructure:"token"`
	Mode         string  `mapstructure:"mode"` // polling | webhook
	AdminGroupID int64   `mapstructure:"admin_group_id"`
	AdminIDs     []int64 `mapstructure:"admin_ids"`
}

type Web struct {
	Listen    string `mapstructure:"listen"`
	PublicURL string `mapstructure:"public_url"`
}

type Captcha struct {
	Turnstile Turnstile `mapstructure:"turnstile"`
	Cap       Cap       `mapstructure:"cap"`
}

type Turnstile struct {
	SiteKey string `mapstructure:"site_key"`
	Secret  string `mapstructure:"secret"`
}

type Cap struct {
	URL        string `mapstructure:"url"`
	SiteKey    string `mapstructure:"site_key"`
	Secret     string `mapstructure:"secret"`
	SelfAssets bool   `mapstructure:"self_assets"` // 从自建 Cap 的 /assets/ 加载 widget.js 及 wasm（需在 Cap 开启 Widget files / Asset Server）
	WidgetURL  string `mapstructure:"widget_url"`  // 可选：自定义 widget 脚本完整地址，覆盖默认 CDN 与 self_assets
	WasmURL    string `mapstructure:"wasm_url"`    // 可选：自定义 cap_wasm_bg.wasm 地址（window.CAP_CUSTOM_WASM_URL）
	HashWXURL  string `mapstructure:"hashwx_url"`  // 可选：自定义 hashwx.wasm 地址（window.CAP_CUSTOM_HASHWX_URL）
}

type DB struct {
	Path string `mapstructure:"path"`
}

const (
	ModePolling = "polling"
	ModeWebhook = "webhook"
)

// Load 读取配置文件，环境变量（前缀 DBMTG_，如 DBMTG_BOT_TOKEN）可覆盖文件中的值
func Load(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetDefault("bot.mode", ModePolling)
	v.SetDefault("web.listen", ":8080")
	v.SetDefault("db.path", "data/dbmtg.db")
	v.SetDefault("captcha.cap.self_assets", false)
	v.SetDefault("captcha.cap.widget_url", "")
	v.SetDefault("captcha.cap.wasm_url", "")
	v.SetDefault("captcha.cap.hashwx_url", "")
	v.SetEnvPrefix("DBMTG")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	if err := v.ReadInConfig(); err != nil {
		return nil, err
	}
	var c Config
	if err := v.Unmarshal(&c); err != nil {
		return nil, err
	}
	c.Web.PublicURL = strings.TrimRight(c.Web.PublicURL, "/")
	c.Captcha.Cap.URL = strings.TrimRight(c.Captcha.Cap.URL, "/")
	c.Captcha.Cap.WidgetURL = strings.TrimSpace(c.Captcha.Cap.WidgetURL)
	c.Captcha.Cap.WasmURL = strings.TrimSpace(c.Captcha.Cap.WasmURL)
	c.Captcha.Cap.HashWXURL = strings.TrimSpace(c.Captcha.Cap.HashWXURL)
	return &c, c.validate()
}

func (c *Config) validate() error {
	switch {
	case c.Bot.Token == "":
		return fmt.Errorf("bot.token 未配置")
	case c.Web.PublicURL != "" && !strings.HasPrefix(c.Web.PublicURL, "https://"):
		return fmt.Errorf("web.public_url 必须是 https:// 地址（Telegram Mini App 要求）")
	case c.Bot.Mode != ModePolling && c.Bot.Mode != ModeWebhook:
		return fmt.Errorf("bot.mode 只能是 polling 或 webhook")
	case c.Bot.Mode == ModeWebhook && c.Web.PublicURL == "":
		return fmt.Errorf("webhook 模式需要配置 web.public_url")
	}
	return nil
}

// SetupMode 未配置管理群或管理员时进入初始化模式：机器人只回复会话 ID，方便填写配置
func (c *Config) SetupMode() bool { return c.Bot.AdminGroupID == 0 || len(c.Bot.AdminIDs) == 0 }

func (c *Config) IsAdmin(id int64) bool { return slices.Contains(c.Bot.AdminIDs, id) }
