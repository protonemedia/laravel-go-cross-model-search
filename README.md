# Cross Model Search for Laravel Go

> [!WARNING]
> This package is in beta, like Laravel Go itself. Releases before 1.0 may include breaking changes to its API.

Cross Model Search lets you search through multiple models at once. It supports sorting, pagination, scoped queries, eager loading, and searching through single or multiple columns, and it returns the results of every model as one list.

Using Laravel PHP? Use [Laravel Cross Eloquent Search](https://github.com/protonemedia/laravel-cross-eloquent-search) instead.

## Installation

The module is in beta, so the command names its version:

```bash
go get github.com/protonemedia/laravel-go-cross-model-search@v0.1.0-beta.1
go mod tidy
```

The module requires Go 1.27 or higher and Laravel Go 0.4 or 0.5, with MySQL 8.0+, PostgreSQL 12+, or SQLite 3. It needs no registration.

## Documentation

**Read the documentation at [protone.media/open-source-docs/laravel-cross-model-search](https://protone.media/open-source-docs/laravel-cross-model-search/introduction).** It covers installation, searching, sorting, pagination, relationships, and full-text search, with each example for Laravel PHP, Laravel Rust, and Laravel Go.

## License

The MIT License (MIT). Please see [License File](LICENSE.md) for more information.
