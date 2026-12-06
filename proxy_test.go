package gifsso

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSearchProxyHandlerSuccessAndSanitization(t *testing.T) {
	var gotQuery, gotCat, gotLimit, gotOffset string
	var gotAuth, gotCookie, gotAPIKey string

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("query")
		gotCat = r.URL.Query().Get("category")
		gotLimit = r.URL.Query().Get("limit")
		gotOffset = r.URL.Query().Get("offset")
		gotAuth = r.Header.Get("Authorization")
		gotCookie = r.Header.Get("Cookie")
		gotAPIKey = r.Header.Get("x-api-key")

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"items": [{"id":"1","title":"Party","description":"","tags":["party"],"sourceUrl":"","width":200,"height":200,"gifUrl":"https://media.gifs.so/assets/031079e127788392e8efd1c00256ccc1e715e96b3b38d6d538054a330d0533df.gif","mp4Url":null,"thumbnailUrl":"https://media.gifs.so/assets/21010a9eba9605a7b9e971e655f44694d662bcd8ae9030c9d0a2afa13a86db48.png"}],
			"nextOffset": 1,
			"rankingVersion": "catalog",
			"total": 42
		}`))
	}))
	defer upstream.Close()

	client := NewClient(WithBaseURL(upstream.URL), WithAPIKey("gifs_server_only_secret"))
	handler := NewSearchProxyHandler(client)

	// Send browser headers that must NOT be forwarded, plus oversized limit/offset and q fallback
	req := httptest.NewRequest(http.MethodGet, "/api/gifs?q=party&category=happy&limit=500&offset=999999", nil)
	req.Header.Set("Authorization", "Bearer browser-session-token")
	req.Header.Set("Cookie", "session=abc")
	req.Header.Set("x-api-key", "browser-fake-key")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q", ct)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("missing nosniff header")
	}
	if rec.Header().Get("Cache-Control") != "private, max-age=60" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}

	if gotQuery != "party" || gotCat != "happy" || gotLimit != "100" || gotOffset != "20000" {
		t.Errorf("clamped params mismatch: query=%q cat=%q limit=%q offset=%q", gotQuery, gotCat, gotLimit, gotOffset)
	}
	if gotAuth != "" || gotCookie != "" {
		t.Errorf("incoming sensitive headers forwarded: auth=%q cookie=%q", gotAuth, gotCookie)
	}
	if gotAPIKey != "gifs_server_only_secret" {
		t.Errorf("upstream x-api-key = %q, want server key", gotAPIKey)
	}
	if strings.Contains(rec.Body.String(), "gifs_server_only_secret") {
		t.Fatal("server API key leaked into proxy response")
	}

	var decoded SearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if len(decoded.Items) != 1 || decoded.Total != 42 {
		t.Errorf("unexpected decoded payload: %+v", decoded)
	}

	// HEAD request must return headers and empty body
	headReq := httptest.NewRequest(http.MethodHead, "/api/gifs?query=party", nil)
	headRec := httptest.NewRecorder()
	handler.ServeHTTP(headRec, headReq)
	if headRec.Code != http.StatusOK || headRec.Body.Len() != 0 {
		t.Errorf("HEAD status=%d bodyLen=%d, want 200 and 0", headRec.Code, headRec.Body.Len())
	}

	// Rune-safe truncation on multibyte UTF-8 query > 200 runes
	longQuery := strings.Repeat("🔥", 250)
	truncReq := httptest.NewRequest(http.MethodGet, "/api/gifs?query="+longQuery, nil)
	truncRec := httptest.NewRecorder()
	handler.ServeHTTP(truncRec, truncReq)
	if truncRec.Code != http.StatusOK {
		t.Fatalf("UTF-8 query status = %d", truncRec.Code)
	}
	if len([]rune(gotQuery)) != 200 {
		t.Errorf("truncated rune length = %d, want 200", len([]rune(gotQuery)))
	}
}

func TestSearchProxyHandlerValidationAndErrorMapping(t *testing.T) {
	var upstreamStatus atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code := int(upstreamStatus.Load())
		w.Header().Set("Content-Type", "application/json")
		switch code {
		case http.StatusTooManyRequests:
			w.Header().Set("Retry-After", "17")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"Rate limit exceeded"}`))
		case http.StatusUnauthorized:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Unauthorized"}`))
		case http.StatusServiceUnavailable:
			w.Header().Set("Retry-After", "8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"Unavailable"}`))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"items":[],"nextOffset":null,"rankingVersion":"catalog","total":0}`))
		}
	}))
	defer upstream.Close()

	handler := NewSearchProxyHandler(NewClient(WithBaseURL(upstream.URL), WithAPIKey("gifs_secret_key")))

	// Disallowed HTTP method
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, httptest.NewRequest(http.MethodPost, "/api/gifs", nil))
	if postRec.Code != http.StatusMethodNotAllowed || postRec.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST status=%d allow=%q", postRec.Code, postRec.Header().Get("Allow"))
	}

	// Bad limit & offset
	for _, path := range []string{"/api/gifs?limit=abc", "/api/gifs?limit=-1", "/api/gifs?offset=abc", "/api/gifs?offset=-5"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", path, rec.Code)
		}
	}

	// Upstream 429 forwards 429 + Retry-After
	upstreamStatus.Store(http.StatusTooManyRequests)
	rec429 := httptest.NewRecorder()
	handler.ServeHTTP(rec429, httptest.NewRequest(http.MethodGet, "/api/gifs?query=cat", nil))
	if rec429.Code != http.StatusTooManyRequests || rec429.Header().Get("Retry-After") != "17" {
		t.Errorf("429 forwarding mismatch: status=%d retry=%q", rec429.Code, rec429.Header().Get("Retry-After"))
	}

	// Upstream 401 maps to 502 (does not leak key failure as client 401)
	upstreamStatus.Store(http.StatusUnauthorized)
	rec401 := httptest.NewRecorder()
	handler.ServeHTTP(rec401, httptest.NewRequest(http.MethodGet, "/api/gifs?query=cat", nil))
	if rec401.Code != http.StatusBadGateway {
		t.Errorf("upstream 401 mapped to %d, want 502", rec401.Code)
	}

	// Upstream 503 forwards 503 + Retry-After
	upstreamStatus.Store(http.StatusServiceUnavailable)
	rec503 := httptest.NewRecorder()
	handler.ServeHTTP(rec503, httptest.NewRequest(http.MethodGet, "/api/gifs?query=cat", nil))
	if rec503.Code != http.StatusServiceUnavailable || rec503.Header().Get("Retry-After") != "8" {
		t.Errorf("503 forwarding mismatch: status=%d retry=%q", rec503.Code, rec503.Header().Get("Retry-After"))
	}
}

