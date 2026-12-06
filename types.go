package gifsso

// SearchParams configures a GIF search request against GET /api/rest/gifs.
type SearchParams struct {
	// Query is the optional free-text search term.
	Query string
	// Category filters results to a curated category slug (for example, "angry").
	Category string
	// Limit is the maximum number of items to return (server range 1..100, default 24).
	Limit int
	// Offset is the pagination offset (server range 0..20000).
	Offset int
}

// Gif represents a single reaction GIF from the gifs.so catalog.
type Gif struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Tags         []string `json:"tags"`
	SourceURL    string   `json:"sourceUrl"`
	Width        int      `json:"width"`
	Height       int      `json:"height"`
	GifURL       string   `json:"gifUrl"`
	MP4URL       string   `json:"mp4Url,omitempty"`
	ThumbnailURL string   `json:"thumbnailUrl"`
}

// SponsorPlacement represents an optional sponsor card returned to non-Pro callers.
type SponsorPlacement struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	URL           string   `json:"url"`
	ClickURL      string   `json:"clickUrl,omitempty"`
	ImageURL      string   `json:"imageUrl,omitempty"`
	Layout        string   `json:"layout"`
	Plan          string   `json:"plan"`
	Sponsored     bool     `json:"sponsored"`
	TargetQueries []string `json:"targetQueries,omitempty"`
	IntentMatched bool     `json:"intentMatched"`
}

// SearchResponse is returned by Client.Search (GET /api/rest/gifs).
type SearchResponse struct {
	Items          []Gif              `json:"items"`
	Sponsors       []SponsorPlacement `json:"sponsors,omitempty"`
	NextOffset     *int               `json:"nextOffset"`
	RankingVersion string             `json:"rankingVersion"`
	Total          int64              `json:"total"`
}

// Category represents a curated reaction category from GET /api/rest/categories.
type Category struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int64  `json:"count"`
	Cover Gif    `json:"cover"`
}

// UsageDaily represents a daily per-operation request counter on UsageResponse.
type UsageDaily struct {
	ID        int64  `json:"id"`
	UserID    int64  `json:"user_id"`
	Day       string `json:"day"`
	Transport string `json:"transport"`
	Operation string `json:"operation"`
	Requests  int    `json:"requests"`
}

// UsageBucket represents a per-API-key daily usage bucket on UsageResponse.
type UsageBucket struct {
	ID        int64  `json:"id"`
	OwnerID   string `json:"owner_id"`
	APIKeyID  int64  `json:"api_key_id"`
	Day       string `json:"day"`
	Transport string `json:"transport"`
	Operation string `json:"operation"`
	Requests  int64  `json:"requests"`
}

// UsageResponse is returned by Client.Usage (GET /api/rest/usage).
type UsageResponse struct {
	Plan        string        `json:"plan"`
	PlanName    string        `json:"planName"`
	DayConsumed int64         `json:"dayConsumed"`
	DayLimit    int64         `json:"dayLimit"`
	MinuteLimit int64         `json:"minuteLimit"`
	Day         string        `json:"day"`
	Daily       []UsageDaily  `json:"daily"`
	Buckets     []UsageBucket `json:"buckets"`
}

// PublicStats is returned by Client.Stats (GET /api/public/stats).
type PublicStats struct {
	TotalGifs        int64  `json:"totalGifs"`
	TotalCategories  int64  `json:"totalCategories"`
	RankingVersion   string `json:"rankingVersion"`
	MonthlyVisitors  int64  `json:"monthlyVisitors"`
	MonthlyPageviews int64  `json:"monthlyPageviews"`
	RecentVisitors   int64  `json:"recentVisitors"`
	RecentPageviews  *int64 `json:"recentPageviews"`
	UpdatedAt        string `json:"updatedAt"`
}

// HealthResponse is returned by Client.Health (GET /api/health).
type HealthResponse struct {
	OK      bool   `json:"ok"`
	Service string `json:"service"`
}

// TenorSearchParams configures requests to Tenor v2 compatibility endpoints
// (GET /v2/search and GET /v2/featured).
type TenorSearchParams struct {
	// Query is the search query ("q" parameter, used by TenorSearch).
	Query string
	// ClientKey is an optional Tenor client_key identifier.
	ClientKey string
	// Limit is the maximum number of items to return (server range 1..50, default 20).
	Limit int
	// Pos is the pagination cursor from a previous TenorSearchResponse.Next value.
	Pos string
	// MediaFilter is a comma-separated list of Tenor format keys (for example, "gif,mp4").
	MediaFilter string
	// ContentFilter is an optional Tenor contentfilter value.
	ContentFilter string
	// Random rotates search results when true (used by TenorSearch).
	Random bool
	// Locale is an optional locale string (for example, "en_US").
	Locale string
}

// TenorCategoriesParams configures requests to GET /v2/categories.
type TenorCategoriesParams struct {
	ClientKey string
	Locale    string
	Type      string
}

// TenorMediaFormat describes a single media rendition inside TenorResult.MediaFormats.
type TenorMediaFormat struct {
	URL      string  `json:"url"`
	Duration float64 `json:"duration"`
	Preview  string  `json:"preview"`
	Dims     []int   `json:"dims"`
	Size     int64   `json:"size"`
}

// TenorResult is a single GIF entry in a Tenor v2 response.
type TenorResult struct {
	ID                       string                      `json:"id"`
	Title                    string                      `json:"title"`
	ContentDescription       string                      `json:"content_description"`
	ContentDescriptionSource string                      `json:"content_description_source"`
	Created                  float64                     `json:"created"`
	HasAudio                 bool                        `json:"hasaudio"`
	Tags                     []string                    `json:"tags"`
	Flags                    []string                    `json:"flags"`
	BgColor                  string                      `json:"bg_color"`
	URL                      string                      `json:"url"`
	ItemURL                  string                      `json:"itemurl"`
	MediaFormats             map[string]TenorMediaFormat `json:"media_formats"`
}

// TenorSearchResponse is returned by Client.TenorSearch and Client.TenorFeatured.
type TenorSearchResponse struct {
	Results []TenorResult `json:"results"`
	Next    string        `json:"next"`
}

// TenorCategoryTag is a single category entry in TenorCategoriesResponse.
type TenorCategoryTag struct {
	SearchTerm string `json:"searchterm"`
	Path       string `json:"path"`
	Image      string `json:"image"`
	Name       string `json:"name"`
}

// TenorCategoriesResponse is returned by Client.TenorCategories (GET /v2/categories).
type TenorCategoriesResponse struct {
	Locale string             `json:"locale"`
	Tags   []TenorCategoryTag `json:"tags"`
}
