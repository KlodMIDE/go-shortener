package app

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"shortener/internal/auth"
	"shortener/internal/storage"
)

const maxBodySize = 64 << 10

type service struct {
	baseURL string
	cookies *auth.Signer
	links   *storage.Memory
}

func New(baseURL string, secret []byte) http.Handler {
	s := &service{
		baseURL: strings.TrimRight(baseURL, "/"),
		cookies: auth.NewSigner(secret),
		links:   storage.NewMemory(),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/shorten", s.shorten)
	mux.HandleFunc("GET /api/user/urls", s.list)
	mux.HandleFunc("GET /{id}", s.redirect)
	return mux
}

func (s *service) identify(w http.ResponseWriter, r *http.Request, rejectMalformed bool) (string, bool) {
	id, err := s.cookies.Read(r)
	if err == nil {
		return id, true
	}
	if rejectMalformed && errors.Is(err, auth.ErrMalformed) {
		http.Error(w, "Некорректная cookie user_id", http.StatusUnauthorized)
		return "", false
	}
	id, err = s.cookies.Issue(w)
	if err != nil {
		log.Printf("Ошибка создания cookie: %v", err)
		http.Error(w, "Не удалось создать пользователя", http.StatusInternalServerError)
		return "", false
	}
	return id, true
}

func (s *service) shorten(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.identify(w, r, false)
	if !ok {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodySize))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "Тело запроса превышает 64 КиБ", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "Не удалось прочитать тело запроса", http.StatusBadRequest)
		}
		return
	}
	var input struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(body, &input); err != nil {
		http.Error(w, "Ожидается JSON с полем url", http.StatusBadRequest)
		return
	}
	if !validURL(input.URL) {
		http.Error(w, "Укажите полный URL со схемой http или https", http.StatusBadRequest)
		return
	}

	id := s.links.Add(userID, input.URL)
	writeJSON(w, http.StatusCreated, map[string]string{"result": s.baseURL + "/" + id})
}

func validURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") &&
		u.Hostname() != "" && !strings.ContainsFunc(raw, unicode.IsSpace)
}

func (s *service) redirect(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.identify(w, r, false); !ok {
		return
	}
	original, found := s.links.Lookup(r.PathValue("id"))
	if !found {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, original, http.StatusTemporaryRedirect)
}

type userURL struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

func (s *service) list(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	userID, ok := s.identify(w, r, true)
	if !ok {
		return
	}
	links := s.links.ByUser(userID)
	if len(links) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	result := make([]userURL, len(links))
	for i, link := range links {
		result[i] = userURL{ShortURL: s.baseURL + "/" + link.ID, OriginalURL: link.OriginalURL}
	}
	writeJSON(w, http.StatusOK, result)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("Ошибка отправки JSON: %v", err)
	}
}
