# Changelog

All notable changes to `laravel-go-cross-model-search` will be documented in this file.

## [Unreleased](https://github.com/protonemedia/laravel-go-cross-model-search/compare/v0.1.0-beta.3...main)

## 0.1.0-beta.3 - 2026-12-27

- Support Laravel Go 0.6 and 0.7. The module still requires Laravel Go 0.4, and its API is unchanged.

## 0.1.0-beta.2 - 2026-12-22

- Support Laravel Go 0.4 and 0.5. Laravel Go 0.4 renamed the `WhereHas` and `OrWhereHas` methods that `Through` uses, so the module now requires Laravel Go 0.4. Applications on Laravel Go 0.3 should stay on 0.1.0-beta.1.

## 0.1.0-beta.1 - 2026-12-12

The first beta of Cross Model Search for Laravel Go. Releases before 1.0 may include breaking changes to its API.

- Add `crossmodelsearch.New` to start a search, and `Add` and `AddQuery` to search through a model's columns, its JSON paths, and its (nested) relationships, such as `"comments.body"`.
- Add `AddFullText`, `AddFullTextQuery`, and `FullTextMode` for the database's full-text search on MySQL and PostgreSQL, with a `LIKE` fallback on SQLite.
- Add `OrderBy`, `OrderByAsc`, `OrderByDesc`, `OrderByRelevance`, and `OrderByModel` to sort the combined results in the database.
- Add `BeginWithWildcard`, `EndWithWildcard`, `ExactMatch`, `IgnoreCase`, `DontParseTerm`, and `When`.
- Add `Get`, `Paginate`, `SimplePaginate`, `Count`, and `ToSQL` to run or inspect a search.
- Add `ParseTerms`, `ErrNoModels`, `ErrOrderByRelevance`, and `MissingModelError`.
- Add `Through` to search the columns of a relationship to a known model, which `IgnoreCase` lowers on every database.
- Match `%`, `_`, and `\` in search terms as typed, by escaping them with a backslash.
- Fix JSON path columns, such as `"title->en"`, in an exact match that ignores case, in relevance ordering, and as the order column. They failed with 'no such column', because the column was quoted as one name.
- Search relationship columns with the term as given when ignoring case. The lowered term missed values with capitals on PostgreSQL, because a relationship's column can't be lowered yet.
- Document that an exact match splits the search term into keywords, and that `IgnoreCase` leaves relationship columns as they are.
