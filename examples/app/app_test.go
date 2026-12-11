package app_test

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app"
)

// The smoke tests run the application against DATABASE_URL, or an in-memory
// SQLite database when it's empty, such as
// DATABASE_URL=postgres://postgres@127.0.0.1/search go test ./...

type hit struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Title string `json:"title"`
}

type page struct {
	Data        []hit   `json:"data"`
	Total       int     `json:"total"`
	NextPageURL *string `json:"next_page_url"`
}

type results struct {
	Count int    `json:"count"`
	Hits  []hit  `json:"hits"`
	Error string `json:"error"`
}

func titles(hits []hit) []string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.Title
	}

	return out
}

func day(s string) *time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}

	return &t
}

func seed(t *testing.T, ctx context.Context) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	taylor, jess := app.User{Name: "Taylor"}, app.User{Name: "Jess"}
	must(model.Create(ctx, &taylor))
	must(model.Create(ctx, &jess))

	posts := []app.Post{
		{UserID: taylor.ID, Title: "Routing in Laravel Go", Body: "Laravel Go routes for Laravel apps.", PublishedAt: day("2026-11-01")},
		{UserID: jess.ID, Title: "Eloquent tips for Laravel PHP", Body: "Scopes and casts.", PublishedAt: day("2026-10-15")},
		{UserID: taylor.ID, Title: "Draft: queues", Body: "Workers.", PublishedAt: nil},
		{UserID: jess.ID, Title: "Caching howto", Body: "Locks.", PublishedAt: day("2026-09-01"), DeletedAt: day("2026-09-02")},
	}
	for i := 1; i <= 5; i++ {
		posts = append(posts, app.Post{UserID: taylor.ID, Title: fmt.Sprintf("Release notes %02d", i), Body: "Fixes.", PublishedAt: day(fmt.Sprintf("2026-06-%02d", i))})
	}
	for i := range posts {
		must(model.Create(ctx, &posts[i]))
	}
	must(model.Create(ctx, &app.Comment{PostID: posts[0].ID, Body: "Great howto, the route groups helped."}))

	subtitle := "Relationships explained"
	videos := []app.Video{
		{Title: "Laravel Go in 10 minutes", Description: "A quick howto that builds a blog.", Views: 5000, ReleasedAt: *day("2026-11-20")},
		{Title: "Eloquent howto", Subtitle: &subtitle, Description: "Eager loading.", Views: 3000, ReleasedAt: *day("2026-08-12")},
		{Title: "50% faster tests", Description: "Parallel testing.", Views: 800, ReleasedAt: *day("2026-07-07")},
		{Title: "500 Tailwind tips", Description: "Utility classes.", Views: 450, ReleasedAt: *day("2026-05-05")},
	}
	for i := range videos {
		must(model.Create(ctx, &videos[i]))
	}
	for _, title := range []app.Translations{{EN: "About us", NL: "Over ons"}, {EN: "Pricing", NL: "Prijzen"}} {
		must(model.Create(ctx, &app.Page{Title: db.NewJSON(title)}))
	}
}

