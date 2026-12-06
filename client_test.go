package gifsso

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSearchAndAuthHeader(t *testing.T) {
	var gotPath, gotQuery, gotCat, gotLimit, gotOffset, gotKey, gotUA, gotAccept string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query().Get("query")
		gotCat = r.URL.Query().Get("category")
		gotLimit = r.URL.Query().Get("limit")
		gotOffset = r.URL.Query().Get("offset")
		gotKey = r.Header.Get("x-api-key")
		gotUA = r.Header.Get("User-Agent")
		gotAccept = r.Header.Get("Accept")

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"items": [{
				"id": "16754054616247640902",
				"title": "Cat Kitty GIF",
				"description": "A grumpy kitten.",
				"tags": ["cat", "angry"],
				"sourceUrl": "https://tenor.com/view/cat",
				"width": 281,
				"height": 498,
				"gifUrl": "https://media.gifs.so/assets/031079e127788392e8efd1c00256ccc1e715e96b3b38d6d538054a330d0533df.gif",
				"mp4Url": "https://media.gifs.so/assets/4b184fa9bf297f5c0bd2e2b906c5a7b15a8d50970631ca8cda4ef31cd6a7246a.mp4",
				"thumbnailUrl": "https://media.gifs.so/assets/21010a9eba9605a7b9e971e655f44694d662bcd8ae9030c9d0a2afa13a86db48.png"
			}],
			"sponsors": [{
				"id": "sp_1",
				"name": "Example Sponsor",
				"description": "Fast tools",
				"url": "https://example.com/",
				"clickUrl": "https://gifs.so/api/sponsors/1/click",
				"imageUrl": "https://media.gifs.so/sponsors/example.png",
				"layout": "bold",
				"plan": "standard",
				"sponsored": true,
				"targetQueries": ["cat"],
				"intentMatched": true
			}],
			"nextOffset": 12,
			"rankingVersion": "catalog",
			"total": 10000
		}`))
	}))
	defer srv.Close()

	client := NewClient(
		WithBaseURL(srv.URL+"/"),
		WithAPIKey("gifs_test_secret_123"),
		WithUserAgent("my-app/2.0"),
		WithTimeout(5*time.Second),
	)

	res, err := client.Search(context.Background(), SearchParams{
		Query:    "cat",
		Category: "angry",
		Limit:    12,
		Offset:   24,
	})
	if err != nil {
		t.Fatalf("Search() unexpected error: %v", err)
	}

	if gotPath != "/api/rest/gifs" {
		t.Errorf("path = %q, want /api/rest/gifs", gotPath)
	}
	if gotQuery != "cat" || gotCat != "angry" || gotLimit != "12" || gotOffset != "24" {
		t.Errorf("query params mismatch: query=%q cat=%q limit=%q offset=%q", gotQuery, gotCat, gotLimit, gotOffset)
	}
	if gotKey != "gifs_test_secret_123" {
		t.Errorf("x-api-key = %q, want gifs_test_secret_123", gotKey)
	}
	if gotUA != "my-app/2.0" {
		t.Errorf("User-Agent = %q, want my-app/2.0", gotUA)
	}
	if gotAccept != "application/json" {
		t.Errorf("Accept = %q, want application/json", gotAccept)
	}

	if len(res.Items) != 1 || res.Items[0].ID != "16754054616247640902" {
		t.Fatalf("unexpected items: %+v", res.Items)
	}
	if res.NextOffset == nil || *res.NextOffset != 12 {
		t.Errorf("NextOffset = %v, want 12", res.NextOffset)
	}
	if res.RankingVersion != "catalog" || res.Total != 10000 {
		t.Errorf("RankingVersion=%q Total=%d", res.RankingVersion, res.Total)
	}
	if len(res.Sponsors) != 1 || !res.Sponsors[0].Sponsored || !res.Sponsors[0].IntentMatched {
		t.Errorf("unexpected sponsors: %+v", res.Sponsors)
	}
}

func TestSearchAnonymousAndNullFields(t *testing.T) {
	var hasAPIKey bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, hasAPIKey = r.Header["X-Api-Key"]
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"items": [{"id":"1","title":"No MP4","description":"","tags":[],"sourceUrl":"","width":100,"height":100,"gifUrl":"https://media.gifs.so/assets/a.gif","mp4Url":null,"thumbnailUrl":"https://media.gifs.so/assets/a.png"}],
			"sponsors": [],
			"nextOffset": null,
			"rankingVersion": "catalog",
			"total": 1
		}`))
	}))
	defer srv.Close()

	client := NewClient(WithBaseURL(srv.URL))
	res, err := client.Search(context.Background(), SearchParams{})
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}
	if hasAPIKey {
		t.Error("expected no x-api-key header for anonymous client")
	}
	if res.NextOffset != nil {
		t.Errorf("NextOffset = %v, want nil", *res.NextOffset)
	}
	if res.Items[0].MP4URL != "" {
		t.Errorf("MP4URL = %q, want empty string for JSON null", res.Items[0].MP4URL)
	}
}

