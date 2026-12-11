package crossmodelsearch

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
)

// A Search looks through several models at once and returns one list of
// mixed models, ordered and optionally paginated.
//
// Start it with [New], add each model with the columns to search through, and
// run it with [Search.Get], [Search.Paginate], [Search.SimplePaginate], or
// [Search.Count]. Like a query, each method returns a new Search and leaves
// the one you called it on unchanged, so you may store a search and run it
// more than once.
type Search struct {
	terms             string
	entries           []entry
	direction         direction
	modelOrder        []reflect.Type
	beginWithWildcard bool
	endWithWildcard   bool
	exact             bool
	ignoreCase        bool
	parse             bool
}

type direction int

const (
	ascending direction = iota
	descending
	relevance
)

// New starts a search for terms. Empty terms match every model the search
// adds.
func New(terms string) *Search {
	return &Search{terms: terms, endWithWildcard: true, parse: true}
}

func (s *Search) clone() *Search {
	c := *s
	c.entries = slices.Clone(s.entries)

	return &c
}

// Add searches every model M, matching the terms in columns. A column may be
// one of M's own columns, such as "title", or a column of a relationship,
// such as "comments.body" or "posts.user.biography". Without columns, the
// search returns every model M.
//
// The results are ordered by M's updated_at column, or by its key when M has
// no updated_at column. Call [Search.OrderBy] right after Add to use another
// column. Add panics when M has no such column or relationship, as model
// queries do.
func (s *Search) Add[M any](columns ...string) *Search {
	return s.AddQuery(model.Query[M](), columns...)
}

// AddQuery searches the models that query returns, matching the terms in
// columns as [Search.Add] does. The query may filter the models and eager
// load their relationships, such as
// model.Query[models.Post]().Scope(models.Published).With("comments").
func (s *Search) AddQuery[M any](query *model.Builder[M], columns ...string) *Search {
	return s.adding(newEntry(query, columns, false))
}

// Through searches columns of the models R that relation holds, for the
// model M added last, such as Through[models.Post, models.Comment]("comments",
// "body"). A column through a relationship given to [Search.Add], such as
// "comments.body", does the same, but Through knows the related model, so
// [Search.IgnoreCase] lowers its columns on every database. relation may be a
// nested path, such as "posts.user", with R the last model. Through panics
// when the model added last isn't M, when M has no such relationship to R,
// or when R has no such column.
func (s *Search) Through[M, R any](relation string, columns ...string) *Search {
	c := s.clone()
	last := c.last("Through")
	e, ok := c.entries[last].(modelEntry[M])
	if !ok {
		panic(fmt.Sprintf("crossmodelsearch: Through[%s, ...] applies to the model added last, which is %s", reflect.TypeFor[M]().Name(), c.entries[last].model().Name()))
	}
	c.entries[last] = through[M, R](e, relation, columns)

	return c
}

// AddFullText searches every model M with the database's full-text search on
// columns, which need one full-text index together. On SQLite, which has no
// full-text search, each word must appear in one of the columns, and a word
// with a - in front must appear in none. Call [Search.FullTextMode] right
// after AddFullText to choose how the database reads the terms.
func (s *Search) AddFullText[M any](columns ...string) *Search {
	return s.AddFullTextQuery(model.Query[M](), columns...)
}

// AddFullTextQuery searches the models that query returns with the
// database's full-text search, as [Search.AddFullText] does.
func (s *Search) AddFullTextQuery[M any](query *model.Builder[M], columns ...string) *Search {
	return s.adding(newEntry(query, columns, true))
}

func (s *Search) adding(e entry) *Search {
	c := s.clone()
	c.entries = append(c.entries, e)

	return c
}

// OrderBy orders the model added last by column instead of its updated_at
// column or key. The search compares the order columns of all models with
// each other, so give them comparable types, such as each model's
// publication date. OrderBy panics when no model was added yet or the model
// has no such column.
func (s *Search) OrderBy(column string) *Search {
	c := s.clone()
	last := c.last("OrderBy")
	c.entries[last] = c.entries[last].orderedBy(column)

	return c
}

// FullTextMode sets how the database reads the terms for the model added
// last with [Search.AddFullText], such as db.Boolean on MySQL or
// db.WebSearch on PostgreSQL. SQLite ignores it. FullTextMode panics when the
// model added last isn't a full-text model.
func (s *Search) FullTextMode(mode db.SearchMode) *Search {
	c := s.clone()
	last := c.last("FullTextMode")
	c.entries[last] = c.entries[last].withMode(mode)

	return c
}

func (s *Search) last(method string) int {
	if len(s.entries) == 0 {
		panic("crossmodelsearch: " + method + " applies to the model added last, so add a model first")
	}

	return len(s.entries) - 1
}

// OrderByAsc orders the results from the lowest value of each model's order
// column to the highest. This is the default.
func (s *Search) OrderByAsc() *Search {
	c := s.clone()
	c.direction = ascending

	return c
}

// OrderByDesc orders the results from the highest value of each model's
// order column to the lowest.
func (s *Search) OrderByDesc() *Search {
	c := s.clone()
	c.direction = descending

	return c
}

