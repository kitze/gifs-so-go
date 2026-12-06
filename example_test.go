package gifsso_test

import (
	"fmt"
	"net/http"
	"os"
	"time"

	gifsso "github.com/kitze/gifs-so-go"
)

func ExampleNewClient() {
	client := gifsso.NewClient(
		gifsso.WithAPIKey(os.Getenv("GIFS_API_KEY")),
		gifsso.WithCache(5*time.Minute, 256),
		gifsso.WithBackoff(15*time.Second),
		gifsso.WithMaxConcurrency(8),
	)
	_ = client
}

func ExampleNewSearchProxyHandler() {
	client := gifsso.NewClient(
		gifsso.WithAPIKey(os.Getenv("GIFS_API_KEY")),
		gifsso.WithCache(5*time.Minute, 256),
		gifsso.WithBackoff(15*time.Second),
	)

	mux := http.NewServeMux()
	mux.Handle("GET /api/gifs/search", gifsso.NewSearchProxyHandler(client))
	_ = mux
}

func ExampleIsGifsSoURL() {
	gif := "https://media.gifs.so/assets/031079e127788392e8efd1c00256ccc1e715e96b3b38d6d538054a330d0533df.gif"
	mp4 := "https://media.gifs.so/assets/4b184fa9bf297f5c0bd2e2b906c5a7b15a8d50970631ca8cda4ef31cd6a7246a.mp4"

	fmt.Println(gifsso.IsGifsSoURL(gif))
	fmt.Println(gifsso.IsGifsSoPreviewURL(gif))
	fmt.Println(gifsso.IsGifsSoVideoURL(mp4))
	fmt.Println(gifsso.IsGifsSoPreviewURL(mp4))
	// Output:
	// true
	// true
	// true
	// false
}
