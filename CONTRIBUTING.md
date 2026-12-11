# Contributing

Contributions are **welcome** and will be fully **credited**.

Please read and understand the contribution guide before creating an issue or pull request.

## Etiquette

This project is open source, and as such, the maintainers give their free time to build and maintain the source code
held within. They make the code freely available in the hope that it will be of use to other developers. It would be
extremely unfair for them to suffer abuse or anger for their hard work.

Please be considerate towards maintainers when raising issues or presenting pull requests. Let's show the
world that developers are civilized and selfless people.

It's the duty of the maintainer to ensure that all submissions to the project are of sufficient
quality to benefit the project. Many developers have different skillsets, strengths, and weaknesses. Respect the maintainer's decision, and do not be upset or abusive if your submission is not used.

## Viability

Before requesting or submitting a new feature, consider whether it might be useful to others. Open
source projects are used by many developers, who may have entirely different needs to your own. Think about
whether or not your feature is likely to be used by other users of the project.

## Procedure

Before filing an issue:

- Attempt to replicate the problem, to ensure that it wasn't a coincidental incident.
- Check to make sure your feature suggestion isn't already present within the project.
- Check the pull requests tab to ensure that the bug doesn't have a fix in progress.
- Check the pull requests tab to ensure that the feature isn't already in progress.

Before submitting a pull request:

- Check the codebase to ensure that your feature doesn't already exist.
- Check the pull requests to ensure that another person hasn't already submitted the feature or fix.

## Requirements

The CI workflow runs the following checks. Run them locally before you open a pull request. The tests use in-memory SQLite and need no database server.

```sh
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
go test -race ./...
(cd examples/docs && go test ./...)
go -C scripts/check-module-archive run .
pnpm install --frozen-lockfile && pnpm docs:build
```

- **Add tests!** - Your patch won't be accepted if it doesn't have tests. Check that a new test can fail: break the behavior it covers, run `go test ./...`, and see it go red before you revert. `scripts/mutations.json` lists such breaks for the existing tests.

- **Document every exported identifier** - Every exported function, method, type, and variable has a doc comment.

- **Keep the guide's examples compiling** - The module in `examples/docs` compiles every `go [Laravel Go]` example in `docs/` against the models in `examples/docs/models`, and checks that each is formatted with gofmt. A line that starts with `# ` compiles with the example but is hidden on the docs site, so use it to define values the example needs instead of leaving the example uncompiled.

- **Document any change in behaviour** - Make sure the `README.md`, the pages in `docs/` and the `CHANGELOG.md` are kept up-to-date.

- **Consider our release cycle** - We try to follow [SemVer v2.0.0](https://semver.org/). Randomly breaking public APIs is not an option. The module supports every `go.laravel.com` release from the one its `go.mod` requires, and CI tests that release and the newest one.