func TestSearchProxyHandlerTimeoutNilClientAndConcurrency(t *testing.T) {
	// Nil client should not panic
	if h := NewSearchProxyHandler(nil); h == nil {
		t.Fatal("NewSearchProxyHandler(nil) returned nil")
	}

	// Timeout -> 504
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(200 * time.Millisecond):
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()

	slowHandler := NewSearchProxyHandler(NewClient(WithBaseURL(slow.URL), WithTimeout(25*time.Millisecond)))
	rec := httptest.NewRecorder()
	slowHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/gifs?query=slow", nil))
	if rec.Code != http.StatusGatewayTimeout {
		t.Errorf("timeout status = %d, want 504", rec.Code)
	}

	// Concurrent proxy requests with cache
	var hits atomic.Int32
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":"fast"}],"nextOffset":null,"rankingVersion":"catalog","total":1}`))
	}))
	defer fast.Close()

	cachedHandler := NewSearchProxyHandler(NewClient(
		WithBaseURL(fast.URL),
		WithCache(time.Minute, 32),
		WithMaxConcurrency(4),
	))

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := httptest.NewRecorder()
			cachedHandler.ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/gifs?query=same", nil))
			if r.Code != http.StatusOK {
				t.Errorf("concurrent proxy status = %d, want 200", r.Code)
			}
		}()
	}
	wg.Wait()
	if hits.Load() == 0 {
		t.Fatal("expected at least 1 upstream hit")
	}
}
