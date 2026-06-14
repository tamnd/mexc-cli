# mexc

A command line for mexc.

`mexc` is a single pure-Go binary. It reads public mexc data
over plain HTTPS, shapes it into clean records, and prints output that pipes
into the rest of your tools. No API key, nothing to run alongside it.

The same package is also a [resource-URI driver](#use-it-as-a-resource-uri-driver),
so a host program like [ant](https://github.com/tamnd/ant) can address
mexc as `mexc://` URIs.

## Install

```bash
go install github.com/tamnd/mexc-cli/cmd/mexc@latest
```

Or grab a prebuilt binary from the [releases](https://github.com/tamnd/mexc-cli/releases), or run
the container image:

```bash
docker run --rm ghcr.io/tamnd/mexc:latest --help
```

## Usage

```bash
mexc page <path>                      # fetch one page as a record
mexc page <path> -o json              # as JSON, ready for jq
mexc page <path> --template '{{.Body}}'  # just the readable body text
mexc links <path>                     # the pages it links to, one per line
mexc --help                           # the whole command tree
```

Every command shares one output contract:
`-o table|markdown|json|jsonl|csv|tsv|url|raw`, `--fields` to pick columns,
`--template` for a custom line, and `-n` to limit. The default adapts to where
output goes (a color-aware table on a terminal, JSONL in a pipe), so the same
command reads well by hand and parses cleanly downstream.

This is a fresh scaffold. It ships one example resource type, `page`, wired end
to end. Model the real mexc records in `mexc/` and declare their
operations in `mexc/domain.go`; each one becomes a command, an HTTP
route, and an MCP tool at once.

## Serve it

The same operations are available over HTTP and as an MCP tool set for agents,
with no extra code:

```bash
mexc serve --addr :7777    # GET /v1/page/<path>  returns NDJSON
mexc mcp                   # speak MCP over stdio
```

## Use it as a resource-URI driver

`mexc` registers a `mexc` domain the way a program registers a
database driver with `database/sql`. A host enables it with one blank import:

```go
import _ "github.com/tamnd/mexc-cli/mexc"
```

Then [ant](https://github.com/tamnd/ant) (or any program that links the package)
dereferences `mexc://` URIs without knowing anything about mexc:

```bash
ant get mexc://page/<path>   # fetch the record
ant cat mexc://page/<path>   # just the body text
ant ls  mexc://page/<path>   # the pages it links to, each addressable
ant url mexc://page/<path>   # the live https URL
```

## Development

```
cmd/mexc/   thin main: hands cli.NewApp to kit.Run
cli/                 assembles the kit App from the mexc domain
mexc/                the library: HTTP client, data models, and domain.go (the driver)
docs/                tago documentation site
```

```bash
make build      # ./bin/mexc
make test       # go test ./...
make vet        # go vet ./...
```

## Releasing

Push a version tag and GitHub Actions runs GoReleaser, which builds the
archives, Linux packages, the multi-arch GHCR image, checksums, SBOMs, and a
cosign signature:

```bash
git tag v0.1.0
git push --tags
```

The Homebrew and Scoop steps self-disable until their tokens exist, so the first
release works with no extra secrets.

## License

Apache-2.0. See [LICENSE](LICENSE).
