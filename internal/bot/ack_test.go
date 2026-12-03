package bot

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/assimon/dbmtg/internal/config"
	"github.com/assimon/dbmtg/internal/service"
	"github.com/assimon/dbmtg/internal/store"
)

func TestAckRemainingSeconds(t *testing.T) {
	cases := []struct {
		name    string
		data    string
		msgDate int
		wait    int
		now     int64
		want    int64
	}{
		{name: "wait disabled", data: "ack:1000", msgDate: 1000, wait: 0, now: 1001, want: 0},
		{name: "before wait", data: "ack:1000", msgDate: 900, wait: 15, now: 1005, want: 10},
		{name: "exact wait", data: "ack:1000", msgDate: 900, wait: 15, now: 1015, want: 0},
		{name: "after wait", data: "ack:1000", msgDate: 900, wait: 15, now: 1020, want: 0},
		{name: "legacy button fallback to msgDate", data: "ack", msgDate: 1000, wait: 10, now: 1003, want: 7},
		{name: "invalid timestamp fallback to msgDate", data: "ack:bad", msgDate: 1000, wait: 10, now: 1004, want: 6},
		{name: "no timestamp available", data: "ack", msgDate: 0, wait: 10, now: 1004, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ackRemainingSeconds(tc.data, tc.msgDate, tc.wait, tc.now); got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestAckMarkup(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(&config.Config{}, st, nil, nil)
	b := &Bot{svc: svc}
	now := time.Unix(1700000000, 0)

	m := b.ackMarkup(now)
	btn := m.InlineKeyboard[0][0]
	if btn.Text != "✅ 我已阅读并同意" || btn.CallbackData != "ack:1700000000" {
		t.Fatalf("unexpected default markup: %+v", btn)
	}

	if err := svc.Settings.SetWelcomeWaitSeconds(15); err != nil {
		t.Fatal(err)
	}
	m = b.ackMarkup(now)
	btn = m.InlineKeyboard[0][0]
	if btn.Text != "✅ 我已阅读并同意（需阅读 15 秒）" || btn.CallbackData != "ack:1700000000" {
		t.Fatalf("unexpected wait markup: %+v", btn)
	}
}
