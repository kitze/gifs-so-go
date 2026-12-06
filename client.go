package gifsso

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultBaseURL is the production gifs.so API origin.
	DefaultBaseURL = "https://gifs.so"
	// DefaultTimeout is the default HTTP request timeout used by NewClient.
	DefaultTimeout = 10 * time.Second
	// DefaultUserAgent is the default User-Agent header sent by Client.
	DefaultUserAgent = "gifs-so-go/0.1.0"

	maxResponseBytes = 8 << 20 // 8 MiB
)

type redactedKey string

func (k redactedKey) String() string {
	if k == "" {
		return ""
	}
	return "[REDACTED]"
}

func (k redactedKey) GoString() string {
	if k == "" {
		return `""`
	}
	return `"[REDACTED]"`
}

type clientConfig struct {
	apiKey         string
	baseURL        string
	httpClient     *http.Client
	timeout        time.Duration
	hasTimeout     bool
	userAgent      string
	cacheTTL       time.Duration
	cacheMax       int
	backoff        time.Duration
	maxConcurrency int
	now            func() time.Time
}

// Option configures a Client constructed with NewClient.
type Option func(*clientConfig)

// WithAPIKey configures the x-api-key header sent on API requests.
// Leave unset for anonymous public API access.
func WithAPIKey(apiKey string) Option {
	return func(cfg *clientConfig) {
		cfg.apiKey = strings.TrimSpace(apiKey)
	}
}

// WithBaseURL overrides the default gifs.so API base URL (https://gifs.so).
func WithBaseURL(baseURL string) Option {
	return func(cfg *clientConfig) {
		trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
		if trimmed != "" {
			cfg.baseURL = trimmed
		}
	}
}

// WithHTTPClient provides a custom *http.Client for outbound requests.
// The provided client is shallow-copied and never mutated.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(cfg *clientConfig) {
		cfg.httpClient = httpClient
	}
}

// WithTimeout configures the HTTP request timeout (default 10s).
// Non-positive durations are ignored.
func WithTimeout(timeout time.Duration) Option {
	return func(cfg *clientConfig) {
		if timeout > 0 {
			cfg.timeout = timeout
			cfg.hasTimeout = true
		}
	}
}

// WithUserAgent overrides the default User-Agent header sent on outbound requests.
func WithUserAgent(userAgent string) Option {
	return func(cfg *clientConfig) {
		if trimmed := strings.TrimSpace(userAgent); trimmed != "" {
			cfg.userAgent = trimmed
		}
	}
}

// WithCache enables bounded in-memory LRU caching for read-only catalog responses
// (Search, Get, Categories, Stats, TenorSearch, TenorFeatured, TenorCategories).
// Usage and Health are never cached. Passing ttl <= 0 or maxEntries <= 0 disables caching.
func WithCache(ttl time.Duration, maxEntries int) Option {
	return func(cfg *clientConfig) {
		if ttl > 0 && maxEntries > 0 {
			cfg.cacheTTL = ttl
			cfg.cacheMax = maxEntries
		} else {
			cfg.cacheTTL = 0
			cfg.cacheMax = 0
		}
	}
}

// WithBackoff enables upstream cooldown protection after HTTP 429, 5xx, or
// transport errors (excluding caller context cancellation). During an active
// cooldown, non-cached requests fail fast with *APIError (Code: "backoff_active")
// while cached responses continue to serve normally.
func WithBackoff(duration time.Duration) Option {
	return func(cfg *clientConfig) {
		if duration > 0 {
			cfg.backoff = duration
		} else {
			cfg.backoff = 0
		}
	}
}

// WithMaxConcurrency caps the maximum number of concurrent in-flight upstream
// HTTP requests. Cached hits do not consume concurrency slots. Passing n <= 0
// leaves concurrency unbounded.
func WithMaxConcurrency(n int) Option {
	return func(cfg *clientConfig) {
		if n > 0 {
			cfg.maxConcurrency = n
		} else {
			cfg.maxConcurrency = 0
		}
	}
}

