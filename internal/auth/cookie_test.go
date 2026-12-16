package auth_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shortener/internal/auth"
)

func TestSignedCookie(t *testing.T) {
	key := []byte("secret for testing")
	signer := auth.NewSigner(key)
	w := httptest.NewRecorder()
	id, err := signer.Issue(w)
	if err != nil {
		t.Fatal(err)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "user_id" || id == "" {
		t.Fatalf("ожидалась cookie user_id с непустым ID, получено %v", cookies)
	}
	c := cookies[0]
	if c.Path != "/" || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("неверные атрибуты cookie: %v", c)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id))
	want := id + ":" + hex.EncodeToString(mac.Sum(nil))
	if c.Value != want {
		t.Fatalf("получено %q, ожидалось %q", c.Value, want)
	}

	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(c)
	if got, err := signer.Read(req); err != nil || got != id {
		t.Fatalf("прочитан ID %q, ожидался %q, ошибка %v", got, id, err)
	}
	other := auth.NewSigner([]byte("another key"))
	if got, err := other.Read(req); got != "" || !errors.Is(err, auth.ErrSignature) {
		t.Errorf("с другим ключом получен ID %q, ошибка %v", got, err)
	}
}

func TestCookieErrors(t *testing.T) {
	signer := auth.NewSigner([]byte("key"))
	req := httptest.NewRequest("GET", "/", nil)
	if _, err := signer.Read(req); !errors.Is(err, http.ErrNoCookie) {
		t.Fatalf("ожидалась ошибка отсутствия cookie, получено %v", err)
	}
	w := httptest.NewRecorder()
	if _, err := signer.Issue(w); err != nil {
		t.Fatal(err)
	}
	_, signature, _ := strings.Cut(w.Result().Cookies()[0].Value, ":")
	for _, tc := range []struct {
		value string
		want  error
	}{
		{"", auth.ErrMalformed},
		{"only-id", auth.ErrMalformed},
		{":" + signature, auth.ErrMalformed},
		{"id:", auth.ErrMalformed},
		{"id:a:b", auth.ErrMalformed},
		{"other:" + signature, auth.ErrSignature},
		{"id:wrong", auth.ErrSignature},
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.AddCookie(&http.Cookie{Name: "user_id", Value: tc.value})
		if got, err := signer.Read(req); got != "" || !errors.Is(err, tc.want) {
			t.Errorf("для %q получены ID %q и ошибка %v, ожидалась %v", tc.value, got, err, tc.want)
		}
	}
}
