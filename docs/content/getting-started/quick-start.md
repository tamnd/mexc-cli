---
title: "Quick start"
description: "Fetch your first record with mexc."
weight: 30
---

Once `mexc` is on your `PATH`, fetch a page. The argument is the path
of the page on mexc.com (everything after the host), or a full URL:

```bash
mexc page <path>
```

By default you get an aligned table. Ask for JSON when you want to pipe it:

```bash
$ mexc page <path> -o json
[
  {
    "id": "<path>",
    "url": "https://mexc.com/<path>",
    "title": "<path>",
    "body": "..."
  }
]
```

## Shape the output

The same flags work on every command:

```bash
mexc page <path> --fields id,url        # keep only these columns
mexc page <path> --template '{{.Body}}' # just the body text
mexc page <path> -o jsonl | jq .url     # one object per line, into jq
```

`-o` takes `table`, `markdown`, `list`, `json`, `jsonl`, `csv`, `tsv`, `url`, or
`raw`. Left to `auto`, it prints a table to a terminal and JSONL into a pipe, so
the same command reads well by hand and parses cleanly downstream. See
[output formats](/reference/output/) for the full contract.

## Follow the links

`links` lists the pages a page links to, and each one is a path you can fetch in
turn:

```bash
mexc links <path> -n 10                 # the first ten links
mexc links <path> -o url                # just the URLs
mexc links <path> -o url | head -3 | xargs -n1 mexc page
```

## Search for a page

`search` takes a free-text query and returns matching pages as stubs, each a path
you can fetch in turn:

```bash
mexc search <query>                     # matching pages
mexc search <query> -n 5 -o url         # the first five, as URLs
```

## Serve it instead

The same operations are available over HTTP and to agents over MCP:

```bash
mexc serve --addr :7777 &
curl -s 'localhost:7777/v1/page/<path>'          # NDJSON, one record per line
mexc mcp                                # MCP over stdio: page, links, search
```

## What to build next

This scaffold ships one example type, `page`, wired end to end so the whole
chain works today. To make it really about mexc, model the records you
care about in `mexc/` and declare their operations in
`mexc/domain.go`. Each one you add shows up as a command here, a route
under `serve`, and a tool under `mcp`, with no extra wiring. The
[guides](/guides/) cover the common jobs.
