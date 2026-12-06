// Package gifsso provides the official zero-dependency Go SDK for the gifs.so
// reaction GIF REST API and Tenor v2 compatibility endpoints.
//
// Basic usage:
//
//	client := gifsso.NewClient(
//		gifsso.WithAPIKey(os.Getenv("GIFS_API_KEY")),
//		gifsso.WithCache(5*time.Minute, 256),
//		gifsso.WithBackoff(15*time.Second),
//		gifsso.WithMaxConcurrency(8),
//	)
//
//	res, err := client.Search(ctx, gifsso.SearchParams{
//		Query: "cat",
//		Limit: 12,
//	})
//	if err != nil {
//		log.Fatal(err)
//	}
//	for _, g := range res.Items {
//		fmt.Println(g.Title, g.GifURL)
//	}
package gifsso
