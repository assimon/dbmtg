package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/assimon/dbmtg/internal/captcha"
	"github.com/assimon/dbmtg/internal/config"
	"github.com/assimon/dbmtg/internal/service"
	"github.com/assimon/dbmtg/internal/store"
)

func TestVerifyPageNoStoreAndErrorHandler(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(&config.Config{}, st, nil, []captcha.Provider{
		&captcha.Cap{URL: "https://cap.example.com", SiteKey: "k", Secret: "s"},
	})
	srv := New(&config.Config{}, svc, "/verify", "", nil)

	req := httptest.NewRequest(http.MethodGet, "/verify", nil)
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want %q", got, "no-store")
	}
	body := rec.Body.String()
	if !strings.Contains(body, "onCaptchaError") {
		t.Fatalf("verify page missing onCaptchaError:\n%s", body)
	}
}
