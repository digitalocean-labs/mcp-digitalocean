# AGENTS.md

Guidance for coding agents working in this repository.

## What this is

The DigitalOcean MCP server. It exposes DigitalOcean API operations as MCP tools, built on [godo](https://github.com/digitalocean/godo) and [mcp-go](https://github.com/mark3labs/mcp-go). It runs locally over stdio (published to npm as `@digitalocean/mcp`) or as a remote HTTP server.

- User docs: https://docs.digitalocean.com/reference/mcp/
- Contributor guide: [CONTRIBUTING.md](./CONTRIBUTING.md); onboarding a service: [pkg/README.md](./pkg/README.md). Prefer this file where older docs disagree (services live under `pkg/registry/`, and `scripts/npm/` has no `npm test` or `.eslintrc`).

## Layout

- `cmd/mcp-digitalocean/`: server entry point and flags (`--services`, `--transport`, `--log-level`, ...).
- `pkg/registry/registry.go`: `supportedServices` and `Register`, which wires each service's tools into the server. Some `--services` keys differ from package directory names (`accounts` -> `account`, `droplets` -> `droplet`, `databases` -> `dbaas`, `genai-evaluation` -> `genai`, `vector-databases` -> `vectordb`, `microvms` -> `microdroplet`).
- `pkg/registry/<service>/`: one package per service (`apps`, `droplet`, `networking`, `doks`, ...). Each has a `README.md` listing its tools. (`pkg/registry/mockcontract/` is a compile-time mock check, not a service.)
- `pkg/registry/common/`: shared helpers, unconditionally registered common tools (`region-list`), tool annotations (`annotations.go`), and structured output (`output.go`).
- `internal/`: middleware, OAuth metadata, logging, and test helpers.
- `testing/`: end-to-end tests behind the `integration` build tag.
- `scripts/npm/`: npm wrapper package.

## Commands

- `make test`: unit tests (`go test -v ./...`). No credentials needed. For fast iteration on one package, run `go test ./pkg/registry/<pkg>/...`.
- `make test-race`: unit tests with the race detector.
- `make lint`: `revive -config revive.toml ./...` (install with `go install github.com/mgechev/revive@latest`).
- `make format` / `make format-check`: gofmt.
- `make gen`: `go generate ./...` (install `mockgen` with `go install go.uber.org/mock/mockgen@v0.6.0`). Regenerates gomock files and the `//go:embed`ded `spec/*.json` schemas in `apps` and `doks`; run `go generate ./pkg/registry/<pkg>` to regenerate a single package's mocks.
- `make build-dist-snapshot`: local multi-platform build with `goreleaser` that stages the npm package and runs `npm install`. Use `go build -o /tmp/mcp-digitalocean ./cmd/mcp-digitalocean` for a quick Go-only compile check.

CI (`.github/workflows/ci.yml`) runs `make lint`, `make format-check`, `make test-race`, and `make build-dist-snapshot`.

## End-to-end tests

`make test-e2e` and `go test -tags=integration ./testing/...` call the real DigitalOcean API with `DIGITALOCEAN_API_TOKEN` (and start a Docker container via `testcontainers-go` unless `MCP_SERVER_URL` is set) and can create billable resources. Do not run them unless the user explicitly asks; when asked, scope to the relevant test with `go test -v -tags=integration -run TestName ./testing/...` rather than running the full `make test-e2e` suite (`./...`, which also runs `pkg/registry/docs/docs_live_test.go`). Never print, log, or commit a token. Unit tests mock godo and need no token.

## Adding or changing tools

- Tools live in `<resource>_tools.go` in the service package (some older packages such as `apps`, `dbaas`, `doks`, `nfs`, `vectordb`, and `volumes` use `<resource>.go`). A constructor takes the client factory (`func(ctx context.Context) (*godo.Client, error)`) and a `Tools()` method returns `[]server.ServerTool`. Always call the client factory inside each handler with the request `ctx` (never at registration time, cached across requests, or with `context.Background()`), because HTTP transport resolves per-request bearer credentials and headers from `ctx`.
- Tool names are lowercase and hyphenated, `<service-or-resource>-<action>` (for example `apps-list`, `spaces-key-create`, `domain-record-get`), matching neighboring tools in the package. Names must be unique across all services.
- Tool arguments use UpperCamelCase (`AppID`, `Page`, `PerPage`). JSON numeric arguments, including those declared with `mcp.WithNumber`, decode into `req.GetArguments()` as `float64` (pass `float64` in direct handler unit tests or handle integer types if switching).
- Every tool needs `common.WithHints(...)` with one of the seven profiles (`HintsRead`, `HintsCreate`, `HintsAction`, `HintsToggle`, `HintsDelete`, `HintsReplace`, `HintsOverwrite`) and `common.WithRisk(...)` (`RiskLow`, `RiskMedium`, `RiskHigh`). `pkg/registry/annotations_guard_test.go` checks all registered tools, and most service packages also enforce an exact `expectedAnnotations` table in `*_annotations_test.go`.
- Tools returning structured data declare outputs in `outputs.go` with `common.NewOutput[T]("field")` (singular key for one resource, plural for slices) or `common.NewObjectOutput[T]()`, wiring `out.Schema()` in `mcp.NewTool(...)` and `out.Result(...)` (or `ResultWithText` / `ResultRaw`) in the handler; fixed-message confirmation deletes stay text-only. Do not use `mcp.WithOutputSchema`, which fails on `godo.Timestamp` and recursive `godo` structs. `pkg/registry/output_schema_guard_test.go` (and `structured_output_test.go` in most service packages) validates schemas.
- Tests go in `<resource>_tools_test.go` using the generated godo mocks. Add new godo services to the `mockgen` line in the package's `generate.go`, run `make gen`, and add the compile-time interface check to `pkg/registry/mockcontract/mock_contract_test.go` (which fails to compile if a `godo` bump adds a method to or changes a method signature in a mocked service interface without `make gen`).
- A new service needs an entry in `supportedServices`, a `register<Service>Tools` function and `case` in `Register`, a package `README.md`, and entries in both the `Available Services` table and `Documentation` section of the root `README.md` (plus typically `outputs.go`, `*_annotations_test.go`, and `structured_output_test.go`).
- Update the service `README.md` when tools are added, renamed, or removed.