func TestGetCategoriesUsageStatsHealth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/rest/gifs/gif-42":
			_, _ = w.Write([]byte(`{"id":"gif-42","title":"Wave","description":"Hello","tags":["hi"],"sourceUrl":"https://gifs.so","width":320,"height":240,"gifUrl":"https://media.gifs.so/assets/031079e127788392e8efd1c00256ccc1e715e96b3b38d6d538054a330d0533df.gif","mp4Url":null,"thumbnailUrl":"https://media.gifs.so/assets/21010a9eba9605a7b9e971e655f44694d662bcd8ae9030c9d0a2afa13a86db48.png"}`))
		case "/api/rest/categories":
			_, _ = w.Write([]byte(`[{"id":"angry","name":"angry","count":1434,"cover":{"id":"1","title":"Cat","description":"","tags":[],"sourceUrl":"","width":281,"height":498,"gifUrl":"https://media.gifs.so/assets/031079e127788392e8efd1c00256ccc1e715e96b3b38d6d538054a330d0533df.gif","mp4Url":null,"thumbnailUrl":"https://media.gifs.so/assets/21010a9eba9605a7b9e971e655f44694d662bcd8ae9030c9d0a2afa13a86db48.png"}}]`))
		case "/api/rest/usage":
			if r.Header.Get("x-api-key") != "gifs_secret" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"message":"Unauthorized"}`))
				return
			}
			_, _ = w.Write([]byte(`{
				"plan":"pro",
				"planName":"Pro",
				"dayConsumed":15,
				"dayLimit":50000,
				"minuteLimit":600,
				"day":"2026-12-06",
				"daily":[{"id":1,"user_id":7,"day":"2026-12-06","transport":"rest","operation":"gifs.search","requests":15}],
				"buckets":[{"id":2,"owner_id":"7","api_key_id":9,"day":"2026-12-06","transport":"rest","operation":"gifs.search","requests":15}]
			}`))
		case "/api/public/stats":
			_, _ = w.Write([]byte(`{"totalGifs":1962033,"totalCategories":56,"rankingVersion":"catalog","monthlyVisitors":13605,"monthlyPageviews":14471,"recentVisitors":3,"recentPageviews":9,"updatedAt":"2026-12-04T22:05:00Z"}`))
		case "/api/health":
			_, _ = w.Write([]byte(`{"ok":true,"service":"gifs.so-laravel-rust"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
		}
	}))
	defer srv.Close()

	client := NewClient(WithBaseURL(srv.URL), WithAPIKey("gifs_secret"))
	ctx := context.Background()

	// Get validation error
	if _, err := client.Get(ctx, "   "); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Get empty id err = %v, want ErrInvalidInput", err)
	}

	// Get success
	gif, err := client.Get(ctx, "gif-42")
	if err != nil {
		t.Fatalf("Get() error: %v", err)
	}
	if gif.ID != "gif-42" || gif.Title != "Wave" {
		t.Errorf("unexpected gif: %+v", gif)
	}

	// Get 404
	_, err = client.Get(ctx, "missing")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !apiErr.IsNotFound() || apiErr.Code != "not_found" {
		t.Fatalf("Get(missing) err = %v, want 404 APIError", err)
	}

	// Categories
	cats, err := client.Categories(ctx)
	if err != nil {
		t.Fatalf("Categories() error: %v", err)
	}
	if len(cats) != 1 || cats[0].ID != "angry" || cats[0].Count != 1434 || cats[0].Cover.ID != "1" {
		t.Errorf("unexpected categories: %+v", cats)
	}

	// Usage
	usage, err := client.Usage(ctx)
	if err != nil {
		t.Fatalf("Usage() error: %v", err)
	}
	if usage.Plan != "pro" || usage.DayConsumed != 15 || usage.DayLimit != 50000 || usage.MinuteLimit != 600 {
		t.Errorf("unexpected usage: %+v", usage)
	}
	if len(usage.Daily) != 1 || usage.Daily[0].UserID != 7 || usage.Daily[0].Requests != 15 {
		t.Errorf("unexpected daily usage: %+v", usage.Daily)
	}
	if len(usage.Buckets) != 1 || usage.Buckets[0].OwnerID != "7" || usage.Buckets[0].APIKeyID != 9 {
		t.Errorf("unexpected usage buckets: %+v", usage.Buckets)
	}

	// Stats
	stats, err := client.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats() error: %v", err)
	}
	if stats.TotalGifs != 1962033 || stats.TotalCategories != 56 || stats.RecentPageviews == nil || *stats.RecentPageviews != 9 {
		t.Errorf("unexpected stats: %+v", stats)
	}

	// Health
	health, err := client.Health(ctx)
	if err != nil {
		t.Fatalf("Health() error: %v", err)
	}
	if !health.OK || health.Service != "gifs.so-laravel-rust" {
		t.Errorf("unexpected health: %+v", health)
	}
}

