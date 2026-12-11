package app

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createTables(ctx context.Context) error {
	tables := []struct {
		name   string
		create func(table *schema.Blueprint)
	}{
		{"users", func(table *schema.Blueprint) {
			table.ID()
			table.String("name")
		}},
		{"posts", func(table *schema.Blueprint) {
			table.ID()
			table.ForeignID("user_id").Constrained()
			table.String("title")
			table.Text("body")
			table.Timestamp("published_at").Nullable()
			table.SoftDeletes()
			table.Timestamps()
		}},
		{"comments", func(table *schema.Blueprint) {
			table.ID()
			table.ForeignID("post_id").Constrained()
			table.Text("body")
			table.Timestamps()
		}},
		{"videos", func(table *schema.Blueprint) {
			table.UUID("id").Primary()
			table.String("title")
			table.String("subtitle").Nullable()
			table.Text("description")
			table.BigInteger("views")
			table.Timestamp("released_at")
			table.Timestamps()
			if db.From(ctx).Dialect() != db.SQLite {
				table.FullText("description")
			}
		}},
		{"pages", func(table *schema.Blueprint) {
			table.ID()
			table.JSON("title")
		}},
	}
	for _, t := range tables {
		if err := schema.Create(ctx, t.name, t.create); err != nil {
			return err
		}
	}

	return nil
}
