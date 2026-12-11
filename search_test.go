package crossmodelsearch_test

import (
	"errors"
	"slices"
	"testing"

	crossmodelsearch "github.com/protonemedia/laravel-go-cross-model-search"
	"go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func assertLabels(t *testing.T, hits []any, err error, want ...string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if got := labels(hits); !slices.Equal(got, want) {
		t.Errorf("results are %v, want %v", got, want)
	}
}

func TestSearchesTwoModelsAndOrdersByUpdatedAtByDefault(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "foo", UpdatedAt: at(2)})
	create(t, ctx, Post{Title: "bar", UpdatedAt: at(3)})
	create(t, ctx, Video{Title: "foo", UpdatedAt: at(1)})

	hits, err := crossmodelsearch.New("foo").
		Add[Post]("title").
		Add[Video]("title").
		Get(ctx)

	assertLabels(t, hits, err, "Video1", "Post1")
}

func TestSearchesInMultipleColumns(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "foo", UpdatedAt: at(1)})
	create(t, ctx, Post{Title: "bar", Body: ptr("foo"), UpdatedAt: at(2)})
	create(t, ctx, Video{Title: "bar", Subtitle: ptr("foo"), UpdatedAt: at(3)})
	create(t, ctx, Video{Title: "bar", UpdatedAt: at(4)})

	hits, err := crossmodelsearch.New("foo").
		Add[Post]("title", "body").
		Add[Video]("title", "subtitle").
		Get(ctx)

	assertLabels(t, hits, err, "Post1", "Post2", "Video1")
}

func TestCountsTheResults(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "foo", UpdatedAt: at(1)})
	create(t, ctx, Post{Title: "bar", UpdatedAt: at(2)})
	create(t, ctx, Video{Title: "foo", UpdatedAt: at(3)})

	count, err := crossmodelsearch.New("foo").Add[Post]("title").Add[Video]("title").Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Errorf("count is %d, want 2", count)
	}
}

func TestSearchesForAPhrase(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "foo bar", UpdatedAt: at(1)})
	create(t, ctx, Post{Title: "foo", UpdatedAt: at(2)})
	create(t, ctx, Post{Title: "bar", UpdatedAt: at(3)})

	hits, err := crossmodelsearch.New(`"foo bar"`).Add[Post]("title").Get(ctx)
	assertLabels(t, hits, err, "Post1")

	hits, err = crossmodelsearch.New("foo bar").Add[Post]("title").Get(ctx)
	assertLabels(t, hits, err, "Post1", "Post2", "Post3")

	hits, err = crossmodelsearch.New("foo bar").Add[Post]("title").DontParseTerm().Get(ctx)
	assertLabels(t, hits, err, "Post1")
}

func TestMatchesExactlyAndCanIgnoreCase(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "Laravel", UpdatedAt: at(1)})
	create(t, ctx, Post{Title: "laravel", UpdatedAt: at(2)})
	create(t, ctx, Post{Title: "Laravel tips", UpdatedAt: at(3)})
	create(t, ctx, Video{Title: "LARAVEL", UpdatedAt: at(4)})

	search := crossmodelsearch.New("Laravel").Add[Post]("title").Add[Video]("title").ExactMatch()

	hits, err := search.Get(ctx)
	assertLabels(t, hits, err, "Post1")

	hits, err = search.IgnoreCase().Get(ctx)
	assertLabels(t, hits, err, "Post1", "Post2", "Video1")

	hits, err = search.IgnoreCase(false).Get(ctx)
	assertLabels(t, hits, err, "Post1")

	// A relationship's column keeps the term's case, so ignoring case never
	// loses a match there.
	create(t, ctx, Comment{PostID: 3, Body: "Laravel"})
	hits, err = crossmodelsearch.New("Laravel").Add[Post]("comments.body").ExactMatch().IgnoreCase().Get(ctx)
	assertLabels(t, hits, err, "Post3")
}

func TestIgnoresCaseOfLikeMatches(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "Laravel tips", UpdatedAt: at(1)})
	create(t, ctx, Post{Title: "laravel news", UpdatedAt: at(2)})

	hits, err := crossmodelsearch.New("LARAVEL").Add[Post]("title").IgnoreCase().Get(ctx)
	assertLabels(t, hits, err, "Post1", "Post2")
}