func TestTenorEndpoints(t *testing.T) {
	var seenQueries sync.Map

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenQueries.Store(r.URL.Path, r.URL.RawQuery)
		if r.URL.Query().Get("key") != "" {
			t.Errorf("API key must be sent in x-api-key header, not URL query string")
		}
		if r.Header.Get("x-api-key") != "gifs_tenor_key" {
			t.Errorf("missing x-api-key header on %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/search", "/v2/featured":
			_, _ = w.Write([]byte(`{
				"results": [{
					"id": "123",
					"title": "Cat",
					"content_description": "Grumpy cat",
					"content_description_source": "gifs.so",
					"created": 0,
					"hasaudio": false,
					"tags": ["cat"],
					"flags": [],
					"bg_color": "",
					"url": "https://gifs.so/g/123",
					"itemurl": "https://gifs.so/g/123",
					"media_formats": {
						"gif": {"url":"https://media.gifs.so/assets/031079e127788392e8efd1c00256ccc1e715e96b3b38d6d538054a330d0533df.gif","duration":0,"preview":"","dims":[281,498],"size":0}
					}
				}],
				"next": "20"
			}`))
		case "/v2/categories":
			_, _ = w.Write([]byte(`{
				"locale": "de_DE",
				"tags": [{"searchterm":"angry","path":"/v2/search?q=angry&locale=de_DE","image":"https://media.gifs.so/assets/031079e127788392e8efd1c00256ccc1e715e96b3b38d6d538054a330d0533df.gif","name":"#angry"}]
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(WithBaseURL(srv.URL), WithAPIKey("gifs_tenor_key"))
	ctx := context.Background()

	searchRes, err := client.TenorSearch(ctx, TenorSearchParams{
		Query:         "cat",
		Limit:         10,
		Pos:           "5",
		MediaFilter:   "gif,mp4",
		ContentFilter: "high",
		Random:        true,
		Locale:        "en_US",
		ClientKey:     "web",
	})
	if err != nil {
		t.Fatalf("TenorSearch() error: %v", err)
	}
	if len(searchRes.Results) != 1 || searchRes.Next != "20" || searchRes.Results[0].MediaFormats["gif"].Dims[0] != 281 {
		t.Fatalf("unexpected TenorSearch result: %+v", searchRes)
	}
	rawQ, _ := seenQueries.Load("/v2/search")
	if !strings.Contains(rawQ.(string), "q=cat") || !strings.Contains(rawQ.(string), "random=true") {
		t.Errorf("unexpected /v2/search query: %v", rawQ)
	}

	featRes, err := client.TenorFeatured(ctx, TenorSearchParams{Limit: 8, Pos: "0"})
	if err != nil {
		t.Fatalf("TenorFeatured() error: %v", err)
	}
	if len(featRes.Results) != 1 || featRes.Next != "20" {
		t.Fatalf("unexpected TenorFeatured result: %+v", featRes)
	}

	// Test both 1-arg and 2-arg TenorCategories
	if _, err := client.TenorCategories(ctx); err != nil {
		t.Fatalf("TenorCategories() no-params error: %v", err)
	}
	catRes, err := client.TenorCategories(ctx, TenorCategoriesParams{Locale: "de_DE", Type: "featured"})
	if err != nil {
		t.Fatalf("TenorCategories() error: %v", err)
	}
	if catRes.Locale != "de_DE" || len(catRes.Tags) != 1 || catRes.Tags[0].SearchTerm != "angry" {
		t.Errorf("unexpected TenorCategories result: %+v", catRes)
	}
}

func TestGoStringAndStringRedactAPIKey(t *testing.T) {
	const secret = "gifs_super_secret_live_key_999"
	client := NewClient(WithAPIKey(secret), WithBaseURL("https://gifs.so"))

	formats := []string{
		fmt.Sprintf("%#v", client),
		fmt.Sprintf("%+v", client),
		fmt.Sprintf("%v", client),
		fmt.Sprintf("%s", client),
		client.GoString(),
		client.String(),
	}
	for i, out := range formats {
		if strings.Contains(out, secret) {
			t.Errorf("format #%d leaked API key: %s", i, out)
		}
		if !strings.Contains(out, "[REDACTED]") {
			t.Errorf("format #%d missing [REDACTED]: %s", i, out)
		}
	}

	// Empty key and nil client
	anon := NewClient()
	if strings.Contains(anon.GoString(), "[REDACTED]") {
		t.Errorf("anonymous client should not show [REDACTED]: %s", anon.GoString())
	}
	var nilClient *Client
	if nilClient.GoString() != "(*gifsso.Client)(nil)" {
		t.Errorf("nil GoString() = %q", nilClient.GoString())
	}
}

func TestAPIErrorParsingAndErrorsAs(t *testing.T) {
	t.Run("rate limit with integer Retry-After", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "42")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"Rate limit exceeded","upgradeUrl":"https://gifs.so/pricing"}`))
		}))
		defer srv.Close()

		client := NewClient(WithBaseURL(srv.URL))
		_, err := client.Search(context.Background(), SearchParams{Query: "cat"})
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T (%v)", err, err)
		}
		if !apiErr.IsRateLimited() || apiErr.Code != "rate_limit_exceeded" {
			t.Errorf("unexpected error fields: %+v", apiErr)
		}
		if apiErr.RetryAfter != 42*time.Second {
			t.Errorf("RetryAfter = %v, want 42s", apiErr.RetryAfter)
		}
		if apiErr.UpgradeURL != "https://gifs.so/pricing" {
			t.Errorf("UpgradeURL = %q", apiErr.UpgradeURL)
		}
		if !strings.Contains(apiErr.Error(), "42s") {
			t.Errorf("Error() should mention RetryAfter: %q", apiErr.Error())
		}
	})

	t.Run("rate limit with HTTP-date Retry-After", func(t *testing.T) {
		now := time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)
		retryDate := now.Add(30 * time.Second).Format(http.TimeFormat)

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", retryDate)
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"code":"quota_exhausted","message":"Slow down"}`))
		}))
		defer srv.Close()

		client := NewClient(WithBaseURL(srv.URL))
		client.now = func() time.Time { return now }

		_, err := client.Search(context.Background(), SearchParams{Query: "dog"})
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %v", err)
		}
		if apiErr.Code != "quota_exhausted" || apiErr.Message != "Slow down" || apiErr.RetryAfter != 30*time.Second {
			t.Errorf("unexpected apiErr: %+v", apiErr)
		}
	})

	t.Run("non-JSON 502 fallback", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("<html>Bad Gateway</html>"))
		}))
		defer srv.Close()

		client := NewClient(WithBaseURL(srv.URL))
		_, err := client.Stats(context.Background())
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %v", err)
		}
		if apiErr.StatusCode != 502 || apiErr.Code != "server_error" || apiErr.Message != "Bad Gateway" {
			t.Errorf("unexpected apiErr: %+v", apiErr)
		}
	})
}

func TestCacheHitExpiryLRUMutationIsolationAndUncachedEndpoints(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/rest/gifs":
			q := r.URL.Query().Get("query")
			_ = json.NewEncoder(w).Encode(SearchResponse{
				Items:          []Gif{{ID: "id-" + q, Title: "Title " + q}},
				RankingVersion: "catalog",
				Total:          1,
			})
		case "/api/rest/usage":
			_, _ = w.Write([]byte(`{"plan":"free","planName":"Free","dayConsumed":1,"dayLimit":1000,"minuteLimit":60,"day":"2026-12-06","daily":[],"buckets":[]}`))
		case "/api/health":
			_, _ = w.Write([]byte(`{"ok":true,"service":"gifs.so-laravel-rust"}`))
		}
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)
	var clockMu sync.Mutex
	advance := func(d time.Duration) {
		clockMu.Lock()
		now = now.Add(d)
		clockMu.Unlock()
	}

	client := NewClient(
		WithBaseURL(srv.URL),
		WithCache(time.Minute, 2),
	)
	client.now = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	ctx := context.Background()

	// Cache miss then hit + mutation isolation
	res1, err := client.Search(ctx, SearchParams{Query: "a"})
	if err != nil {
		t.Fatalf("Search(a) #1 error: %v", err)
	}
	res1.Items[0].Title = "MUTATED"

	res2, err := client.Search(ctx, SearchParams{Query: "a"})
	if err != nil {
		t.Fatalf("Search(a) #2 error: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 upstream hit, got %d", hits.Load())
	}
	if res2.Items[0].Title != "Title a" {
		t.Fatalf("cache mutation leaked: got %q, want %q", res2.Items[0].Title, "Title a")
	}

	// LRU eviction with maxEntries=2: add "b", touch "a", add "c" -> "b" should be evicted, "a" retained
	if _, err := client.Search(ctx, SearchParams{Query: "b"}); err != nil {
		t.Fatalf("Search(b) error: %v", err)
	}
	if _, err := client.Search(ctx, SearchParams{Query: "a"}); err != nil { // promotes "a"
		t.Fatalf("Search(a) promote error: %v", err)
	}
	if _, err := client.Search(ctx, SearchParams{Query: "c"}); err != nil { // evicts "b"
		t.Fatalf("Search(c) error: %v", err)
	}
	if hits.Load() != 3 {
		t.Fatalf("expected 3 hits after a, b, c; got %d", hits.Load())
	}

	// "a" should still be cached
	if _, err := client.Search(ctx, SearchParams{Query: "a"}); err != nil {
		t.Fatalf("Search(a) cached check error: %v", err)
	}
	if hits.Load() != 3 {
		t.Fatalf("expected 'a' to stay cached, got %d hits", hits.Load())
	}
	// "b" was evicted -> triggers upstream hit
	if _, err := client.Search(ctx, SearchParams{Query: "b"}); err != nil {
		t.Fatalf("Search(b) refetch error: %v", err)
	}
	if hits.Load() != 4 {
		t.Fatalf("expected 'b' to be evicted, got %d hits", hits.Load())
	}

	// TTL expiry
	advance(61 * time.Second)
	if _, err := client.Search(ctx, SearchParams{Query: "b"}); err != nil {
		t.Fatalf("Search(b) after expiry error: %v", err)
	}
	if hits.Load() != 5 {
		t.Fatalf("expected cache miss after TTL expiry, got %d hits", hits.Load())
	}

	// ClearCache
	client.ClearCache()
	if _, err := client.Search(ctx, SearchParams{Query: "b"}); err != nil {
		t.Fatalf("Search(b) after ClearCache error: %v", err)
	}
	if hits.Load() != 6 {
		t.Fatalf("expected cache miss after ClearCache, got %d hits", hits.Load())
	}

	// Usage and Health must never be cached
	if _, err := client.Usage(ctx); err != nil {
		t.Fatalf("Usage #1 error: %v", err)
	}
	if _, err := client.Usage(ctx); err != nil {
		t.Fatalf("Usage #2 error: %v", err)
	}
	if _, err := client.Health(ctx); err != nil {
		t.Fatalf("Health #1 error: %v", err)
	}
	if _, err := client.Health(ctx); err != nil {
		t.Fatalf("Health #2 error: %v", err)
	}
	if hits.Load() != 10 {
		t.Fatalf("expected Usage and Health to bypass cache (10 total hits), got %d", hits.Load())
	}
}

func TestBackoffCircuitBreakerAndRecovery(t *testing.T) {
	var mode atomic.Int32 // 0 = ok, 1 = 429, 2 = 404, 3 = 500
	var searchHits atomic.Int32
	var healthHits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/health" {
			healthHits.Add(1)
			_, _ = w.Write([]byte(`{"ok":true,"service":"gifs.so-laravel-rust"}`))
			return
		}
		searchHits.Add(1)
		switch mode.Load() {
		case 1:
			w.Header().Set("Retry-After", "5")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"Rate limit exceeded"}`))
		case 2:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
		case 3:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"Internal error"}`))
		default:
			_, _ = w.Write([]byte(`{"items":[{"id":"ok"}],"nextOffset":null,"rankingVersion":"catalog","total":1}`))
		}
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)
	var clockMu sync.Mutex
	advance := func(d time.Duration) {
		clockMu.Lock()
		now = now.Add(d)
		clockMu.Unlock()
	}

	client := NewClient(
		WithBaseURL(srv.URL),
		WithCache(5*time.Minute, 16),
		WithBackoff(2*time.Second),
	)
	client.now = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	ctx := context.Background()

	// Warm cache for "warm"
	if _, err := client.Search(ctx, SearchParams{Query: "warm"}); err != nil {
		t.Fatalf("warm Search error: %v", err)
	}

	// 404 must NOT trip backoff
	mode.Store(2)
	_, err := client.Get(ctx, "missing")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !apiErr.IsNotFound() {
		t.Fatalf("expected 404 error, got %v", err)
	}
	mode.Store(0)
	if _, err := client.Search(ctx, SearchParams{Query: "after404"}); err != nil {
		t.Fatalf("404 should not trip backoff, got %v", err)
	}

	// Caller context cancel must NOT trip backoff
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := client.Search(canceledCtx, SearchParams{Query: "canceled"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if _, err := client.Search(ctx, SearchParams{Query: "aftercancel"}); err != nil {
		t.Fatalf("canceled context should not trip backoff, got %v", err)
	}

	// 429 with Retry-After=5 trips backoff for 5s (max of 2s backoff and 5s Retry-After)
	mode.Store(1)
	hitsBefore := searchHits.Load()
	_, err = client.Search(ctx, SearchParams{Query: "ratelimited"})
	if !errors.As(err, &apiErr) || !apiErr.IsRateLimited() {
		t.Fatalf("expected 429 error, got %v", err)
	}

	// Uncached call during cooldown must short-circuit without hitting upstream
	_, err = client.Search(ctx, SearchParams{Query: "blocked"})
	if !errors.As(err, &apiErr) || apiErr.Code != "backoff_active" || apiErr.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected backoff_active 429, got %v", err)
	}
	if searchHits.Load() != hitsBefore+1 {
		t.Fatalf("short-circuited call should not hit upstream: hits=%d want=%d", searchHits.Load(), hitsBefore+1)
	}

	// Cached "warm" query still succeeds during backoff!
	if res, err := client.Search(ctx, SearchParams{Query: "warm"}); err != nil || len(res.Items) != 1 {
		t.Fatalf("cached response should serve during backoff, got res=%v err=%v", res, err)
	}

	// Health still probes upstream during backoff!
	if h, err := client.Health(ctx); err != nil || !h.OK || healthHits.Load() != 1 {
		t.Fatalf("Health should bypass backoff, got h=%v err=%v hits=%d", h, err, healthHits.Load())
	}

	// Still blocked after 4s
	advance(4 * time.Second)
	if _, err := client.Search(ctx, SearchParams{Query: "stillblocked"}); !errors.As(err, &apiErr) || apiErr.Code != "backoff_active" {
		t.Fatalf("expected backoff still active at 4s, got %v", err)
	}

	// Recovers at 5s
	advance(1 * time.Second)
	mode.Store(0)
	if _, err := client.Search(ctx, SearchParams{Query: "recovered"}); err != nil {
		t.Fatalf("expected recovery after 5s cooldown, got %v", err)
	}

	// 500 trips backoff for configured 2s with 503 status
	mode.Store(3)
	if _, err := client.Search(ctx, SearchParams{Query: "boom"}); err == nil {
		t.Fatal("expected 500 error")
	}
	_, err = client.Search(ctx, SearchParams{Query: "boom2"})
	if !errors.As(err, &apiErr) || apiErr.Code != "backoff_active" || apiErr.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 backoff_active after 500, got %v", err)
	}
}

func TestMaxConcurrencyAndRaceSafety(t *testing.T) {
	var inFlight atomic.Int32
	var maxSeen atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := inFlight.Add(1)
		for {
			prev := maxSeen.Load()
			if cur <= prev || maxSeen.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
		inFlight.Add(-1)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"id":"1"}],"nextOffset":null,"rankingVersion":"catalog","total":1}`))
	}))
	defer srv.Close()

	const limit = 3
	client := NewClient(
		WithBaseURL(srv.URL),
		WithMaxConcurrency(limit),
		WithCache(time.Minute, 8),
	)

	var wg sync.WaitGroup
	errs := make(chan error, 24)
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			// Mix unique and repeated queries to exercise semaphore + cache simultaneously
			q := fmt.Sprintf("q-%d", idx%12)
			_, err := client.Search(context.Background(), SearchParams{Query: q})
			if err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent Search error: %v", err)
	}
	if peak := maxSeen.Load(); peak > limit {
		t.Fatalf("peak concurrent requests = %d, exceeded limit %d", peak, limit)
	}
	if peak := maxSeen.Load(); peak == 0 {
		t.Fatal("expected at least 1 upstream request")
	}
}

