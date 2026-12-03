package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/assimon/dbmtg/internal/telegram"
)

var (
	ErrCaptchaDisabled = errors.New("当前无需验证")
	ErrUserNotFound    = errors.New("请先私聊机器人")
	ErrBanned          = errors.New("你已被拉黑")
	ErrNeedAck         = errors.New("请先返回聊天阅读并同意须知")
	ErrAlreadyVerified = errors.New("你已通过验证，无需重复验证")
	ErrVerifyFailed    = errors.New("验证失败，请重试")
	ErrCaptchaService  = errors.New("验证服务暂时不可用，请稍后再试")
)

type VerifyService struct {
	tg       *telegram.Client
	users    *UserService
	settings *SettingService
}

// Verify 校验 captcha token；需先同意须知，失败累计次数，达到上限自动拉黑
func (s *VerifyService) Verify(ctx context.Context, userID int64, token, remoteIP string) error {
	p := s.settings.CaptchaProvider()
	if p == nil {
		return ErrCaptchaDisabled
	}
	u, err := s.users.Get(userID)
	if err != nil {
		return err
	}
	if u == nil {
		return ErrUserNotFound
	}
	if u.Banned {
		return ErrBanned
	}
	if !s.users.Acked(u) {
		return ErrNeedAck
	}
	if s.users.Verified(u) {
		return ErrAlreadyVerified
	}

	ok, err := p.Verify(ctx, token, remoteIP)
	if err != nil {
		return fmt.Errorf("%w: %s siteverify: %v", ErrCaptchaService, p.Name(), err)
	}
	if !ok {
		if err := s.users.RecordVerifyFail(ctx, u); err != nil {
			return err
		}
		if u.Banned {
			return ErrBanned
		}
		return ErrVerifyFailed
	}

	// 用独立 context，避免 HTTP 请求结束导致通知发送中断
	bg := context.WithoutCancel(ctx)
	if err := s.users.MarkVerified(bg, u); err != nil {
		return err
	}
	s.tg.Notify(bg, u.ID, 0, "✅ 验证通过！现在可以发送消息了。\n\n⚠️ 验证前发送的消息不会送达，只有验证通过后发送的消息才会送达并开始计数。", nil)
	return nil
}
