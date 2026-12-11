// Package app is a minimal Laravel Go application that searches with Cross
// Model Search, for the smoke tests in app_test.go.
package app

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	crossmodelsearch "github.com/protonemedia/laravel-go-cross-model-search"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes:     laravel.Routes{API: routes},
		Drivers:    []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Migrations: []db.Migration{{Name: "2026_12_11_000000_create_tables", Run: createTables}},
	}
}

func routes(route *routing.Router, cfg *config.Config) {
	route.Get("/search", search)
	route.Get("/search/relevance", relevance)
	route.Get("/search/full-text", fullText)
}

type Filters struct {
	Q        string `json:"q"`
	Sort     string `json:"sort"`
	MinViews int64  `json:"min_views"`
	Exact    bool   `json:"exact"`
}

// Hit is what the search returns for each result.
type Hit struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Title string `json:"title"`
}

func toHit(hit any) any {
	switch hit := hit.(type) {
	case Post:
		return Hit{"post", strconv.FormatInt(hit.ID, 10), hit.Title}
	case Video:
		return Hit{"video", hit.ID.String(), hit.Title}
	case Page:
		return Hit{"page", strconv.FormatInt(hit.ID, 10), hit.Title.V.EN}
	}

	return hit
}

// search is a site search: published posts by title, author and comments,
// videos by title and subtitle, and pages by their English title, ignoring
// case and paginated.
func search(r *web.Request) *web.Response {
	f, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}

	posts := model.Query[Post]().Scope(Published)
	videos := model.Query[Video]().When(f.MinViews > 0, func(q *model.Builder[Video]) *model.Builder[Video] {
		return q.WhereGe("views", f.MinViews)
	})

	s := crossmodelsearch.New(f.Q).
		AddQuery(posts, "title", "user.name").OrderBy("published_at").
		Through[Post, Comment]("comments", "body").
		AddQuery(videos, "title", "subtitle").OrderBy("released_at").
		Add[Page]("title->en").
		BeginWithWildcard().
		IgnoreCase().
		When(f.Exact, func(s *crossmodelsearch.Search) *crossmodelsearch.Search {
			return s.ExactMatch()
		})
	switch f.Sort {
	case "newest":
		s = s.OrderByDesc()
	case "videos-first":
		s = s.OrderByModel(Video{}, Post{}, Page{})
	}

	hits, err := s.Paginate(r, r.Page(3))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(hits.Map(toHit).Appends(url.Values{"q": {f.Q}, "sort": {f.Sort}}))
}

// relevance orders posts and videos by how often the terms appear, and
// answers 422 when the search also goes through comments.
func relevance(r *web.Request) *web.Response {
	q := r.URL.Query()
	s := crossmodelsearch.New(q.Get("q")).
		AddQuery(model.Query[Post]().Scope(Published), "title", "body").
		When(q.Has("comments"), func(s *crossmodelsearch.Search) *crossmodelsearch.Search {
			return s.Through[Post, Comment]("comments", "body")
		}).
		Add[Video]("title", "description").
		BeginWithWildcard().
		IgnoreCase().
		OrderByRelevance()

	return results(r, s)
}

// fullText searches post titles with like, and video descriptions with the
// database's full-text search.
func fullText(r *web.Request) *web.Response {
	s := crossmodelsearch.New(r.URL.Query().Get("q")).
		Add[Post]("title").
		AddFullText[Video]("description")

	return results(r, s)
}

func results(r *web.Request, s *crossmodelsearch.Search) *web.Response {
	hits, err := s.Get(r)
	if errors.Is(err, crossmodelsearch.ErrOrderByRelevance) {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
	}
	if err != nil {
		return web.Fail(err)
	}
	count, err := s.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	out := make([]any, len(hits))
	for i, hit := range hits {
		out[i] = toHit(hit)
	}

	return web.JSON(map[string]any{"count": count, "hits": out})
}
