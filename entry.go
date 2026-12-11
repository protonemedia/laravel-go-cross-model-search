package crossmodelsearch

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// entry is a model added to a search, without its type.
type entry interface {
	model() reflect.Type
	orderedBy(column string) entry
	withMode(mode db.SearchMode) entry
	// union returns the model's part of the union. A rank below zero means
	// the search doesn't order by model.
	union(p *plan, registration, rank int) (*db.Query, error)
	// load returns the models of keys, by their keys as keyString writes
	// them.
	load(ctx context.Context, keys []any) (map[string]any, error)
}

type modelEntry[M any] struct {
	query    *model.Builder[M]
	columns  []string
	table    string
	key      reflect.StructField
	keyName  string
	order    string
	fullText bool
	mode     db.SearchMode
}

func newEntry[M any](query *model.Builder[M], columns []string, fullText bool) modelEntry[M] {
	t := reflect.TypeFor[M]()
	key, err := model.KeyField(t)
	if err != nil {
		panic("crossmodelsearch: " + err.Error())
	}
	e := modelEntry[M]{
		query:    query,
		columns:  columns,
		table:    tableName[M](),
		key:      key,
		fullText: fullText,
	}
	for _, field := range db.Fields(t) {
		if slices.Equal(field.Index, key.Index) {
			e.keyName = field.Column
		}
		if field.Column == "updated_at" {
			e.order = field.Column
		}
	}
	if e.order == "" {
		e.order = e.keyName
	}

	// Check each column now, so a typo panics where the search adds the
	// model, with the framework's list of the model's columns.
	for _, column := range columns {
		if relation, name, ok := cutRelation(column); ok {
			if fullText {
				panic(fmt.Sprintf("crossmodelsearch: a full-text search can't search through %s's relationships yet, such as %q", t.Name(), column))
			}
			query.WhereRelation(relation, name, "=", "")
		} else {
			query.Select(column)
		}
	}

	return e
}

// cutRelation splits a column such as "posts.user.biography" into its
// relationship path and the related model's column.
func cutRelation(column string) (relation, name string, ok bool) {
	i := strings.LastIndex(column, ".")
	if i < 0 {
		return "", column, false
	}

	return column[:i], column[i+1:], true
}

// tableName returns M's table, as the framework names it.
func tableName[M any]() string {
	var m M
	if named, ok := any(m).(interface{ TableName() string }); ok {
		return named.TableName()
	}
	if named, ok := any(&m).(interface{ TableName() string }); ok {
		return named.TableName()
	}

	return db.TableName(reflect.TypeFor[M]().Name())
}

func (e modelEntry[M]) model() reflect.Type {
	return reflect.TypeFor[M]()
}

func (e modelEntry[M]) orderedBy(column string) entry {
	e.query.Select(column)
	e.order = column

	return e
}

func (e modelEntry[M]) withMode(mode db.SearchMode) entry {
	if !e.fullText {
		panic(fmt.Sprintf("crossmodelsearch: FullTextMode applies to a model added with AddFullText, and %s wasn't", e.model().Name()))
	}
	e.mode = mode

	return e
}

func (e modelEntry[M]) union(p *plan, registration, rank int) (*db.Query, error) {
	query := e.query
	if len(p.terms) > 0 && len(e.columns) > 0 {
		lowered := map[string]string{}
		if p.ignoreCase && p.exact && !e.fullText {
			for _, column := range e.columns {
				if _, _, through := cutRelation(column); through {
					continue
				}
				sql, err := p.column(e.table, column)
				if err != nil {
					return nil, err
				}
				lowered[column] = "lower(" + sql + ") = ?"
			}
		}
		query = query.WhereGroup(func(q *model.Builder[M]) *model.Builder[M] {
			if e.fullText {
				return e.matchFullText(q, p)
			}
			return e.match(q, p, lowered)
		})
	}

	key := p.dialect.Quote(e.table + "." + e.keyName)
	order, err := p.column(e.table, e.order)
	if err != nil {
		return nil, err
	}
	if p.dialect == db.Postgres {
		// PostgreSQL combines the rows of a union only when each column has
		// one type, so it reads the key and order columns as text.
		key = "cast(" + key + " as text)"
		order = "cast(" + order + " as text)"
	}

	q := query.Select(e.keyName).Reselect().
		SelectRaw(strconv.Itoa(registration) + " as __registration").
		SelectRaw(key + " as __key").
		SelectRaw(order + " as __order").
		Reorder()
	// Every part of the union selects the same columns, so a search that
	// doesn't order by model or by relevance selects a zero for them.
	q = q.SelectRaw(strconv.Itoa(max(rank, 0)) + " as __rank")
	relevance, args := "0", []any(nil)
	if p.relevance {
		var err error
		if relevance, args, err = e.relevance(p); err != nil {
			return nil, err
		}
	}
	q = q.SelectRaw(relevance+" as __relevance", args...)

	return q, nil
}