func TestMaxConcurrencyHonorsContextCancel(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[],"nextOffset":null,"rankingVersion":"catalog","total":0}`))
	}))
	defer srv.Close()

	client := NewClient(WithBaseURL(srv.URL), WithMaxConcurrency(1))

	done := make(chan error, 1)
	go func() {
		_, err := client.Search(context.Background(), SearchParams{Query: "holder"})
		done <- err
	}()
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := client.Search(ctx, SearchParams{Query: "waiter"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiting Search err = %v, want context.DeadlineExceeded", err)
	}

	close(release)
	if err := <-done; err != nil {
		t.Fatalf("holder Search err = %v", err)
	}
}

func TestHTTPClientNotMutatedAndCrossHostRedirectStripsKey(t *testing.T) {
	var leakedKey string
	otherHost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leakedKey = r.Header.Get("x-api-key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"service":"other"}`))
	}))
	defer otherHost.Close()

	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, otherHost.URL+"/api/health", http.StatusFound)
	}))
	defer primary.Close()

	customHTTP := &http.Client{Timeout: 3 * time.Second}
	client := NewClient(
		WithBaseURL(primary.URL),
		WithAPIKey("gifs_private_key"),
		WithHTTPClient(customHTTP),
		WithTimeout(12*time.Second),
	)

	// Caller's http.Client must not be mutated
	if customHTTP.Timeout != 3*time.Second {
		t.Fatalf("caller http.Client.Timeout mutated to %v", customHTTP.Timeout)
	}
	if customHTTP.CheckRedirect != nil {
		t.Fatal("caller http.Client.CheckRedirect was mutated")
	}

	if _, err := client.Health(context.Background()); err != nil {
		t.Fatalf("Health redirect error: %v", err)
	}
	if leakedKey != "" {
		t.Fatalf("x-api-key leaked across redirect host: %q", leakedKey)
	}
}