// OrderByRelevance orders the results by how often the terms appear in each
// model's columns, most often first. A search that orders by relevance can't
// search through relationships, and fails with [ErrOrderByRelevance]. A
// search without terms orders by the order column, lowest first.
func (s *Search) OrderByRelevance() *Search {
	c := s.clone()
	c.direction = relevance

	return c
}

// OrderByModel orders the results by model first, in the order of models,
// which are zero values such as models.Post{}. Models that it leaves out come
// last. Within a model, the other ordering applies.
func (s *Search) OrderByModel(models ...any) *Search {
	c := s.clone()
	c.modelOrder = make([]reflect.Type, len(models))
	for i, m := range models {
		t := reflect.TypeOf(m)
		for t != nil && t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		c.modelOrder[i] = t
	}

	return c
}

// DontParseTerm searches for the whole search as one term, instead of
// splitting it into words. Searching for a phrase in double quotes does the
// same for that phrase.
func (s *Search) DontParseTerm() *Search {
	c := s.clone()
	c.parse = false

	return c
}

// IgnoreCase lowercases each term and compares it with the lowercased
// column. Without it, case matters as it does for the database's like
// operator: it's ignored on MySQL and SQLite with their default collations,
// and compared on PostgreSQL.
//
// Columns of relationships, such as "comments.body", keep the term's case,
// because Laravel Go can't lower a relationship's column yet. On PostgreSQL,
// case matters there even with IgnoreCase.
func (s *Search) IgnoreCase(enabled ...bool) *Search {
	c := s.clone()
	c.ignoreCase = on(enabled)

	return c
}

// BeginWithWildcard puts a wildcard before each term, so it matches anywhere
// in a value rather than only at its start.
func (s *Search) BeginWithWildcard(enabled ...bool) *Search {
	c := s.clone()
	c.beginWithWildcard = on(enabled)

	return c
}

// EndWithWildcard puts a wildcard after each term, which is the default.
// EndWithWildcard(false) leaves it out, so a term no longer matches just the
// start of a value.
func (s *Search) EndWithWildcard(enabled ...bool) *Search {
	c := s.clone()
	c.endWithWildcard = on(enabled)

	return c
}

// ExactMatch matches values that equal a term, with = instead of like, so
// "foo" doesn't match "foobar".
func (s *Search) ExactMatch() *Search {
	c := s.clone()
	c.exact = true
	c.beginWithWildcard = false
	c.endWithWildcard = false

	return c
}

// When applies fn to the search when condition is true, such as adding a
// model only for some users.
func (s *Search) When(condition bool, fn func(*Search) *Search) *Search {
	if !condition {
		return s
	}

	return fn(s)
}

func on(enabled []bool) bool {
	return len(enabled) == 0 || enabled[0]
}

