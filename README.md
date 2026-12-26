# wiki-mcp

Go MCP server exposing the [llm-wiki](https://github.com/dvystrcil/llm-wiki) layout
(multi-domain markdown wiki, Karpathy-style) as MCP tools.

Phase 3 of dvystrcil/homelab#211.

## Tools

| Tool                | Purpose                                                  |
|---------------------|----------------------------------------------------------|
| `wiki_list_domains` | List domains (one-ring, homelab, fiction, …).            |
| `wiki_lookup`       | Fetch one page by (domain, slug). `sections` lists its headings with their level. |
| `wiki_search`       | Case-insensitive search across body + frontmatter.       |
| `wiki_neighbors`    | Pages directly linked via `[[wikilink]]`.                |
| `wiki_write`        | Create / overwrite a page. Refuses to touch `raw/`. Overwriting keeps the old frontmatter's key order and spelling; only changed values change. Refuses a rewrite that leaves out a section the page has, unless `remove_sections` names it (`one-ring-campaign`, which only code writes, is exempt). |
| `wiki_edit_section` | Replace one section of an existing page; every other byte stays (#55). A `text` that is only a heading line renames the heading and keeps its content. Refuses a `text` that leaves out a subsection the section has, unless `remove_subsections` names it. |

Search scoring: the query is split into words (stop words such as "the"/"of" and one-letter words dropped), and each word is matched on its own. Per word, a page earns alias = 10, slug = 8, title (first `#` heading) = 8, tag = 5, body = 1; its score is that sum times the number of query words it matched, plus one field weight when the whole query appears verbatim. A page must match at least half of the query words to be returned. `wiki_search` returns at most `limit` results (default 10, max 50); `hits` is the total and `truncated` is set when results were cut. Each hit whose body matched also carries `section` (the heading the match sits under) and `snippet` (at most 200 characters of the matching text, whitespace collapsed); a heading that holds the query words wins over a body line. A hit that matched only on alias, slug or tag has neither field (#52).

## Storage

Filesystem only. The deploy pod runs a git-sync sidecar that clones
`dvystrcil/llm-wiki` onto a shared volume and pushes back on a schedule.
This server reads + writes to the local mount only — no git, no network
egress from this binary.

`WIKI_ROOT` (env or `--wiki-root` flag) points at the `wiki/` directory
inside the cloned repo. Default: `/data/wiki/current/wiki`.

## wiki_import

`wiki_import` is the one tool that makes a network call: it POSTs to an n8n
webhook that imports a Tolkien Gateway page into the wiki.

| Env var               | Required | Purpose |
|-----------------------|----------|---------|
| `N8N_TG_IMPORT_URL`   | no       | Webhook URL. Default: `https://n8n.sirddail.net/webhook/tg-import`. |
| `N8N_TG_IMPORT_TOKEN` | yes      | Shared secret, sent in the `X-TG-Import-Token` header. The webhook uses n8n Header Auth with that header name and the same value. |

If `N8N_TG_IMPORT_TOKEN` is unset, `wiki_import` sends nothing and returns
`status: error` with a message naming the variable. The other tools work
without it.

## Transports

| Mode             | When                                  |
|------------------|---------------------------------------|
| Streamable HTTP  | In-cluster pod (`HTTP_ADDR=:8080`).   |
| Stdio            | Local dev / Claude Code over a tunnel.|

`/healthz` on the HTTP listener is a separate handler so kubelet probes
don't trip over MCP-protocol checks.

## Local development

```sh
go test ./...
go run ./cmd/wiki-mcp --wiki-root /path/to/llm-wiki/wiki --http :8080
```

## Build

The image is built in-cluster by the `wiki-mcp-docker-runner` ARC scale
set and pushed to `harbor-core/ai/wiki-mcp`. See `.github/workflows/build.yaml`.

## Deploy

Manifests live in [dvystrcil/wiki-mcp](https://github.com/dvystrcil/wiki-mcp);
the ArgoCD `Application` is in `dvystrcil/argocd-projects`. This follows the
[three-repo split](https://github.com/dvystrcil/homelab#211) for cluster
services: `-docker` (build) + bare name (deploy) + argocd-projects (Argo App).

## License

MIT. See [LICENSE](LICENSE).
