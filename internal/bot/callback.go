package bot

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/assimon/dbmtg/internal/telegram"
)

// 回调数据前缀，格式 "<前缀><动作>[:参数]"
const (
	cbSetting = "set:" // 超级管理员 /settings 面板
	cbUser    = "u:"   // 话题资料卡上的用户操作，如 u:ban:123
	cbAck     = "ack"  // 访客确认已阅读须知（可带发送时间戳 ack:<unix>）
)

func (b *Bot) onCallback(ctx context.Context, cq *models.CallbackQuery) {
	var (
		toast string
		alert bool
	)
	switch {
	case strings.HasPrefix(cq.Data, cbSetting):
		toast = b.onSettingCallback(ctx, cq, strings.TrimPrefix(cq.Data, cbSetting))
	case strings.HasPrefix(cq.Data, cbUser):
		toast = b.onUserCallback(ctx, cq, strings.TrimPrefix(cq.Data, cbUser))
	case cq.Data == cbAck || strings.HasPrefix(cq.Data, cbAck+":"):
		toast, alert = b.onAckCallback(ctx, cq)
	}
	b.tg.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{
		CallbackQueryID: cq.ID,
		Text:            toast,
		ShowAlert:       alert,
	})
}

func (b *Bot) onSettingCallback(ctx context.Context, cq *models.CallbackQuery, action string) string {
	if !b.cfg.IsAdmin(cq.From.ID) || cq.Message.Message == nil {
		return "无权限"
	}
	s := b.svc.Settings
	var err error
	switch action {
	case "captcha":
		modes := s.CaptchaModes()
		err = s.SetCaptchaMode(modes[(slices.Index(modes, s.CaptchaMode())+1)%len(modes)])
	case "confirm":
		err = s.SetWelcomeConfirm(!s.WelcomeConfirm())
	case "receipt":
		err = s.SetDeliveryReceipt(!s.DeliveryReceipt())
	case "sig":
		err = s.SetReplySignature(!s.ReplySignature())
	case "away":
		err = s.SetAwayEnabled(!s.AwayEnabled())
	default:
		return ""
	}
	if err != nil {
		return err.Error()
	}
	m := cq.Message.Message
	v := settingsView(s)
	if _, err := b.tg.EditMessageText(ctx, &tgbot.EditMessageTextParams{
		ChatID: m.Chat.ID, MessageID: m.ID, Text: v.Text, ParseMode: models.ParseModeHTML, ReplyMarkup: v.Markup,
	}); err != nil && !telegram.IsNotModified(err) {
		slog.Warn("edit settings message", "err", err)
	}
	return "已更新"
}

// onUserCallback 资料卡按钮，管理群成员都可操作
func (b *Bot) onUserCallback(ctx context.Context, cq *models.CallbackQuery, data string) string {
	if cq.Message.Message == nil || cq.Message.Message.Chat.ID != b.cfg.Bot.AdminGroupID {
		return "无权限"
	}
	action, idStr, _ := strings.Cut(data, ":")
	id, _ := strconv.ParseInt(idStr, 10, 64)
	u, err := b.svc.Users.Get(id)
	if err != nil || u == nil {
		return "用户不存在"
	}
	// 按钮只对所在话题的访客生效：防止访客借 inline bot 发来的按钮操作其他用户
	if cq.Message.Message.MessageThreadID != u.TopicID {
		return "无权限"
	}
	switch action {
	case "ban", "unban":
		if err := b.svc.Users.SetBanned(ctx, u, action == "ban"); err != nil {
			return err.Error()
		}
		if u.Banned {
			return "已拉黑"
		}
		return "已解除拉黑"
	case "unlimit", "limit", "release": // release 为旧资料卡上的「放行」按钮
		if err := b.svc.Users.SetUnlimited(ctx, u, action != "limit"); err != nil {
			return err.Error()
		}
		if u.Unlimited {
			return "已解除限制，该用户不再受未回复上限约束"
		}
		return "已恢复限制，未回复计数已清零"
	case "refresh":
		b.refreshHeader(ctx, u, true)
		return "已刷新"
	}
	return ""
}

// ackRemainingSeconds 计算访客距离可点击同意还需等待的秒数。
// 优先使用按钮回调里携带的发送时间戳，旧版无时间戳的按钮回退到消息 Date。
func ackRemainingSeconds(data string, msgDate, wait int, now int64) int64 {
	if wait <= 0 {
		return 0
	}
	var sentAt int64
	if _, raw, ok := strings.Cut(data, ":"); ok {
		if ts, err := strconv.ParseInt(raw, 10, 64); err == nil && ts > 0 {
			sentAt = ts
		}
	}
	if sentAt <= 0 && msgDate > 0 {
		sentAt = int64(msgDate)
	}
	if sentAt <= 0 {
		return 0
	}
	if rem := int64(wait) - (now - sentAt); rem > 0 {
		return rem
	}
	return 0
}

// onAckCallback 访客点击「我已阅读并同意」
func (b *Bot) onAckCallback(ctx context.Context, cq *models.CallbackQuery) (string, bool) {
	u, err := b.svc.Users.Get(cq.From.ID)
	if err != nil || u == nil || u.Banned {
		return "", false
	}
	if u.AckedAt != nil {
		if m := cq.Message.Message; m != nil {
			b.tg.EditMessageReplyMarkup(ctx, &tgbot.EditMessageReplyMarkupParams{ChatID: m.Chat.ID, MessageID: m.ID})
		}
		return "你已同意过须知", false
	}
	var msgDate int
	if m := cq.Message.Message; m != nil {
		msgDate = m.Date
	}
	if rem := ackRemainingSeconds(cq.Data, msgDate, b.svc.Settings.WelcomeWaitSeconds(), time.Now().Unix()); rem > 0 {
		return fmt.Sprintf("⏳ 请认真阅读须知，还需等待 %d 秒后再点击同意。", rem), true
	}
	if err := b.svc.Users.MarkAcked(u); err != nil {
		slog.Error("mark acked", "user", u.ID, "err", err)
		return "操作失败，请重试", false
	}
	if m := cq.Message.Message; m != nil {
		b.tg.EditMessageReplyMarkup(ctx, &tgbot.EditMessageReplyMarkupParams{ChatID: m.Chat.ID, MessageID: m.ID})
	}
	if !b.svc.Users.Verified(u) {
		b.sendVerifyPrompt(ctx, u.ID)
	} else {
		b.tg.Notify(ctx, u.ID, 0, "✅ 已同意须知，现在可以发送消息了。\n\n⚠️ 同意前发送的消息不会送达，只有现在起发送的消息才会送达并开始计数。", nil)
	}
	return "已同意须知", false
}
