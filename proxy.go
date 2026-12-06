package gifsso

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	proxyMaxQueryRunes    = 200
	proxyMaxCategoryRunes = 100
	proxyMaxLimit         = 100
	proxyMaxOffset        = 20000
)

type proxyErrorBody struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

// NewSearchProxyHandler returns an http.Handler that proxies GIF search queries
// through client.Search without exposing your gifs.so API key to browsers.
//
// Supported query parameters:
//   - query or q: optional free-text search term (truncated to 200 runes)
//   - category: optional curated category slug (truncated to 100 runes)
//   - limit: optional integer in 0..100 (values above 100 are clamped to 100)
//   - offset: optional integer in 0..20000 (values above 20000 are clamped to 20000)
//
// Incoming Authorization, Cookie, and x-api-key headers are ignored; upstream
// requests always use client's server-side configuration. If client is nil, an
// anonymous default Client is created.
func NewSearchProxyHandler(client *Client) http.Handler {
	if client == nil {
		client = NewClient()
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeProxyJSON(w, http.MethodGet, http.StatusMethodNotAllowed, proxyErrorBody{
				Error: "method not allowed",
				Code:  "method_not_allowed",
			})
			return
		}

		q := r.URL.Query()
		rawQuery := strings.TrimSpace(q.Get("query"))
		if rawQuery == "" {
			rawQuery = strings.TrimSpace(q.Get("q"))
		}
		rawCategory := strings.TrimSpace(q.Get("category"))

		var limit int
		if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
			parsed, err := strconv.Atoi(rawLimit)
			if err != nil || parsed < 0 {
				writeProxyJSON(w, r.Method, http.StatusBadRequest, proxyErrorBody{
					Error: "invalid limit parameter",
					Code:  "invalid_limit",
				})
				return
			}
			if parsed > proxyMaxLimit {
				parsed = proxyMaxLimit
			}
			limit = parsed
		}

		var offset int
		if rawOffset := strings.TrimSpace(q.Get("offset")); rawOffset != "" {
			parsed, err := strconv.Atoi(rawOffset)
			if err != nil || parsed < 0 {
				writeProxyJSON(w, r.Method, http.StatusBadRequest, proxyErrorBody{
					Error: "invalid offset parameter",
					Code:  "invalid_offset",
				})
				return
			}
			if parsed > proxyMaxOffset {
				parsed = proxyMaxOffset
			}
			offset = parsed
		}

		res, err := client.Search(r.Context(), SearchParams{
			Query:    truncateRunes(rawQuery, proxyMaxQueryRunes),
			Category: truncateRunes(rawCategory, proxyMaxCategoryRunes),
			Limit:    limit,
			Offset:   offset,
		})
		if err != nil {
			writeProxyError(w, r.Method, err)
			return
		}

		w.Header().Set("Cache-Control", "private, max-age=60")
		writeProxyJSON(w, r.Method, http.StatusOK, res)
	})
}

func writeProxyError(w http.ResponseWriter, method string, err error) {
	if errors.Is(err, context.Canceled) {
		w.WriteHeader(499)
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		writeProxyJSON(w, method, http.StatusGatewayTimeout, proxyErrorBody{
			Error: "upstream gifs.so request timed out",
			Code:  "gateway_timeout",
		})
		return
	}

	var apiErr *APIError
	if errors.As(err, &apiErr) {
		switch {
		case apiErr.StatusCode == http.StatusTooManyRequests:
			if apiErr.RetryAfter > 0 {
				secs := int(math.Ceil(apiErr.RetryAfter.Seconds()))
				if secs < 1 {
					secs = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(secs))
			}
			writeProxyJSON(w, method, http.StatusTooManyRequests, proxyErrorBody{
				Error: "rate limit exceeded",
				Code:  apiErr.Code,
			})
		case apiErr.StatusCode == http.StatusBadRequest || apiErr.StatusCode == http.StatusNotFound:
			writeProxyJSON(w, method, apiErr.StatusCode, proxyErrorBody{
				Error: apiErr.Message,
				Code:  apiErr.Code,
			})
		case apiErr.StatusCode == http.StatusServiceUnavailable:
			if apiErr.RetryAfter > 0 {
				secs := int(math.Ceil(apiErr.RetryAfter.Seconds()))
				if secs < 1 {
					secs = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(secs))
			}
			writeProxyJSON(w, method, http.StatusServiceUnavailable, proxyErrorBody{
				Error: "upstream gifs.so unavailable",
				Code:  apiErr.Code,
			})
		default:
			// Map 401/403 (misconfigured server key) and 5xx to 502 so client sessions are unaffected.
			writeProxyJSON(w, method, http.StatusBadGateway, proxyErrorBody{
				Error: "upstream gifs.so request failed",
				Code:  "upstream_error",
			})
		}
		return
	}

	writeProxyJSON(w, method, http.StatusBadGateway, proxyErrorBody{
		Error: "upstream gifs.so request failed",
		Code:  "upstream_error",
	})
}

func writeProxyJSON(w http.ResponseWriter, method string, status int, payload any) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(payload); err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusInternalServerError)
		if method != http.MethodHead {
			_, _ = w.Write([]byte(`{"error":"internal server error"}` + "\n"))
		}
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if method != http.MethodHead {
		_, _ = w.Write(buf.Bytes())
	}
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	n := 0
	for _, r := range s {
		if n >= maxRunes {
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}
