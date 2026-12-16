package auth

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
)

const cookieName = "user_id"

var (
	ErrMalformed = errors.New("неверный формат cookie user_id")
	ErrSignature = errors.New("неверная подпись cookie user_id")
)

type Signer struct {
	key []byte
}

func NewSigner(key []byte) *Signer {
	return &Signer{key: bytes.Clone(key)}
}

func (s *Signer) signature(id string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(id))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Signer) Issue(w http.ResponseWriter) (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	id := hex.EncodeToString(raw[:])
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    id + ":" + s.signature(id),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	return id, nil
}

func (s *Signer) Read(r *http.Request) (string, error) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return "", err
	}
	id, signature, ok := strings.Cut(cookie.Value, ":")
	if !ok || id == "" || signature == "" || strings.Contains(signature, ":") {
		return "", ErrMalformed
	}
	if !hmac.Equal([]byte(s.signature(id)), []byte(signature)) {
		return "", ErrSignature
	}
	return id, nil
}