// Get runs the search and returns every result in order. Each result is a
// model, such as a models.Post or a models.Video, so a type switch handles
// each kind.
func (s *Search) Get(ctx context.Context) ([]any, error) {
	q, err := s.compile(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.Get[row](ctx)
	if err != nil {
		return nil, err
	}

	return s.hydrate(ctx, rows)
}

// Paginate runs the search and returns one page of the results, with a
// paginator that knows the total number of results. Pass the page that
// r.Page reads from the request, such as r.Page(15), or r.PageNamed for
// another query parameter.
func (s *Search) Paginate(ctx context.Context, page pagination.Page) (*pagination.Paginator[any], error) {
	q, err := s.compile(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.Paginate[row](ctx, page)
	if err != nil {
		return nil, err
	}
	hits, err := s.hydrate(ctx, rows.Items())
	if err != nil {
		return nil, err
	}

	next := 0

	return rows.Map(func(row) any {
		next++
		return hits[next-1]
	}), nil
}

// SimplePaginate runs the search and returns one page of the results, as
// [Search.Paginate] does, with a paginator that only knows whether another
// page follows, which saves counting every result.
func (s *Search) SimplePaginate(ctx context.Context, page pagination.Page) (*pagination.SimplePaginator[any], error) {
	q, err := s.compile(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.SimplePaginate[row](ctx, page)
	if err != nil {
		return nil, err
	}
	hits, err := s.hydrate(ctx, rows.Items())
	if err != nil {
		return nil, err
	}
	next := 0

	return rows.Map(func(row) any {
		next++
		return hits[next-1]
	}), nil
}

// Count returns the number of results, without loading them.
func (s *Search) Count(ctx context.Context) (int, error) {
	q, err := s.compile(ctx)
	if err != nil {
		return 0, err
	}

	return q.Count(ctx)
}

// ToSQL returns the SQL of the query that finds the results, and its bound
// arguments, for the connection carried by ctx, without running it. It leaves
// out the queries that load the models.
func (s *Search) ToSQL(ctx context.Context) (string, []any, error) {
	q, err := s.compile(ctx)
	if err != nil {
		return "", nil, err
	}

	return q.ToSQL(ctx)
}

// row is a row of the union: which added model it is and its key.
type row struct {
	Registration int64 `db:"__registration"`
	Key          any   `db:"__key"`
	Order        any   `db:"__order"`
	Rank         any   `db:"__rank"`
	Relevance    any   `db:"__relevance"`
}

// plan is what every model's part of the union needs to know about the
// search.
type plan struct {
	ctx     context.Context
	dialect db.Dialect
	// raw is the search as given, which a full-text search reads itself.
	raw string
	// terms are the parsed terms, lowercased when the search ignores case.
	terms []string
	// patterns are the terms with their wildcards.
	patterns []string
	// relationPatterns are the patterns in their original case, for
	// relationship columns: a relationship's condition can't lower its
	// column, so a lowered term would miss values with capitals.
	relationPatterns []string
	operator         string
	ignoreCase       bool
	exact            bool
	relevance        bool
	ranked           bool
}

func (s *Search) plan(ctx context.Context) *plan {
	var terms []string
	switch {
	case s.parse:
		terms = ParseTerms(s.terms)
	case s.terms != "":
		terms = []string{s.terms}
	}
	p := &plan{
		ctx:        ctx,
		dialect:    db.From(ctx).Dialect(),
		raw:        s.terms,
		operator:   "like",
		ignoreCase: s.ignoreCase,
		exact:      s.exact,
		ranked:     s.modelOrder != nil,
	}
	if s.exact {
		p.operator = "="
	}
	wildcards := func(term string) string {
		if s.exact {
			return term
		}
		// The terms' own %, _, and \ match themselves.
		term = likeEscaper.Replace(term)
		if s.beginWithWildcard {
			term = "%" + term
		}
		if s.endWithWildcard {
			term += "%"
		}
		return term
	}
	for _, term := range terms {
		p.relationPatterns = append(p.relationPatterns, wildcards(term))
		if s.ignoreCase {
			term = strings.ToLower(term)
		}
		p.terms = append(p.terms, term)
		p.patterns = append(p.patterns, wildcards(term))
	}
	p.relevance = s.direction == relevance && len(p.terms) > 0

	return p
}

// column returns the SQL of a model's own column, for the raw SQL of a
// search. A JSON path, such as title->nl, is compiled by the connection's
// query grammar, because quoting it as a name would look for a column named
// "title->nl".
func (p *plan) column(table, column string) (string, error) {
	name := table + "." + column
	if !strings.Contains(column, "->") {
		return p.dialect.Quote(name), nil
	}
	sql, _, err := db.Table(table).Select(name).ToSQL(p.ctx)
	if err != nil {
		return "", err
	}
	prefix, suffix := "select ", " from "+p.dialect.Quote(table)
	if !strings.HasPrefix(sql, prefix) || !strings.HasSuffix(sql, suffix) {
		return "", fmt.Errorf("crossmodelsearch: the column %s compiles to unexpected SQL: %s", name, sql)
	}

	return sql[len(prefix) : len(sql)-len(suffix)], nil
}

// compile builds the union of each model's query, wrapped in a query that
// orders the combined rows.
func (s *Search) compile(ctx context.Context) (*db.Query, error) {
	if len(s.entries) == 0 {
		return nil, ErrNoModels
	}
	p := s.plan(ctx)

	var union *db.Query
	for registration, e := range s.entries {
		rank := -1
		if p.ranked {
			rank = slices.Index(s.modelOrder, e.model())
			if rank < 0 {
				rank = len(s.modelOrder)
			}
		}
		q, err := e.union(p, registration, rank)
		if err != nil {
			return nil, err
		}
		if union == nil {
			union = q
		} else {
			union = union.UnionAll(q)
		}
	}

	ordered := db.TableSub(union, "laravel_cross_model_search")
	dir := db.Asc
	if s.direction == descending {
		dir = db.Desc
	}
	if p.ranked {
		ordered = ordered.OrderByDirection("__rank", dir)
	}
	if p.relevance {
		ordered = ordered.OrderByDesc("__relevance")
	}

	// Rows that tie keep the order in which the models were added, and then
	// their keys, so that a page holds the same rows each time.
	return ordered.
		OrderByDirection("__order", dir).
		OrderBy("__registration").
		OrderBy("__key"), nil
}

// hydrate loads the model of each row, in the rows' order.
func (s *Search) hydrate(ctx context.Context, rows []row) ([]any, error) {
	positions := map[int][]int{}
	for i, r := range rows {
		registration := int(r.Registration)
		if registration < 0 || registration >= len(s.entries) {
			return nil, fmt.Errorf("crossmodelsearch: a row names model number %d, which the search didn't add", registration)
		}
		positions[registration] = append(positions[registration], i)
	}

	hits := make([]any, len(rows))
	for registration, e := range s.entries {
		found := positions[registration]
		if len(found) == 0 {
			continue
		}
		keys := make([]any, len(found))
		for i, position := range found {
			keys[i] = rows[position].Key
		}
		models, err := e.load(ctx, keys)
		if err != nil {
			return nil, err
		}
		for i, position := range found {
			m, ok := models[keyString(keys[i])]
			if !ok {
				return nil, &MissingModelError{Model: e.model().Name(), Key: keyString(keys[i])}
			}
			hits[position] = m
		}
	}

	return hits, nil
}