// match keeps the models with a term in any of the columns. lowered holds
// the condition of each own column for an exact match that ignores case.
func (e modelEntry[M]) match(q *model.Builder[M], p *plan, lowered map[string]string) *model.Builder[M] {
	for _, column := range e.columns {
		relation, name, through := cutRelation(column)
		for i, pattern := range p.patterns {
			switch {
			case through:
				q = q.OrWhereRelation(relation, name, p.operator, p.relationPatterns[i])
			case p.ignoreCase && p.exact:
				q = q.OrWhereRaw(lowered[column], pattern)
			case p.ignoreCase:
				q = q.OrWhereLike(column, pattern, false)
			default:
				q = q.OrWhere(column, p.operator, pattern)
			}
		}
	}

	return q
}

// matchFullText keeps the models that the database's full-text search
// finds in the columns.
func (e modelEntry[M]) matchFullText(q *model.Builder[M], p *plan) *model.Builder[M] {
	if p.dialect != db.SQLite {
		columns := make([]string, len(e.columns))
		for i, column := range e.columns {
			columns[i] = e.table + "." + column
		}

		return q.WhereFullText(db.FullText{Columns: columns, Terms: p.raw, Mode: e.mode})
	}

	// SQLite has no full-text search, so each word must appear in one of the
	// columns, and each word with a - in front must appear in none.
	required, excluded := fullTextTerms(p.raw)
	for _, term := range required {
		q = q.WhereGroup(func(q *model.Builder[M]) *model.Builder[M] {
			for _, column := range e.columns {
				q = q.OrWhere(column, "like", "%"+term+"%")
			}
			return q
		})
	}
	for _, term := range excluded {
		for _, column := range e.columns {
			q = q.Where(column, "not like", "%"+term+"%")
		}
	}

	return q
}

// relevance returns the number of times the terms appear in the columns,
// ignoring case, summed. Each count is length(lower(column)) -
// length(replace(lower(column), term, erm)): the replacement drops one
// character for each time the term appears.
func (e modelEntry[M]) relevance(p *plan) (string, []any, error) {
	length := "char_length"
	if p.dialect == db.SQLite {
		length = "length"
	}
	var counts []string
	var args []any
	for _, column := range e.columns {
		if _, _, through := cutRelation(column); through {
			return "", nil, ErrOrderByRelevance
		}
		quoted, err := p.column(e.table, column)
		if err != nil {
			return "", nil, err
		}
		for _, term := range p.terms {
			term = strings.ToLower(term)
			counts = append(counts, fmt.Sprintf("coalesce(%[1]s(lower(%[2]s)) - %[1]s(replace(lower(%[2]s), ?, ?)), 0)", length, quoted))
			args = append(args, term, string([]rune(term)[1:]))
		}
	}
	if len(counts) == 0 {
		return "0", nil, nil
	}

	return strings.Join(counts, " + "), args, nil
}

func (e modelEntry[M]) load(ctx context.Context, keys []any) (map[string]any, error) {
	converted := make([]any, len(keys))
	for i, key := range keys {
		converted[i] = convertKey(key, e.key.Type)
	}
	models, err := e.query.WhereIn(e.keyName, converted).Get(ctx)
	if err != nil {
		return nil, err
	}
	found := make(map[string]any, len(models))
	for _, m := range models {
		found[keyString(reflect.ValueOf(m).FieldByIndex(e.key.Index).Interface())] = m
	}

	return found, nil
}

// convertKey converts a key that the union read, which is text on
// PostgreSQL, to the type of the model's key.
func convertKey(key any, t reflect.Type) any {
	text, isText := key.(string)
	if b, ok := key.([]byte); ok {
		text, isText = string(b), true
	}
	if !isText {
		return key
	}
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			return n
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if n, err := strconv.ParseUint(text, 10, 64); err == nil {
			return n
		}
	}

	return text
}

// keyString writes a key as text, so a key that the union read matches the
// key of the model that loads.
func keyString(key any) string {
	if b, ok := key.([]byte); ok {
		return string(b)
	}

	return fmt.Sprint(key)
}
