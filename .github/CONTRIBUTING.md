# Contributing

All code in this repository should be neat and tidy.

More important than being beautiful is being functional. DockSTARTer2 is written in [Go](https://go.dev/).

We use [GitHub Actions](https://github.com/GhostWriters/DockSTARTer2/actions) to run [checks](https://github.com/GhostWriters/DockSTARTer2/tree/main/.github/workflows) on the code in the repository. Code must pass checks run by GitHub Actions in order to merge to the `main` branch of the repository.

Try not to [code like a cowboy](https://en.wikipedia.org/wiki/Cowboy_coding).

## Setting up your Dev Environment

1. Install [Go](https://go.dev/dl/), at least the version named in `go.mod`.
1. Fork this repository and clone it onto your system. In later steps we'll refer to the location of your clone as `/path/to/your/ds2-repo`.
1. Build DockSTARTer2 from the repository root:

   ```shell
   cd /path/to/your/ds2-repo
   go build -o ds2 .
   ```

1. Run your build with `./ds2` to open the menus, or with any command line switch, such as `./ds2 -c`.

## Checks

Run these before opening a pull request. GitHub Actions runs the same checks:

- `go test ./...` runs the tests
- `gofmt -l .` lists files that need formatting; `gofmt -w <file>` formats them
- `go vet ./...` reports suspicious code
- [golangci-lint](https://golangci-lint.run/) checks the code against `.golangci.yml` (recommended to be installed locally)

Markdown, YAML and other files are also checked:

- Markdown with [markdownlint](https://github.com/DavidAnson/markdownlint), using `.markdownlint.yml`
- YAML with [yamllint](https://github.com/adrienverge/yamllint), using `.yamllint.yml`
- Indentation and line endings with [editorconfig-checker](https://github.com/editorconfig-checker/editorconfig-checker), using `.editorconfig`

## Adding an App

App templates live in the [DockSTARTer-Templates](https://github.com/GhostWriters/DockSTARTer-Templates) repository. See its [contributing guide](https://github.com/GhostWriters/DockSTARTer-Templates/blob/main/.github/CONTRIBUTING.md) for how to draft, test and submit one.