func TestParsesTheTerms(t *testing.T) {
	cases := map[string][]string{
		"foo":                 {"foo"},
		"foo ":                {"foo"},
		" foo ":               {"foo"},
		"foo bar":             {"foo", "bar"},
		"foo   bar":           {"foo", "bar"},
		`"foo bar"`:           {"foo bar"},
		`"foo bar" baz`:       {"foo bar", "baz"},
		`"say ""hi"""`:        {`say "hi"`},
		`foo"bar`:             {`foo"bar`},
		`"bass guitar" drums`: {"bass guitar", "drums"},
		"":                    {},
		"   ":                 {},
		`""`:                  {},

		// These follow PHP's str_getcsv, as Laravel PHP returned them: whitespace before the quote
		// that opens a phrase is left out, and a backslash keeps the character after it.
		"\t\"bass guitar\" drums": {"bass guitar", "drums"},
		`"say \"hi\" now" drums`:  {`say \"hi\" now`, "drums"},
		`"a\\"b c`:                {`a\\b`, "c"},

		// Laravel PHP drops the term 0, because Collection::filter leaves out falsy values, so its
		// search for 0 matches every model. Laravel Rust and Laravel Go keep it.
		"0 drums": {"0", "drums"},
	}
	for terms, want := range cases {
		if got := crossmodelsearch.ParseTerms(terms); !slices.Equal(got, want) {
			t.Errorf("ParseTerms(%q) is %q, want %q", terms, got, want)
		}
	}
}

func TestSearchesWithoutATerm(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "foo", UpdatedAt: at(2)})
	create(t, ctx, Video{Title: "bar", UpdatedAt: at(1)})
	create(t, ctx, Tag{Name: "baz"})

	hits, err := crossmodelsearch.New("").Add[Post]("title").Add[Video]().Get(ctx)
	assertLabels(t, hits, err, "Video1", "Post1")

	// A model without columns isn't filtered by the terms either.
	hits, err = crossmodelsearch.New("foo").Add[Post]("title").Add[Video]().Get(ctx)
	assertLabels(t, hits, err, "Video1", "Post1")
}

func TestAddsModelsConditionally(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "foo", UpdatedAt: at(1)})
	create(t, ctx, Video{Title: "foo", UpdatedAt: at(2)})

	search := func(admin bool) *crossmodelsearch.Search {
		return crossmodelsearch.New("foo").
			Add[Post]("title").
			When(admin, func(s *crossmodelsearch.Search) *crossmodelsearch.Search {
				return s.Add[Video]("title")
			})
	}

	hits, err := search(false).Get(ctx)
	assertLabels(t, hits, err, "Post1")

	hits, err = search(true).Get(ctx)
	assertLabels(t, hits, err, "Post1", "Video1")
}

func TestMatchesTheStartOfAValueUnlessTheEndWildcardIsOff(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "macos", UpdatedAt: at(1)})
	create(t, ctx, Post{Title: "osx", UpdatedAt: at(2)})
	create(t, ctx, Post{Title: "os", UpdatedAt: at(3)})
	create(t, ctx, Post{Title: "kosmos tools", UpdatedAt: at(4)})

	search := crossmodelsearch.New("os").Add[Post]("title")

	hits, err := search.Get(ctx)
	assertLabels(t, hits, err, "Post2", "Post3")

	hits, err = search.BeginWithWildcard().Get(ctx)
	assertLabels(t, hits, err, "Post1", "Post2", "Post3", "Post4")

	hits, err = search.BeginWithWildcard().EndWithWildcard(false).Get(ctx)
	assertLabels(t, hits, err, "Post1", "Post3")

	hits, err = search.EndWithWildcard(false).Get(ctx)
	assertLabels(t, hits, err, "Post3")
}

