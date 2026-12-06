package gifsso

import "testing"

func TestURLValidators(t *testing.T) {
	const (
		hashA = "031079e127788392e8efd1c00256ccc1e715e96b3b38d6d538054a330d0533df"
		hashB = "4b184fa9bf297f5c0bd2e2b906c5a7b15a8d50970631ca8cda4ef31cd6a7246a"
		hashC = "21010a9eba9605a7b9e971e655f44694d662bcd8ae9030c9d0a2afa13a86db48"
	)

	cases := []struct {
		name        string
		url         string
		wantAny     bool
		wantPreview bool
		wantVideo   bool
	}{
		{
			name:        "valid gif",
			url:         "https://media.gifs.so/assets/" + hashA + ".gif",
			wantAny:     true,
			wantPreview: true,
			wantVideo:   false,
		},
		{
			name:        "valid png preview",
			url:         "https://media.gifs.so/assets/" + hashC + ".png",
			wantAny:     true,
			wantPreview: true,
			wantVideo:   false,
		},
		{
			name:        "valid webp preview",
			url:         "https://media.gifs.so/assets/" + hashA + ".webp",
			wantAny:     true,
			wantPreview: true,
			wantVideo:   false,
		},
		{
			name:        "valid jpg preview",
			url:         "https://media.gifs.so/assets/" + hashA + ".jpg",
			wantAny:     true,
			wantPreview: true,
			wantVideo:   false,
		},
		{
			name:        "valid mp4 video",
			url:         "https://media.gifs.so/assets/" + hashB + ".mp4",
			wantAny:     true,
			wantPreview: false,
			wantVideo:   true,
		},
		{
			name: "empty",
			url:  "",
		},
		{
			name: "http scheme rejected",
			url:  "http://media.gifs.so/assets/" + hashA + ".gif",
		},
		{
			name: "uppercase hex rejected",
			url:  "https://media.gifs.so/assets/031079E127788392e8efd1c00256ccc1e715e96b3b38d6d538054a330d0533df.gif",
		},
		{
			name: "63 hex chars rejected",
			url:  "https://media.gifs.so/assets/" + hashA[:63] + ".gif",
		},
		{
			name: "65 hex chars rejected",
			url:  "https://media.gifs.so/assets/" + hashA + "a.gif",
		},
		{
			name: "non-hex character rejected",
			url:  "https://media.gifs.so/assets/g" + hashA[1:] + ".gif",
		},
		{
			name: "unsupported extension rejected",
			url:  "https://media.gifs.so/assets/" + hashA + ".svg",
		},
		{
			name: "query string rejected",
			url:  "https://media.gifs.so/assets/" + hashA + ".gif?foo=bar",
		},
		{
			name: "fragment rejected",
			url:  "https://media.gifs.so/assets/" + hashA + ".gif#top",
		},
		{
			name: "trailing newline rejected",
			url:  "https://media.gifs.so/assets/" + hashA + ".gif\n",
		},
		{
			name: "leading whitespace rejected",
			url:  " https://media.gifs.so/assets/" + hashA + ".gif",
		},
		{
			name: "subdomain spoof rejected",
			url:  "https://media.gifs.so.evil.com/assets/" + hashA + ".gif",
		},
		{
			name: "userinfo rejected",
			url:  "https://user@media.gifs.so/assets/" + hashA + ".gif",
		},
		{
			name: "explicit port rejected",
			url:  "https://media.gifs.so:443/assets/" + hashA + ".gif",
		},
		{
			name: "path traversal rejected",
			url:  "https://media.gifs.so/assets/../assets/" + hashA + ".gif",
		},
		{
			name: "non-assets prefix rejected",
			url:  "https://media.gifs.so/sponsors/" + hashA + ".png",
		},
		{
			name: "wrong host rejected",
			url:  "https://gifs.so/assets/" + hashA + ".gif",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsGifsSoURL(tc.url); got != tc.wantAny {
				t.Errorf("IsGifsSoURL(%q) = %v, want %v", tc.url, got, tc.wantAny)
			}
			if got := IsGifsSoPreviewURL(tc.url); got != tc.wantPreview {
				t.Errorf("IsGifsSoPreviewURL(%q) = %v, want %v", tc.url, got, tc.wantPreview)
			}
			if got := IsGifsSoVideoURL(tc.url); got != tc.wantVideo {
				t.Errorf("IsGifsSoVideoURL(%q) = %v, want %v", tc.url, got, tc.wantVideo)
			}
		})
	}
}