// Client is a concurrency-safe HTTP client for the gifs.so API.
type Client struct {
	baseURL    string
	apiKey     redactedKey
	userAgent  string
	httpClient *http.Client
	cache      *responseCache
	backoff    time.Duration
	sem        chan struct{}
	now        func() time.Time

	backoffMu     sync.Mutex
	backoffUntil  time.Time
	backoffStatus int
}

// NewClient constructs a new gifs.so API Client with the given options.
func NewClient(opts ...Option) *Client {
	cfg := clientConfig{
		baseURL:   DefaultBaseURL,
		timeout:   DefaultTimeout,
		userAgent: DefaultUserAgent,
		now:       time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	var hc *http.Client
	if cfg.httpClient == nil {
		hc = &http.Client{
			Timeout: cfg.timeout,
		}
	} else {
		copied := *cfg.httpClient
		if cfg.hasTimeout {
			copied.Timeout = cfg.timeout
		}
		hc = &copied
	}

	if hc.CheckRedirect == nil {
		hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			if len(via) > 0 && !strings.EqualFold(req.URL.Host, via[0].URL.Host) {
				req.Header.Del("X-Api-Key")
			}
			return nil
		}
	}

	var cache *responseCache
	if cfg.cacheTTL > 0 && cfg.cacheMax > 0 {
		cache = newResponseCache(cfg.cacheTTL, cfg.cacheMax)
	}

	var sem chan struct{}
	if cfg.maxConcurrency > 0 {
		sem = make(chan struct{}, cfg.maxConcurrency)
	}

	return &Client{
		baseURL:    cfg.baseURL,
		apiKey:     redactedKey(cfg.apiKey),
		userAgent:  cfg.userAgent,
		httpClient: hc,
		cache:      cache,
		backoff:    cfg.backoff,
		sem:        sem,
		now:        cfg.now,
	}
}

// GoString implements fmt.GoStringer and redacts APIKey so %#v formatting never
// leaks credentials into logs or error messages.
func (c *Client) GoString() string {
	if c == nil {
		return "(*gifsso.Client)(nil)"
	}
	return fmt.Sprintf(
		"&gifsso.Client{BaseURL:%q, APIKey:%s, UserAgent:%q}",
		c.baseURL,
		c.apiKey.GoString(),
		c.userAgent,
	)
}

// String implements fmt.Stringer with redacted APIKey output.
func (c *Client) String() string {
	return c.GoString()
}

// ClearCache removes all cached responses if caching is enabled.
func (c *Client) ClearCache() {
	if c != nil && c.cache != nil {
		c.cache.clear()
	}
}