// As in Laravel PHP, % and _ in a term are wildcards of the like operator.
func TestPercentUnderscoreAndBackslashInTermsMatchThemselves(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "100% done", UpdatedAt: at(1)})
	create(t, ctx, Post{Title: "1000 things", UpdatedAt: at(2)})
	create(t, ctx, Post{Title: "_00 things", UpdatedAt: at(3)})
	create(t, ctx, Post{Title: "200 things", UpdatedAt: at(4)})
	create(t, ctx, Post{Title: `C:\Users`, UpdatedAt: at(5)})
	create(t, ctx, Post{Title: "C:Users", UpdatedAt: at(6)})

	for _, ignoreCase := range []bool{false, true} {
		find := func(terms string) ([]any, error) {
			return crossmodelsearch.New(terms).Add[Post]("title").IgnoreCase(ignoreCase).Get(ctx)
		}

		hits, err := find("100%")
		assertLabels(t, hits, err, "Post1")

		hits, err = find("_00")
		assertLabels(t, hits, err, "Post3")

		hits, err = find(`C:\`)
		assertLabels(t, hits, err, "Post5")
	}

	// Relationship columns escape the terms too.
	create(t, ctx, Comment{PostID: 1, Body: "_00 points", UpdatedAt: at(1)})
	create(t, ctx, Comment{PostID: 2, Body: "100 points", UpdatedAt: at(2)})
	hits, err := crossmodelsearch.New("_00").Add[Post]("comments.body").Get(ctx)
	assertLabels(t, hits, err, "Post1")
}

func TestOrdersByACustomColumnAndDirection(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "learn go", PublishedAt: ptr(at(3)), UpdatedAt: at(10)})
	create(t, ctx, Post{Title: "learn php", PublishedAt: ptr(at(1)), UpdatedAt: at(11)})
	create(t, ctx, Video{Title: "learn rust", PublishedAt: ptr(at(2)), UpdatedAt: at(5)})

	search := crossmodelsearch.New("learn").
		Add[Post]("title").OrderBy("published_at").
		Add[Video]("title").OrderBy("published_at")

	hits, err := search.Get(ctx)
	assertLabels(t, hits, err, "Post2", "Video1", "Post1")

	hits, err = search.OrderByDesc().Get(ctx)
	assertLabels(t, hits, err, "Post1", "Video1", "Post2")

	hits, err = search.OrderByDesc().OrderByAsc().Get(ctx)
	assertLabels(t, hits, err, "Post2", "Video1", "Post1")

	// OrderBy sets the order column of the model added last only.
	hits, err = crossmodelsearch.New("learn").Add[Post]("title").OrderBy("published_at").Add[Video]("title").Get(ctx)
	assertLabels(t, hits, err, "Post2", "Post1", "Video1")
}

func TestBreaksTiesByTheOrderOfAddingThenByKey(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Video{Title: "foo", UpdatedAt: at(1)})
	create(t, ctx, Post{Title: "foo", UpdatedAt: at(1)})
	create(t, ctx, Post{Title: "foo", UpdatedAt: at(1)})
	create(t, ctx, Video{Title: "foo", UpdatedAt: at(1)})

	hits, err := crossmodelsearch.New("foo").Add[Post]("title").Add[Video]("title").Get(ctx)
	assertLabels(t, hits, err, "Post1", "Post2", "Video1", "Video2")

	hits, err = crossmodelsearch.New("foo").Add[Video]("title").Add[Post]("title").OrderByDesc().Get(ctx)
	assertLabels(t, hits, err, "Video1", "Video2", "Post1", "Post2")
}

func TestOrdersAModelWithoutTimestampsByItsKey(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Tag{Name: "b"})
	create(t, ctx, Tag{Name: "a"})

	hits, err := crossmodelsearch.New("").Add[Tag]("name").OrderByDesc().Get(ctx)
	assertLabels(t, hits, err, "Tag2", "Tag1")
}

func TestConstrainsEachModelWithItsQuery(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "compile", PublishedAt: ptr(at(1)), UpdatedAt: at(1)})
	create(t, ctx, Post{Title: "compile", UpdatedAt: at(2)})
	create(t, ctx, Video{Title: "compile", UpdatedAt: at(3)})

	published := model.Query[Post]().WhereNotNull("published_at")

	hits, err := crossmodelsearch.New("compile").
		AddQuery(published, "title").
		Add[Video]("title").
		Get(ctx)
	assertLabels(t, hits, err, "Post1", "Video1")
}

func TestPaginatesTheResults(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	for i := range 3 {
		create(t, ctx, Post{Title: "foo", UpdatedAt: at(2 * i)})
		create(t, ctx, Video{Title: "foo", UpdatedAt: at(2*i + 1)})
	}
	search := crossmodelsearch.New("foo").Add[Post]("title").Add[Video]("title")

	page, err := search.Paginate(ctx, pagination.Page{Number: 2, Size: 4})
	if err != nil {
		t.Fatal(err)
	}
	assertLabels(t, page.Items(), nil, "Post3", "Video3")
	if page.Total() != 6 || page.CurrentPage() != 2 || page.LastPage() != 2 {
		t.Errorf("the paginator holds total %d, page %d of %d, want 6, 2 of 2", page.Total(), page.CurrentPage(), page.LastPage())
	}

	simple, err := search.SimplePaginate(ctx, pagination.Page{Number: 1, Size: 4})
	if err != nil {
		t.Fatal(err)
	}
	assertLabels(t, simple.Items(), nil, "Post1", "Video1", "Post2", "Video2")
	if !simple.HasMorePages() {
		t.Error("the simple paginator has no more pages, want more")
	}
}

func TestPaginatesFromTheRequest(t *testing.T) {
	client := newClient(t, laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
		o.Routes.Web = func(route *routing.Router, _ *config.Config) {
			route.Get("/search", func(r *web.Request) *web.Response {
				hits, err := crossmodelsearch.New(r.URL.Query().Get("q")).
					Add[Post]("title").
					Add[Video]("title").
					Paginate(r, r.PageNamed("results", 1))
				if err != nil {
					return web.Fail(err)
				}
				return web.JSON(hits.WithQueryString())
			})
		}
	}))
	ctx := client.Context()
	create(t, ctx, Post{Title: "build", UpdatedAt: at(1)})
	create(t, ctx, Video{Title: "build", UpdatedAt: at(2)})

	client.Get("/search?q=build&results=2").
		AssertOK().
		AssertJSONPath("current_page", 2).
		AssertJSONPath("total", 2).
		AssertJSONPath("data.0.title", "build").
		AssertJSONPath("prev_page_url", "http://example.com/search?q=build&results=1")
}

func TestEagerLoadsTheRelationshipsOfEachModel(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	post := create(t, ctx, Post{Title: "guitar", UpdatedAt: at(1)})
	create(t, ctx, Comment{PostID: post.ID, Body: "nice", UpdatedAt: at(1)})

	hits, err := crossmodelsearch.New("guitar").
		AddQuery(model.Query[Post]().With("comments"), "title").
		Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if comments := hits[0].(Post).Comments; len(comments) != 1 || comments[0].Body != "nice" {
		t.Errorf("the post's comments are %v, want the one comment", comments)
	}
}

func TestSearchesThroughNestedRelationships(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	user := create(t, ctx, User{Biography: ptr("solution architect")})
	video := create(t, ctx, Video{Title: "bar", UpdatedAt: at(1)})
	create(t, ctx, Video{Title: "baz", UpdatedAt: at(2)})
	post := create(t, ctx, Post{Title: "foo", VideoID: &video.ID, UserID: &user.ID, UpdatedAt: at(3)})
	create(t, ctx, Post{Title: "qux", UpdatedAt: at(4)})
	create(t, ctx, Comment{PostID: post.ID, Body: "the solution", UpdatedAt: at(1)})

	hits, err := crossmodelsearch.New("solution").
		Add[Post]("comments.body").
		Add[Video]("posts.user.biography").
		BeginWithWildcard().
		Get(ctx)
	assertLabels(t, hits, err, "Video1", "Post1")

	// A search without terms doesn't filter through relationships.
	hits, err = crossmodelsearch.New("").Add[Post]("comments.body").Get(ctx)
	assertLabels(t, hits, err, "Post1", "Post2")

	// A model's own columns and its relationships combine.
	hits, err = crossmodelsearch.New("qux solution").Add[Post]("title", "comments.body").BeginWithWildcard().Get(ctx)
	assertLabels(t, hits, err, "Post1", "Post2")
}

func TestOrdersByModel(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "Artisan", UpdatedAt: at(3)})
	create(t, ctx, Post{Title: "Artisan", UpdatedAt: at(1)})
	create(t, ctx, Video{Title: "Artisan", UpdatedAt: at(2)})
	create(t, ctx, Blog{Title: "Artisan", UpdatedAt: at(0)})

	search := crossmodelsearch.New("Artisan").
		Add[Blog]("title").
		Add[Post]("title").
		Add[Video]("title").
		OrderByModel(Video{}, Post{})

	hits, err := search.Get(ctx)
	assertLabels(t, hits, err, "Video1", "Post2", "Post1", "Blog1")

	hits, err = search.OrderByDesc().Get(ctx)
	assertLabels(t, hits, err, "Blog1", "Post1", "Post2", "Video1")
}

func TestOrdersByRelevance(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "Apple introduces iPhone 13 and iPhone 13 mini", UpdatedAt: at(1)})
	create(t, ctx, Post{Title: "Apple unveils new iPad mini with breakthrough performance in stunning new design", UpdatedAt: at(2)})
	create(t, ctx, Video{Title: "iPad and iPad and iPad", UpdatedAt: at(0)})

	search := crossmodelsearch.New("Apple iPad").
		Add[Post]("title").
		Add[Video]("title").
		BeginWithWildcard()

	hits, err := search.OrderByRelevance().Get(ctx)
	assertLabels(t, hits, err, "Video1", "Post2", "Post1")

	hits, err = search.OrderByRelevance().OrderByModel(Post{}).Get(ctx)
	assertLabels(t, hits, err, "Post2", "Post1", "Video1")

	// A search without terms orders by the order column, lowest first.
	hits, err = crossmodelsearch.New("").Add[Post]("title").Add[Video]("title").OrderByRelevance().Get(ctx)
	assertLabels(t, hits, err, "Video1", "Post1", "Post2")
}

func TestCantOrderByRelevanceThroughRelationships(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()

	_, err := crossmodelsearch.New("solution").Add[Post]("title", "comments.body").OrderByRelevance().Get(ctx)
	if !errors.Is(err, crossmodelsearch.ErrOrderByRelevance) {
		t.Errorf("the error is %v, want ErrOrderByRelevance", err)
	}
}

func TestFullTextSearchOnSQLiteMatchesEveryWordAndNoExcludedWord(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Blog{Title: "framework", Subtitle: ptr("php"), Body: ptr("css"), UpdatedAt: at(1)})
	create(t, ctx, Blog{Title: "framework", Subtitle: ptr("php"), Body: ptr("go"), UpdatedAt: at(2)})
	create(t, ctx, Blog{Title: "framework", UpdatedAt: at(3)})
	create(t, ctx, Blog{Title: "php", Subtitle: ptr("rust"), Body: ptr("go"), UpdatedAt: at(4)})
	create(t, ctx, Post{Title: "framework css", UpdatedAt: at(5)})

	hits, err := crossmodelsearch.New("framework +php -css").
		Add[Post]("title").
		AddFullText[Blog]("title", "subtitle", "body").FullTextMode(db.Boolean).
		BeginWithWildcard().
		Get(ctx)

	// As in Laravel PHP, a row whose column is NULL doesn't match an excluded
	// word, so Blog3 is left out with Blog1. The post's title matches with
	// like, because Add doesn't search with full-text search.
	assertLabels(t, hits, err, "Blog2", "Post1")
}

func TestASearchWithoutModelsFails(t *testing.T) {
	client := newClient(t)

	_, err := crossmodelsearch.New("foo").Get(client.Context())
	if !errors.Is(err, crossmodelsearch.ErrNoModels) {
		t.Errorf("the error is %v, want ErrNoModels", err)
	}
}

func TestAReusedSearchStaysUnchanged(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	create(t, ctx, Post{Title: "foo", UpdatedAt: at(1)})
	create(t, ctx, Video{Title: "foo", UpdatedAt: at(2)})

	posts := crossmodelsearch.New("foo").Add[Post]("title")
	both := posts.Add[Video]("title").OrderByDesc()

	hits, err := posts.Get(ctx)
	assertLabels(t, hits, err, "Post1")

	hits, err = both.Get(ctx)
	assertLabels(t, hits, err, "Video1", "Post1")
}

func TestSearchesThroughTypedRelationships(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	user := create(t, ctx, User{Biography: ptr("Solution Architect")})
	video := create(t, ctx, Video{Title: "bar", UpdatedAt: at(1)})
	post := create(t, ctx, Post{Title: "foo", VideoID: &video.ID, UserID: &user.ID, UpdatedAt: at(2)})
	create(t, ctx, Post{Title: "qux", UpdatedAt: at(3)})
	create(t, ctx, Comment{PostID: post.ID, Body: "The Solution", UpdatedAt: at(1)})

	// SQLite compares case with =, so only Through, which lowers the
	// related column, finds the comment and the biography.
	hits, err := crossmodelsearch.New(`"the solution" "solution architect"`).
		Add[Post]("title").Through[Post, Comment]("comments", "body").
		Add[Video]().Through[Video, User]("posts.user", "biography").
		ExactMatch().IgnoreCase().
		Get(ctx)
	assertLabels(t, hits, err, "Video1", "Post1")

	hits, err = crossmodelsearch.New(`"the solution"`).Add[Post]("comments.body").ExactMatch().IgnoreCase().Get(ctx)
	assertLabels(t, hits, err)

	// The model's own columns still match.
	hits, err = crossmodelsearch.New("qux").Add[Post]("title").Through[Post, Comment]("comments", "body").Get(ctx)
	assertLabels(t, hits, err, "Post2")

	_, err = crossmodelsearch.New("qux").Add[Post]("title").Through[Post, Comment]("comments", "body").OrderByRelevance().Get(ctx)
	if !errors.Is(err, crossmodelsearch.ErrOrderByRelevance) {
		t.Errorf("ordering by relevance through a relationship returned %v, want ErrOrderByRelevance", err)
	}
}

func TestPanicsOnAColumnTheModelDoesntHave(t *testing.T) {
	cases := map[string]func(){
		"own column":      func() { crossmodelsearch.New("").Add[Post]("titel") },
		"relationship":    func() { crossmodelsearch.New("").Add[Post]("coments.body") },
		"related column":  func() { crossmodelsearch.New("").Add[Post]("comments.bdy") },
		"order column":    func() { crossmodelsearch.New("").Add[Post]("title").OrderBy("publishd_at") },
		"no model":        func() { crossmodelsearch.New("").OrderBy("published_at") },
		"like model mode": func() { crossmodelsearch.New("").Add[Post]("title").FullTextMode(db.Boolean) },
		"full-text relationship": func() {
			crossmodelsearch.New("").AddFullText[Post]("comments.body")
		},
		"through another model": func() {
			crossmodelsearch.New("").Add[Video]().Through[Post, Comment]("comments", "body")
		},
		"through a missing relationship": func() {
			crossmodelsearch.New("").Add[Post]().Through[Post, Comment]("coments", "body")
		},
		"through the wrong model": func() {
			crossmodelsearch.New("").Add[Post]().Through[Post, User]("comments", "body")
		},
		"through a missing column": func() {
			crossmodelsearch.New("").Add[Post]().Through[Post, Comment]("comments", "bdy")
		},
		"full-text through": func() {
			crossmodelsearch.New("").AddFullText[Post]("title").Through[Post, Comment]("comments", "body")
		},
	}
	for name, add := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("it didn't panic")
				}
			}()
			add()
		})
	}
}

type Translation struct {
	ID    int64                      `json:"id"`
	Title db.JSON[map[string]string] `json:"title"`
}

func TestSearchesAJSONPath(t *testing.T) {
	client := newClient(t)
	ctx := client.Context()
	if _, err := db.Exec(ctx, "create table translations (id integer primary key, title text)"); err != nil {
		t.Fatal(err)
	}
	create(t, ctx, Translation{Title: db.NewJSON(map[string]string{"nl": "hallo", "en": "hello"})})

	for terms, want := range map[string]int{"hal": 1, "hel": 0} {
		hits, err := crossmodelsearch.New(terms).Add[Translation]("title->nl").Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) != want {
			t.Errorf("a search for %q found %d translations, want %d", terms, len(hits), want)
		}
	}

	// Raw SQL, for an exact match that ignores case and for relevance, reads
	// the path too.
	hits, err := crossmodelsearch.New("HALLO").Add[Translation]("title->nl").ExactMatch().IgnoreCase().Get(ctx)
	if err != nil || len(hits) != 1 {
		t.Errorf("an exact search that ignores case found %d translations (%v), want 1", len(hits), err)
	}
	hits, err = crossmodelsearch.New("hal").Add[Translation]("title->nl").OrderByRelevance().Get(ctx)
	if err != nil || len(hits) != 1 {
		t.Errorf("a search by relevance found %d translations (%v), want 1", len(hits), err)
	}
	hits, err = crossmodelsearch.New("").Add[Translation]().OrderBy("title->en").Get(ctx)
	if err != nil || len(hits) != 1 {
		t.Errorf("a search ordered by a JSON path found %d translations (%v), want 1", len(hits), err)
	}
}
