package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"shortener/internal/app"
)

const (
	baseURL  = "http://localhost:8080"
	listPath = "/api/user/urls"
)

type link struct {
	Short    string `json:"short_url"`
	Original string `json:"original_url"`
}

func request(t *testing.T, h http.Handler, method, path, body string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("%s %s: статус %d, ожидался %d, тело %q", method, path, w.Code, want, w.Body)
	}
	if want == http.StatusNoContent && w.Body.Len() != 0 {
		t.Fatalf("ожидался пустой ответ 204, получено %q", w.Body)
	}
	if want == http.StatusCreated || want == http.StatusOK {
		if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
			t.Errorf("ожидался JSON, получен Content-Type %q", got)
		}
	}
	return w
}

func userCookie(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == "user_id" && c.Value != "" {
			return c
		}
	}
	t.Fatal("сервер не выдал cookie user_id")
	return nil
}

func shorten(t *testing.T, h http.Handler, cookie *http.Cookie, original string) (link, *httptest.ResponseRecorder) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"url": original})
	if err != nil {
		t.Fatal(err)
	}
	w := request(t, h, "POST", "/api/shorten", string(body), cookie, http.StatusCreated)
	var resp struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	id, ok := strings.CutPrefix(resp.Result, baseURL+"/")
	if !ok || id == "" || strings.ContainsAny(id, "/?#") {
		t.Fatalf("некорректная короткая ссылка %q", resp.Result)
	}
	return link{Short: resp.Result, Original: original}, w
}

func checkLinks(t *testing.T, h http.Handler, cookie *http.Cookie, want ...link) {
	t.Helper()
	w := request(t, h, "GET", listPath, "", cookie, http.StatusOK)
	var got []link
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("получено %d ссылок, ожидалось %d", len(got), len(want))
	}
	for _, item := range want {
		if !slices.Contains(got, item) {
			t.Errorf("в списке %v нет ссылки %v", got, item)
		}
	}
}

func TestShortenAndRedirect(t *testing.T) {
	h := app.New(baseURL, []byte("test-secret"))
	item, w := shorten(t, h, nil, "https://example.com/a%20b?q=go&lang=ru#top")
	owner := userCookie(t, w)
	checkLinks(t, h, owner, item)

	path := strings.TrimPrefix(item.Short, baseURL)
	redirect := request(t, h, "GET", path, "", nil, http.StatusTemporaryRedirect)
	if got := redirect.Header().Get("Location"); got != item.Original {
		t.Errorf("Location = %q, ожидался %q", got, item.Original)
	}
	request(t, h, "GET", "/unknown-id", "", nil, http.StatusNotFound)
}

func TestUserIsolation(t *testing.T) {
	h := app.New(baseURL, []byte("test-secret"))
	first, w := shorten(t, h, nil, "https://example.com/first")
	alice := userCookie(t, w)
	second, _ := shorten(t, h, alice, "https://example.com/second")
	third, w := shorten(t, h, nil, "http://example.org/third")
	bob := userCookie(t, w)
	if first.Short == second.Short || first.Short == third.Short || second.Short == third.Short {
		t.Fatal("разные URL получили одинаковый идентификатор")
	}
	checkLinks(t, h, alice, first, second)
	checkLinks(t, h, bob, third)
}

func TestEmptyListAndMalformedCookie(t *testing.T) {
	h := app.New(baseURL, []byte("test-secret"))
	w := request(t, h, "GET", listPath, "", nil, http.StatusNoContent)
	request(t, h, "GET", listPath, "", userCookie(t, w), http.StatusNoContent)
	for _, value := range []string{"", ":signature", "missing-separator"} {
		c := &http.Cookie{Name: "user_id", Value: value}
		request(t, h, "GET", listPath, "", c, http.StatusUnauthorized)
		item, created := shorten(t, h, c, "https://example.com/new")
		checkLinks(t, h, userCookie(t, created), item)
	}
}

func TestTamperedSignature(t *testing.T) {
	h := app.New(baseURL, []byte("test-secret"))
	first, w := shorten(t, h, nil, "https://example.com/private")
	owner := userCookie(t, w)

	fake := *owner
	last := len(fake.Value) - 1
	digit := "0"
	if fake.Value[last] == '0' {
		digit = "1"
	}
	fake.Value = fake.Value[:last] + digit
	empty := request(t, h, "GET", listPath, "", &fake, http.StatusNoContent)
	guest := userCookie(t, empty)
	if guest.Value == owner.Value || guest.Value == fake.Value {
		t.Fatal("после подмены подписи ожидался новый пользователь")
	}
	second, w := shorten(t, h, &fake, "https://example.org/another")
	checkLinks(t, h, userCookie(t, w), second)
	checkLinks(t, h, owner, first)
}

func TestInvalidInput(t *testing.T) {
	h := app.New(baseURL, []byte("test-secret"))
	cookie := userCookie(t, request(t, h, "GET", listPath, "", nil, http.StatusNoContent))
	for _, body := range []string{
		"", "{", "{}", "null", `{"url":42}`, `{"url":""}`, `{"url":"/relative"}`,
		`{"url":"https://"}`, `{"url":"ftp://example.org"}`, `{"url":"https://example.com"} {}`,
		`{"url":"https://example.com/a b"}`, `{"url":"https://example.com/\nnext"}`,
	} {
		t.Run(body, func(t *testing.T) {
			request(t, h, "POST", "/api/shorten", body, cookie, http.StatusBadRequest)
		})
	}
	tooLarge := `{"url":"https://example.com/` + strings.Repeat("x", 64<<10) + `"}`
	request(t, h, "POST", "/api/shorten", tooLarge, cookie, http.StatusRequestEntityTooLarge)
	request(t, h, "GET", listPath, "", cookie, http.StatusNoContent)
}

func TestWrongMethod(t *testing.T) {
	h := app.New(baseURL, []byte("test-secret"))
	request(t, h, "GET", "/api/shorten", "", nil, http.StatusMethodNotAllowed)
	request(t, h, "POST", listPath, "", nil, http.StatusMethodNotAllowed)
	request(t, h, "DELETE", "/1", "", nil, http.StatusMethodNotAllowed)
}