// Search queries GET /api/rest/gifs with optional search query, category, limit,
// and offset parameters.
func (c *Client) Search(ctx context.Context, params SearchParams) (*SearchResponse, error) {
	q := url.Values{}
	if query := strings.TrimSpace(params.Query); query != "" {
		q.Set("query", query)
	}
	if cat := strings.TrimSpace(params.Category); cat != "" {
		q.Set("category", cat)
	}
	if params.Limit > 0 {
		q.Set("limit", strconv.Itoa(params.Limit))
	}
	if params.Offset > 0 {
		q.Set("offset", strconv.Itoa(params.Offset))
	}

	var out SearchResponse
	if err := c.doJSON(ctx, "/api/rest/gifs", q, requestOptions{cacheable: true, respectBackoff: true}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get fetches a single GIF by ID from GET /api/rest/gifs/{id}.
func (c *Client) Get(ctx context.Context, id string) (*Gif, error) {
	cleanID := strings.TrimSpace(id)
	if cleanID == "" {
		return nil, fmt.Errorf("%w: gif id is required", ErrInvalidInput)
	}

	var out Gif
	path := "/api/rest/gifs/" + url.PathEscape(cleanID)
	if err := c.doJSON(ctx, path, nil, requestOptions{cacheable: true, respectBackoff: true}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Categories returns the curated reaction categories from GET /api/rest/categories.
func (c *Client) Categories(ctx context.Context) ([]Category, error) {
	var out []Category
	if err := c.doJSON(ctx, "/api/rest/categories", nil, requestOptions{cacheable: true, respectBackoff: true}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Usage returns authenticated plan quota and daily request breakdowns from
// GET /api/rest/usage. Requires a valid API key configured via WithAPIKey.
func (c *Client) Usage(ctx context.Context) (*UsageResponse, error) {
	var out UsageResponse
	if err := c.doJSON(ctx, "/api/rest/usage", nil, requestOptions{cacheable: false, respectBackoff: true}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Stats returns catalog counts and public traffic statistics from GET /api/public/stats.
func (c *Client) Stats(ctx context.Context) (*PublicStats, error) {
	var out PublicStats
	if err := c.doJSON(ctx, "/api/public/stats", nil, requestOptions{cacheable: true, respectBackoff: true}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Health checks service liveness via GET /api/health. Health bypasses both the
// response cache and client backoff so callers can probe upstream recovery.
func (c *Client) Health(ctx context.Context) (*HealthResponse, error) {
	var out HealthResponse
	if err := c.doJSON(ctx, "/api/health", nil, requestOptions{cacheable: false, respectBackoff: false}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// TenorSearch queries the Tenor v2 compatibility search endpoint (GET /v2/search).
func (c *Client) TenorSearch(ctx context.Context, params TenorSearchParams) (*TenorSearchResponse, error) {
	q := encodeTenorSearchParams(params, true)
	var out TenorSearchResponse
	if err := c.doJSON(ctx, "/v2/search", q, requestOptions{cacheable: true, respectBackoff: true}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// TenorFeatured queries the Tenor v2 compatibility featured endpoint (GET /v2/featured).
func (c *Client) TenorFeatured(ctx context.Context, params TenorSearchParams) (*TenorSearchResponse, error) {
	q := encodeTenorSearchParams(params, false)
	var out TenorSearchResponse
	if err := c.doJSON(ctx, "/v2/featured", q, requestOptions{cacheable: true, respectBackoff: true}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// TenorCategories queries the Tenor v2 compatibility categories endpoint (GET /v2/categories).
// An optional TenorCategoriesParams may be supplied to filter locale, type, or client_key.
func (c *Client) TenorCategories(ctx context.Context, params ...TenorCategoriesParams) (*TenorCategoriesResponse, error) {
	q := url.Values{}
	if len(params) > 0 {
		p := params[0]
		if v := strings.TrimSpace(p.Locale); v != "" {
			q.Set("locale", v)
		}
		if v := strings.TrimSpace(p.Type); v != "" {
			q.Set("type", v)
		}
		if v := strings.TrimSpace(p.ClientKey); v != "" {
			q.Set("client_key", v)
		}
	}

	var out TenorCategoriesResponse
	if err := c.doJSON(ctx, "/v2/categories", q, requestOptions{cacheable: true, respectBackoff: true}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func encodeTenorSearchParams(params TenorSearchParams, includeQuery bool) url.Values {
	q := url.Values{}
	if includeQuery {
		if v := strings.TrimSpace(params.Query); v != "" {
			q.Set("q", v)
		}
		if params.Random {
			q.Set("random", "true")
		}
	}
	if v := strings.TrimSpace(params.ClientKey); v != "" {
		q.Set("client_key", v)
	}
	if params.Limit > 0 {
		q.Set("limit", strconv.Itoa(params.Limit))
	}
	if v := strings.TrimSpace(params.Pos); v != "" {
		q.Set("pos", v)
	}
	if v := strings.TrimSpace(params.MediaFilter); v != "" {
		q.Set("media_filter", v)
	}
	if v := strings.TrimSpace(params.ContentFilter); v != "" {
		q.Set("contentfilter", v)
	}
	if v := strings.TrimSpace(params.Locale); v != "" {
		q.Set("locale", v)
	}
	return q
}

type requestOptions struct {
	cacheable      bool
	respectBackoff bool
}

func (c *Client) doJSON(ctx context.Context, path string, query url.Values, opts requestOptions, dst any) error {
	if ctx == nil {
		ctx = context.Background()
	}

	cacheKey := path
	encodedQuery := ""
	if len(query) > 0 {
		encodedQuery = query.Encode()
		cacheKey = path + "?" + encodedQuery
	}

	if opts.cacheable && c.cache != nil {
		if cached, ok := c.cache.get(cacheKey, c.now()); ok {
			if err := json.Unmarshal(cached, dst); err == nil {
				return nil
			}
		}
	}

	if opts.respectBackoff {
		if err := c.checkBackoff(c.now()); err != nil {
			return err
		}
	}

	if c.sem != nil {
		select {
		case c.sem <- struct{}{}:
			defer func() { <-c.sem }()
		case <-ctx.Done():
			return ctx.Err()
		}

		// Re-check cache and backoff after acquiring a slot to coalesce concurrent bursts.
		if opts.cacheable && c.cache != nil {
			if cached, ok := c.cache.get(cacheKey, c.now()); ok {
				if err := json.Unmarshal(cached, dst); err == nil {
					return nil
				}
			}
		}
		if opts.respectBackoff {
			if err := c.checkBackoff(c.now()); err != nil {
				return err
			}
		}
	}

	endpoint := c.baseURL + path
	if encodedQuery != "" {
		endpoint += "?" + encodedQuery
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("gifsso: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	if c.apiKey != "" {
		req.Header.Set("x-api-key", string(c.apiKey))
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if opts.respectBackoff && ctx.Err() == nil {
			c.tripBackoff(c.now(), http.StatusServiceUnavailable, 0)
		}
		return fmt.Errorf("gifsso: request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		if opts.respectBackoff && ctx.Err() == nil {
			c.tripBackoff(c.now(), http.StatusServiceUnavailable, 0)
		}
		return fmt.Errorf("gifsso: read response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return fmt.Errorf("gifsso: response exceeds %d bytes", maxResponseBytes)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		now := c.now()
		apiErr := parseAPIError(resp.StatusCode, resp.Header, body, now)
		if opts.respectBackoff && (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500) {
			c.tripBackoff(now, resp.StatusCode, apiErr.RetryAfter)
		}
		return apiErr
	}

	if err := json.Unmarshal(body, dst); err != nil {
		return fmt.Errorf("gifsso: decode response: %w", err)
	}

	if opts.cacheable && c.cache != nil {
		c.cache.set(cacheKey, body, c.now())
	}

	return nil
}

func (c *Client) checkBackoff(now time.Time) *APIError {
	if c.backoff <= 0 {
		return nil
	}
	c.backoffMu.Lock()
	until := c.backoffUntil
	status := c.backoffStatus
	c.backoffMu.Unlock()

	if now.Before(until) {
		if status == 0 {
			status = http.StatusServiceUnavailable
		}
		return &APIError{
			StatusCode: status,
			Code:       "backoff_active",
			Message:    "upstream backoff active",
			RetryAfter: until.Sub(now),
		}
	}
	return nil
}

func (c *Client) tripBackoff(now time.Time, statusCode int, retryAfter time.Duration) {
	if c.backoff <= 0 {
		return
	}
	wait := c.backoff
	if retryAfter > wait {
		wait = retryAfter
	}
	status := http.StatusServiceUnavailable
	if statusCode == http.StatusTooManyRequests {
		status = http.StatusTooManyRequests
	}
	until := now.Add(wait)

	c.backoffMu.Lock()
	if until.After(c.backoffUntil) {
		c.backoffUntil = until
		c.backoffStatus = status
	}
	c.backoffMu.Unlock()
}
