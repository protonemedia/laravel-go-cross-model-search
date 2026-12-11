# Cross Model Search for Laravel Go

> [!WARNING]
> This package is in beta, like Laravel Go itself. Releases before 1.0 may include breaking changes to its API.

Cross Model Search lets you search through multiple models at once. It supports sorting, pagination, scoped queries, eager loading, and searching through single or multiple columns, and it returns the results of every model as one list.

Using Laravel PHP? Use [Laravel Cross Eloquent Search](https://github.com/protonemedia/laravel-cross-eloquent-search) instead.

## Documentation

The documentation lives in the [`docs`](docs) directory. It covers installation, searching, sorting, pagination, relationships, full-text search, and eager loading.

## Installation

The module is in beta, so the command names its version:

```bash
go get github.com/protonemedia/laravel-go-cross-model-search@v0.1.0-beta.1
go mod tidy
```

The module requires Go 1.27 or higher and Laravel Go 0.3, with MySQL 8.0+, PostgreSQL 12+, or SQLite 3. It needs no registration.

## Usage

Start a search with the search term, add each model with the columns to search through, and run it:

```go
package search

import (
	"fmt"

	crossmodelsearch "github.com/protonemedia/laravel-go-cross-model-search"
	"go.laravel.com/web"

	"app/models"
)

func Index(r *web.Request) *web.Response {
	hits, err := crossmodelsearch.New("howto").
		Add[models.Post]("title").
		Add[models.Video]("title").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	for _, hit := range hits {
		switch hit := hit.(type) {
		case models.Post:
			fmt.Println("Post:", hit.Title)
		case models.Video:
			fmt.Println("Video:", hit.Title)
		}
	}

	return web.JSON(hits)
}
```

The [documentation](docs/searching.md) covers everything else a search may do, from wildcards and sorting to pagination and relationships.

## Testing

```bash
go test -race ./...
```

The tests run against in-memory SQLite, and compare the SQL that a search compiles for MySQL and PostgreSQL. The module in `examples/docs` compiles every Laravel Go example in the documentation:

```bash
cd examples/docs && go test ./...
```

## License

The MIT License (MIT). Please see [License File](LICENSE.md) for more information.
