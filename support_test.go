package crossmodelsearch_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
)

// The models and tables of the Laravel PHP package's tests (tests/*.php and
// create_tables.php), on an in-memory SQLite database.

type Post struct {
	ID          int64      `json:"id"`
	VideoID     *int64     `json:"video_id"`
	UserID      *int64     `json:"user_id"`
	Title       string     `json:"title"`
	Body        *string    `json:"body"`
	PublishedAt *time.Time `json:"published_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	Comments []Comment `json:"comments,omitzero" model:"has_many"`
	User     *User     `json:"user,omitzero" model:"belongs_to"`
}

type Comment struct {
	ID          int64      `json:"id"`
	PostID      int64      `json:"post_id"`
	Body        string     `json:"body"`
	PublishedAt *time.Time `json:"published_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type User struct {
	ID        int64   `json:"id"`
	Biography *string `json:"biography"`
}

type Video struct {
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Subtitle    *string    `json:"subtitle"`
	PublishedAt *time.Time `json:"published_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	Posts []Post `json:"posts,omitzero" model:"has_many"`
}

type Blog struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Subtitle  *string   `json:"subtitle"`
	Body      *string   `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Tag has no timestamps, so a search orders it by its key.
type Tag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func createTables(ctx context.Context) error {
	tables := map[string]func(table *schema.Blueprint){
		"users": func(table *schema.Blueprint) {
			table.ID()
			table.Text("biography").Nullable()
		},
		"videos": func(table *schema.Blueprint) {
			table.ID()
			table.String("title")
			table.String("subtitle").Nullable()
			table.Timestamp("published_at").Nullable()
			table.Timestamps()
		},
		"posts": func(table *schema.Blueprint) {
			table.ID()
			table.BigInteger("video_id").Nullable()
			table.BigInteger("user_id").Nullable()
			table.String("title")
			table.Text("body").Nullable()
			table.Timestamp("published_at").Nullable()
			table.Timestamps()
		},
		"comments": func(table *schema.Blueprint) {
			table.ID()
			table.BigInteger("post_id")
			table.String("body")
			table.Timestamp("published_at").Nullable()
			table.Timestamps()
		},
		"blogs": func(table *schema.Blueprint) {
			table.ID()
			table.String("title")
			table.String("subtitle").Nullable()
			table.Text("body").Nullable()
			table.Timestamps()
		},
		"tags": func(table *schema.Blueprint) {
			table.ID()
			table.String("name")
		},
	}
	for _, name := range []string{"users", "videos", "posts", "comments", "blogs", "tags"} {
		if err := schema.Create(ctx, name, tables[name]); err != nil {
			return err
		}
	}

	return nil
}

func options() laravel.Options {
	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{{Name: "2026_12_01_000000_create_tables", Run: createTables}},
	}
}

// newClient builds an application with a migrated in-memory database.
func newClient(t *testing.T, with ...laraveltest.Option) *laraveltest.Client {
	return laraveltest.New(t, options(), append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_KEY":           crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL":      "sqlite::memory:",
			"OTEL_SDK_DISABLED": "true",
		}),
		laraveltest.RefreshDatabase,
	}, with...)...)
}

// at returns a time on Dec 1 2026, the given number of minutes after noon.
func at(minutes int) time.Time {
	return time.Date(2026, 12, 1, 12, minutes, 0, 0, time.UTC)
}

func create[M any](t *testing.T, ctx context.Context, m M) M {
	t.Helper()
	if err := model.Create(ctx, &m); err != nil {
		t.Fatal(err)
	}

	return m
}

// label returns a result's type and key, such as Post1, as the Laravel PHP
// tests' class_basename($model).$model->getKey().
func label(hit any) string {
	switch hit := hit.(type) {
	case Post:
		return fmt.Sprint("Post", hit.ID)
	case Video:
		return fmt.Sprint("Video", hit.ID)
	case Comment:
		return fmt.Sprint("Comment", hit.ID)
	case Blog:
		return fmt.Sprint("Blog", hit.ID)
	case Tag:
		return fmt.Sprint("Tag", hit.ID)
	}

	return fmt.Sprintf("%T", hit)
}

func labels(hits []any) []string {
	out := make([]string, len(hits))
	for i, hit := range hits {
		out[i] = label(hit)
	}

	return out
}

func ptr[T any](v T) *T {
	return &v
}
