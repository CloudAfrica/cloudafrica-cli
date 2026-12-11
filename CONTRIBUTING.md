# Contributing

## Report a problem

Open an [issue](https://github.com/CloudAfrica/cloudafrica-cli/issues/new/choose) for a bug in `ca`, a documentation problem or a feature request. For your account, a VM or a bill, write to support@cloudafrica.net or use https://support.cloudafrica.net. For a security problem, follow [SECURITY.md](https://github.com/CloudAfrica/cloudafrica-cli/blob/main/SECURITY.md).

## Build and check

You need the Go version in `go.mod`.

```sh
go build ./cmd/ca
go generate ./...
go vet ./...
go test -race -count=1 ./...
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run
```

The `Tests` workflow runs all of these on every pull request. It also fails if `go generate ./...` changes any file, so commit what it produces.

## Generated code

Most commands and everything under `docs/reference/` are generated from the SDK's `openapi.json` and the overlay in `internal/cli/commands.yaml`. Edit the overlay or the generator, not `commands_gen.go` or `docs/reference/`: the next `go generate ./...` overwrites your change. The pages in `docs/` that are not in `docs/reference/` are written by hand.

Read [contributing/traps.md](contributing/traps.md) before you open a pull request. It lists mistakes that review has caught before.

## Releases

A `v*` tag starts the `Release` workflow. A tag such as `v0.1.0-rc.1` publishes a GitHub prerelease only. A tag such as `v0.1.0` also updates the Homebrew and Scoop packages.
