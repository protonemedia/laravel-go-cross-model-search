package crossmodelsearch_test

import (
	"context"
	"fmt"

	crossmodelsearch "github.com/protonemedia/laravel-go-cross-model-search"
	"go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"
)

func Example() {
	app, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_KEY":      crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL": "sqlite::memory:",
		}),
		Drivers: []db.Driver{sqlite.Driver},
	})
	if err != nil {
		panic(err)
	}
	defer app.Close()

	ctx := app.Context(context.Background())
	if err := createTables(ctx); err != nil {
		panic(err)
	}
	err = model.CreateMany(ctx, []Post{
		{Title: "Howto: search", UpdatedAt: at(2)},
		{Title: "Release notes", UpdatedAt: at(3)},
	})
	if err != nil {
		panic(err)
	}
	if err := model.Create(ctx, &Video{Title: "Howto: paginate", UpdatedAt: at(1)}); err != nil {
		panic(err)
	}

	hits, err := crossmodelsearch.New("howto").
		Add[Post]("title").
		Add[Video]("title").
		Get(ctx)
	if err != nil {
		panic(err)
	}

	for _, hit := range hits {
		switch hit := hit.(type) {
		case Post:
			fmt.Println("Post:", hit.Title)
		case Video:
			fmt.Println("Video:", hit.Title)
		}
	}
	// Output:
	// Video: Howto: paginate
	// Post: Howto: search
}

func ExampleParseTerms() {
	fmt.Printf("%q\n", crossmodelsearch.ParseTerms(`"bass guitar" drums`))
	// Output: ["bass guitar" "drums"]
}
