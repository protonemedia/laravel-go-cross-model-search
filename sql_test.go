package crossmodelsearch_test

import (
	"context"
	"strings"
	"testing"

	crossmodelsearch "github.com/protonemedia/laravel-go-cross-model-search"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
)

// compile returns the SQL that search compiles for a database at url, which
// it never connects to.
func compile(t *testing.T, url string, search *crossmodelsearch.Search) (string, []any) {
	t.Helper()
	conn, err := db.Open(db.Config{URL: url}, postgres.Driver, mysql.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })

	sql, args, err := search.ToSQL(conn.Context(context.Background()))
	if err != nil {
		t.Fatal(err)
	}

	return sql, args
}

func assertContains(t *testing.T, sql string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(sql, part) {
			t.Errorf("the SQL doesn't contain %s:\n%s", part, sql)
		}
	}
}

func TestPostgreSQLReadsTheKeyAndOrderColumnsAsText(t *testing.T) {
	sql, args := compile(t, "postgres://postgres@127.0.0.1/search", crossmodelsearch.New("foo").
		Add[Post]("title").
		Add[Video]("title").OrderBy("published_at"))

	assertContains(t, sql,
		`cast("posts"."id" as text) as __key`,
		`cast("posts"."updated_at" as text) as __order`,
		`cast("videos"."published_at" as text) as __order`,
		" union all ",
		`order by "__order" asc, "__registration" asc, "__key" asc`,
	)
	if len(args) != 4 || args[0] != "foo%" || args[1] != `\` || args[2] != "foo%" {
		t.Errorf("the arguments are %v, want the pattern and the escape character for each model", args)
	}
}

func TestMySQLCountsRelevanceWithCharLength(t *testing.T) {
	sql, args := compile(t, "mysql://root@127.0.0.1/search", crossmodelsearch.New("Apple iPad").
		Add[Post]("title").
		OrderByRelevance())

	assertContains(t, sql,
		"coalesce(char_length(lower(`posts`.`title`)) - char_length(replace(lower(`posts`.`title`), ?, ?)), 0)",
		"`posts`.`id` as __key",
		"order by `__relevance` desc, `__order` asc",
	)
	want := []any{"apple", "pple", "ipad", "pad", "Apple%", `\`, "iPad%", `\`}
	if len(args) != len(want) {
		t.Fatalf("the arguments are %v, want %v", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Errorf("the arguments are %v, want %v", args, want)
		}
	}
}

func TestFullTextSearchesWithTheDatabasesOwnSearch(t *testing.T) {
	search := crossmodelsearch.New("framework -css").AddFullText[Blog]("title", "body")

	sql, _ := compile(t, "mysql://root@127.0.0.1/search", search.FullTextMode(db.Boolean))
	assertContains(t, sql, "match (`blogs`.`title`, `blogs`.`body`) against (? in boolean mode)")

	sql, _ = compile(t, "postgres://postgres@127.0.0.1/search", search.FullTextMode(db.WebSearch))
	assertContains(t, sql, `websearch_to_tsquery('english', $1)`)
}

func TestIgnoringCaseLowersTheColumn(t *testing.T) {
	sql, args := compile(t, "postgres://postgres@127.0.0.1/search", crossmodelsearch.New("Laravel").
		Add[Post]("title").
		ExactMatch().
		IgnoreCase())

	assertContains(t, sql, `lower("posts"."title") = $1`)
	if len(args) != 1 || args[0] != "laravel" {
		t.Errorf("the arguments are %v, want the lowercased term", args)
	}
}

func TestJSONPathsCompileInRawSQL(t *testing.T) {
	search := crossmodelsearch.New("Hallo").
		Add[Translation]("title->nl").
		ExactMatch().
		IgnoreCase()

	sql, _ := compile(t, "postgres://postgres@127.0.0.1/search", search)
	assertContains(t, sql, `lower("translations"."title"->>'nl') = $1`)

	sql, _ = compile(t, "mysql://root@127.0.0.1/search", search.ExactMatch().IgnoreCase(false).OrderByRelevance())
	assertContains(t, sql, "coalesce(char_length(lower((case when json_type(json_extract(`translations`.`title`, '$.\"nl\"'))")
}

func TestIgnoringCaseKeepsTheTermsCaseForRelationships(t *testing.T) {
	sql, args := compile(t, "postgres://postgres@127.0.0.1/search", crossmodelsearch.New("Great").
		Add[Post]("title", "comments.body").
		IgnoreCase())

	assertContains(t, sql, `"posts"."title"::text ilike $1 escape $2`, `"comments"."body" like $3 escape $4`)
	if len(args) != 4 || args[0] != "great%" || args[2] != "Great%" {
		t.Errorf("the arguments are %v, want the lowered term for the title and the term as given for the comments", args)
	}
}

func TestThroughLowersTheRelatedColumn(t *testing.T) {
	search := crossmodelsearch.New("Great_").
		Add[Post]().Through[Post, Comment]("comments", "body").
		IgnoreCase()

	sql, args := compile(t, "postgres://postgres@127.0.0.1/search", search)
	assertContains(t, sql, `"comments"."body"::text ilike $1 escape $2`)
	if len(args) != 2 || args[0] != `great\_%` {
		t.Errorf("the arguments are %v, want the lowered, escaped pattern", args)
	}

	sql, _ = compile(t, "mysql://root@127.0.0.1/search", search.ExactMatch())
	assertContains(t, sql, "lower(`comments`.`body`) = ?")
}
