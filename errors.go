package gifsso

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ErrInvalidInput is returned when a required caller argument is missing or invalid.
var ErrInvalidInput = errors.New("gifsso: invalid input")

// APIError represents an error returned by the gifs.so API or by client-side
// upstream backoff protection. Use errors.As to inspect it.
type APIError struct {
	// StatusCode is the HTTP status code (for example, 401, 404, 429, 503).
	StatusCode int
	// Code is a stable machine-readable error code (for example, "rate_limit_exceeded").
	Code string
	// Message is a human-readable error description.
	Message string
	// RetryAfter is the suggested cooldown before retrying, parsed from the
	// Retry-After header or client backoff state when applicable.
	RetryAfter time.Duration
	// UpgradeURL is populated when the API returns a plan upgrade URL on 429 responses.
	UpgradeURL string
	// Body holds a bounded snippet of the raw upstream response body when available.
	Body string
}

// Error implements the error interface.
func (e *APIError) Error() string {
	if e == nil {
		return "<nil>"
	}
	msg := e.Message
	if msg == "" {
		msg = http.StatusText(e.StatusCode)
	}
	if e.RetryAfter > 0 {
		return fmt.Sprintf("gifsso: HTTP %d (%s): %s (retry after %s)", e.StatusCode, e.Code, msg, e.RetryAfter)
	}
	return fmt.Sprintf("gifsso: HTTP %d (%s): %s", e.StatusCode, e.Code, msg)
}

// IsRateLimited reports whether this error represents HTTP 429 Too Many Requests.
func (e *APIError) IsRateLimited() bool {
	return e != nil && e.StatusCode == http.StatusTooManyRequests
}

// IsNotFound reports whether this error represents HTTP 404 Not Found.
func (e *APIError) IsNotFound() bool {
	return e != nil && e.StatusCode == http.StatusNotFound
}

type apiErrorEnvelope struct {
	Code       string `json:"code"`
	Error      string `json:"error"`
	Message    string `json:"message"`
	UpgradeURL string `json:"upgradeUrl"`
}

func parseAPIError(statusCode int, headers http.Header, body []byte, now time.Time) *APIError {
	apiErr := &APIError{
		StatusCode: statusCode,
		Code:       defaultErrorCode(statusCode),
		RetryAfter: parseRetryAfter(headers.Get("Retry-After"), now),
	}

	trimmed := strings.TrimSpace(string(body))
	if len(trimmed) > 4096 {
		apiErr.Body = trimmed[:4096]
	} else {
		apiErr.Body = trimmed
	}

	var env apiErrorEnvelope
	if len(body) > 0 && json.Unmarshal(body, &env) == nil {
		if c := strings.TrimSpace(env.Code); c != "" {
			apiErr.Code = c
		}
		if m := strings.TrimSpace(env.Message); m != "" {
			apiErr.Message = m
		} else if e := strings.TrimSpace(env.Error); e != "" {
			apiErr.Message = e
		}
		apiErr.UpgradeURL = strings.TrimSpace(env.UpgradeURL)
	}

	if apiErr.Message == "" {
		if text := http.StatusText(statusCode); text != "" {
			apiErr.Message = text
		} else {
			apiErr.Message = "request failed"
		}
	}

	return apiErr
}

func defaultErrorCode(statusCode int) string {
	switch {
	case statusCode == http.StatusBadRequest:
		return "bad_request"
	case statusCode == http.StatusUnauthorized:
		return "unauthorized"
	case statusCode == http.StatusForbidden:
		return "forbidden"
	case statusCode == http.StatusNotFound:
		return "not_found"
	case statusCode == http.StatusTooManyRequests:
		return "rate_limit_exceeded"
	case statusCode >= 500 && statusCode <= 599:
		return "server_error"
	default:
		return "api_error"
	}
}

func parseRetryAfter(raw string, now time.Time) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(raw); err == nil {
		if secs <= 0 {
			return 0
		}
		return time.Duration(secs) * time.Second
	}
	if when, err := http.ParseTime(raw); err == nil {
		d := when.Sub(now)
		if d > 0 {
			return d
		}
	}
	return 0
}
