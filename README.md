# gifs-so-go

Official zero-dependency Go SDK for the [gifs.so](https://gifs.so) reaction GIF REST API and Tenor v2 compatibility endpoints.

Built exclusively on the Go standard library (`net/http`, `context`, `encoding/json`, `sync`, `time`, `net/url`, `regexp`) with bounded LRU caching, upstream backoff protection, concurrency limiting, strict media URL validators, credential-safe formatting, and a drop-in `net/http` search proxy handler.

## Install

```bash
go get github.com/kitze/gifs-so-go@v0.1.0
```

Requires Go 1.23 or newer.

## Quick Start

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	gifsso "github.com/kitze/gifs-so-go"
)

func main() {
	client := gifsso.NewClient(
		gifsso.WithAPIKey(os.Getenv("GIFS_API_KEY")),
		gifsso.WithCache(5*time.Minute, 256),
		gifsso.WithBackoff(15*time.Second),
		gifsso.WithMaxConcurrency(8),
	)

	res, err := client.Search(context.Background(), gifsso.SearchParams{
		Query: "cat",
		Limit: 12,
	})
	if err != nil {
		log.Fatal(err)
	}

	for _, gif := range res.Items {
		fmt.Printf("%s -> %s (%dx%d)\n", gif.Title, gif.GifURL, gif.Width, gif.Height)
	}
}
```

An API key is optional for public endpoints (`/api/rest/gifs`, `/api/rest/gifs/{id}`, `/api/rest/categories`, `/api/public/stats`, `/api/health`, `/v2/*`). Configuring `WithAPIKey` sends `x-api-key` for higher rate limits, usage tracking, and ad-free Pro responses.

## Server-Side Proxy Handler

Keep your `GIFS_API_KEY` on the server by mounting `NewSearchProxyHandler(client)`. It accepts `GET` and `HEAD` requests with `query` (or `q`), `category`, `limit` (clamped to `100`), and `offset` (clamped to `20000`), ignores browser `Authorization`, `Cookie`, and `x-api-key` headers, and forwards upstream `Retry-After` headers safely.

### Standard `net/http`

```go
client := gifsso.NewClient(
	gifsso.WithAPIKey(os.Getenv("GIFS_API_KEY")),
	gifsso.WithCache(5*time.Minute, 512),
	gifsso.WithBackoff(15*time.Second),
	gifsso.WithMaxConcurrency(16),
)

mux := http.NewServeMux()
mux.Handle("GET /api/gifs/search", gifsso.NewSearchProxyHandler(client))
```

### Laravel for Go (`go.laravel.com/routing`)

```go
package routes

import (
	"os"
	"time"

	gifsso "github.com/kitze/gifs-so-go"
	"go.laravel.com/config"
	"go.laravel.com/routing"
)

func API(route *routing.Router, _ *config.Config) {
	gifs := gifsso.NewClient(
		gifsso.WithAPIKey(os.Getenv("GIFS_API_KEY")),
		gifsso.WithCache(5*time.Minute, 512),
		gifsso.WithBackoff(15*time.Second),
		gifsso.WithMaxConcurrency(16),
	)

	route.Handle("GET /gifs/search", gifsso.NewSearchProxyHandler(gifs)).Name("api.gifs.search")
}
```

## Error Handling and Secret Redaction

Non-2xx responses and client backoff short-circuits return a typed `*gifsso.APIError` compatible with `errors.As`:

```go
var apiErr *gifsso.APIError
if errors.As(err, &apiErr) {
	if apiErr.IsRateLimited() {
		log.Printf("rate limited (%s), retry after %s", apiErr.Code, apiErr.RetryAfter)
	}
}
```

`Client.GoString()` and `Client.String()` redact the configured `APIKey` as `"[REDACTED]"` so logging a client with `%#v`, `%+v`, `%v`, or `%s` never exposes secrets. Cross-host HTTP redirects also strip `X-Api-Key`.

## Strict Media URL Validators

Validate user-submitted or persisted GIF URLs against the canonical `https://media.gifs.so/assets/<64-hex>.<ext>` CDN format:

```go
gifsso.IsGifsSoURL(raw)        // .gif, .png, .webp, .jpg, .mp4
gifsso.IsGifsSoPreviewURL(raw) // .gif, .png, .webp, .jpg (safe for <img>)
gifsso.IsGifsSoVideoURL(raw)   // .mp4 only (safe for <video>)
```

## Tenor v2 Compatibility

Migrate existing Tenor v2 integrations directly to `gifs.so` using the built-in `/v2/*` helpers:

```go
searchRes, err := client.TenorSearch(ctx, gifsso.TenorSearchParams{
	Query:       "celebrate",
	Limit:       10,
	MediaFilter: "gif,mp4",
})

featuredRes, err := client.TenorFeatured(ctx, gifsso.TenorSearchParams{
	Limit: 20,
})

categoriesRes, err := client.TenorCategories(ctx, gifsso.TenorCategoriesParams{
	Locale: "en_US",
})
```

## API Reference

### Client Options

| Option | Description |
| --- | --- |
| `WithAPIKey(key)` | Sets the `x-api-key` authentication header. |
| `WithBaseURL(url)` | Overrides the default base URL (`https://gifs.so`). |
| `WithHTTPClient(hc)` | Uses a shallow copy of a custom `*http.Client` without mutating it. |
| `WithTimeout(d)` | Sets the HTTP timeout (default `10s`). |
| `WithUserAgent(ua)` | Overrides the default `User-Agent` header (`gifs-so-go/0.1.0`). |
| `WithCache(ttl, maxEntries)` | Enables bounded LRU in-memory caching for read-only catalog responses (`Search`, `Get`, `Categories`, `Stats`, `TenorSearch`, `TenorFeatured`, `TenorCategories`). `Usage` and `Health` are never cached. |
| `WithBackoff(d)` | Enables upstream cooldown protection after HTTP `429`, `5xx`, or non-canceled transport errors. Cached reads and `Health` continue working during backoff. |
| `WithMaxConcurrency(n)` | Caps concurrent in-flight upstream HTTP requests while honoring `ctx.Done()`. |

### Client Methods

| Method | Endpoint | Notes |
| --- | --- | --- |
| `Search(ctx, SearchParams)` | `GET /api/rest/gifs` | Search or browse GIFs with `Query`, `Category`, `Limit`, `Offset`. |
| `Get(ctx, id)` | `GET /api/rest/gifs/{id}` | Fetch a single GIF by ID. Returns `ErrInvalidInput` if `id` is empty. |
| `Categories(ctx)` | `GET /api/rest/categories` | List curated reaction categories with cover GIFs. |
| `Usage(ctx)` | `GET /api/rest/usage` | Fetch authenticated plan limits, daily usage, and per-key buckets. |
| `Stats(ctx)` | `GET /api/public/stats` | Fetch catalog totals and public traffic metrics. |
| `Health(ctx)` | `GET /api/health` | Check service liveness (bypasses cache and backoff). |
| `TenorSearch(ctx, TenorSearchParams)` | `GET /v2/search` | Drop-in Tenor v2 search response. |
| `TenorFeatured(ctx, TenorSearchParams)` | `GET /v2/featured` | Drop-in Tenor v2 featured GIFs. |
| `TenorCategories(ctx, ...TenorCategoriesParams)` | `GET /v2/categories` | Drop-in Tenor v2 category tags. |
| `ClearCache()` | Local | Clears all entries from the client cache if enabled. |

### Helpers

| Symbol | Description |
| --- | --- |
| `NewSearchProxyHandler(client)` | Returns an `http.Handler` that safely proxies search queries server-side. |
| `IsGifsSoURL(raw)` | Validates any canonical `media.gifs.so` asset URL (`.gif`, `.png`, `.webp`, `.jpg`, `.mp4`). |
| `IsGifsSoPreviewURL(raw)` | Validates canonical image/GIF preview URLs (`.gif`, `.png`, `.webp`, `.jpg`). |
| `IsGifsSoVideoURL(raw)` | Validates canonical MP4 video URLs (`.mp4`). |
| `*APIError` | Typed error with `StatusCode`, `Code`, `Message`, `RetryAfter`, `UpgradeURL`, `Body`, `IsRateLimited()`, and `IsNotFound()`. |

## Resources

- Website and search: [https://gifs.so](https://gifs.so)
- Interactive OpenAPI docs: [https://gifs.so/api/docs](https://gifs.so/api/docs)
- OpenAPI JSON spec: [https://gifs.so/api/openapi.json](https://gifs.so/api/openapi.json)

## License

MIT License. See [LICENSE](LICENSE).