func TestSmoke(t *testing.T) {
	client := laraveltest.New(t, app.Options(),
		laraveltest.Env(map[string]string{
			"APP_KEY":           crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL":      cmp.Or(os.Getenv("DATABASE_URL"), "sqlite::memory:"),
			"OTEL_SDK_DISABLED": "true",
		}),
		laraveltest.RefreshDatabase,
	)
	ctx := client.Context()
	seed(t, ctx)
	dialect := db.From(ctx).Dialect()

	search := func(t *testing.T, query string) page {
		t.Helper()
		return client.GetJSON("/api/search?" + query).AssertOK().JSON[page]()
	}
	run := func(t *testing.T, path string) results {
		t.Helper()
		return client.GetJSON(path).JSON[results]()
	}
	assertTitles := func(t *testing.T, got []hit, want ...string) {
		t.Helper()
		if !slices.Equal(titles(got), want) {
			t.Errorf("the titles are %q, want %q", titles(got), want)
		}
	}

	t.Run("searches posts, videos, and pages in one list, ignoring case", func(t *testing.T) {
		got := search(t, "q=laravel")
		assertTitles(t, got.Data, "Eloquent tips for Laravel PHP", "Routing in Laravel Go", "Laravel Go in 10 minutes")
		if got.Total != 3 {
			t.Errorf("the total is %d, want 3", got.Total)
		}
	})

	t.Run("leaves out drafts and soft-deleted posts through a scope", func(t *testing.T) {
		assertTitles(t, search(t, "q=draft").Data)
		assertTitles(t, search(t, "q=caching").Data)
	})

	t.Run("searches a typed relationship, ignoring case", func(t *testing.T) {
		assertTitles(t, search(t, "q=GREAT").Data, "Routing in Laravel Go")
	})

	t.Run("searches a relationship column", func(t *testing.T) {
		assertTitles(t, search(t, "q=Jess").Data, "Eloquent tips for Laravel PHP")
	})

	t.Run("orders newest first by each model's own date column", func(t *testing.T) {
		assertTitles(t, search(t, "q=laravel&sort=newest").Data, "Laravel Go in 10 minutes", "Routing in Laravel Go", "Eloquent tips for Laravel PHP")
	})

	t.Run("orders by model", func(t *testing.T) {
		assertTitles(t, search(t, "q=laravel&sort=videos-first").Data, "Laravel Go in 10 minutes", "Eloquent tips for Laravel PHP", "Routing in Laravel Go")
	})

	t.Run("filters one model's query", func(t *testing.T) {
		assertTitles(t, search(t, "q=eloquent&min_views=4000").Data, "Eloquent tips for Laravel PHP")
		assertTitles(t, search(t, "q=eloquent").Data, "Eloquent howto", "Eloquent tips for Laravel PHP")
	})

	t.Run("matches a JSON path exactly, ignoring case", func(t *testing.T) {
		assertTitles(t, search(t, "q="+url.QueryEscape(`"ABOUT US"`)+"&exact=1").Data, "About us")
	})

	t.Run("paginates and keeps the search in the page links", func(t *testing.T) {
		first := search(t, "q=release&sort=newest")
		assertTitles(t, first.Data, "Release notes 05", "Release notes 04", "Release notes 03")
		if first.Total != 5 || first.NextPageURL == nil || !strings.Contains(*first.NextPageURL, "q=release&sort=newest") {
			t.Errorf("the total is %d and the next page is %v, want 5 and a link that keeps the search", first.Total, first.NextPageURL)
		}
		assertTitles(t, search(t, "q=release&sort=newest&page=2").Data, "Release notes 02", "Release notes 01")
	})

	t.Run("matches % in a term only as itself", func(t *testing.T) {
		assertTitles(t, search(t, "q="+url.QueryEscape("50%")).Data, "50% faster tests")
	})

	t.Run("loads models with UUID keys", func(t *testing.T) {
		got := search(t, "q=tailwind").Data
		if len(got) != 1 || !regexp.MustCompile(`^[0-9a-f-]{36}$`).MatchString(got[0].ID) {
			t.Errorf("the hits are %v, want one video with a UUID", got)
		}
	})

	t.Run("orders by relevance and counts", func(t *testing.T) {
		got := run(t, "/api/search/relevance?q=laravel")
		if got.Count != 3 || len(got.Hits) != 3 || got.Hits[0].Title != "Routing in Laravel Go" {
			t.Errorf("the results are %+v, want 3 with the post that names Laravel three times first", got)
		}
	})

	t.Run("reports relevance through a relationship as an error", func(t *testing.T) {
		client.GetJSON("/api/search/relevance?q=laravel&comments=1").AssertStatus(422)
	})

	t.Run("uses the database's full-text search", func(t *testing.T) {
		if dialect == db.MySQL || dialect == db.MariaDB {
			t.Skip("InnoDB's full-text search doesn't see the rows of the test's transaction, which is never committed")
		}
		assertTitles(t, run(t, "/api/search/full-text?q=blog").Hits, "Laravel Go in 10 minutes")
	})
}
