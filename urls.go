package gifsso

import "regexp"

var (
	gifsSoURLPattern        = regexp.MustCompile(`\Ahttps://media\.gifs\.so/assets/[a-f0-9]{64}\.(?:gif|png|webp|jpg|mp4)\z`)
	gifsSoPreviewURLPattern = regexp.MustCompile(`\Ahttps://media\.gifs\.so/assets/[a-f0-9]{64}\.(?:gif|png|webp|jpg)\z`)
	gifsSoVideoURLPattern   = regexp.MustCompile(`\Ahttps://media\.gifs\.so/assets/[a-f0-9]{64}\.mp4\z`)
)

// IsGifsSoURL reports whether raw is a strict, canonical gifs.so CDN media URL
// (GIF, preview image, or MP4 video) under https://media.gifs.so/assets/.
func IsGifsSoURL(raw string) bool {
	return gifsSoURLPattern.MatchString(raw)
}

// IsGifsSoPreviewURL reports whether raw is a strict gifs.so CDN image/GIF URL
// suitable for <img> rendering (.gif, .png, .webp, or .jpg, never .mp4).
func IsGifsSoPreviewURL(raw string) bool {
	return gifsSoPreviewURLPattern.MatchString(raw)
}

// IsGifsSoVideoURL reports whether raw is a strict gifs.so CDN MP4 video URL
// suitable for <video> rendering (.mp4 only).
func IsGifsSoVideoURL(raw string) bool {
	return gifsSoVideoURLPattern.MatchString(raw)
}
