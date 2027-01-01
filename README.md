<p align="center">
  <img src="assets/logo.jpeg" alt="topo — Multi-Phase Web Reconnaissance Pipeline">
</p>

> **T**arget → **O**bserve → **P**robe → **O**btain.
> 
> *Topo* is Spanish for **mole**: it tunnels under the terrain and surfaces with the goods.

# `topo` — Multi-Phase Web Reconnaissance Pipeline

Automated web reconnaissance pipeline for Red Team engagements, packaged as a single Go binary. topo orchestrates locally-installed tools (it implements no recon logic itself), enforces scope, batches work, and structures output.

## Phase Pipeline

<p align="center">
  <img src="assets/topo-stages.svg" alt="topo — Target → Observe → Probe → Obtain" width="720">
</p>

- **TARGET** — tasks to narrow the testing.
- **OBSERVE** — passive checks against the target.
- **PROBE** — active checks against the target.
- **OBTAIN** — tasks to organize and clean output.

Secret detection is out of scope: run [sstk](https://github.com/dkadev/sstk) against the `corpus/` directory.

## Requirements

| Tool | Required | Phase | Notes |
|------|----------|-------|-------|
| httpx | Yes | 1, 7 | Alive detection + response storage |
| katana | Yes | 3, 5 | Headless (phase 5) needs Chrome |
| curl | Yes | 8 | JS bundle downloads |
| gau | No | 2 | Phase skipped with a warning if missing |
| jsluice | No | 8 | Phase degrades to download-only if missing |

## Install

```bash
go install github.com/dkadev/topo@latest
```

Go 1.25+.

## Usage

```bash
# PoC — full pipeline, results in a fresh run directory
topo -i domains.txt -o out

# Fast mode — skip headless crawl
topo -i domains.txt -o out --skip-headless

# Preview commands without executing anything
topo -i domains.txt -o out --dry-run

# Interrupted? Resume the most recent run (sentinels skip completed phases)
topo -i domains.txt -o out --resume --skip-headless

# Named run — reuse or create out/<name>
topo -i domains.txt -o out --run-id client-x

# Headless on ALL alive hosts instead of SPA candidates
topo -i domains.txt -o out --headless-all

# Large inputs auto-batch; tune the threshold
topo -i domains.txt -o out --batch-size 300
```

### Flags

| Flag | Description | Default |
|------|-------------|---------|
| `-i INPUT` | Input domains file (one domain per line) | `domains.txt` |
| `-o OUTDIR` | Base output directory | `out` |
| `-v` | Print the build version and exit | — |
| `-V` | Verbose: echo every executed command | off |
| `--dry-run` | Log commands without executing | off |
| `--force` | Re-run phases even when outputs exist | off |
| `--skip-headless` | Skip phase 5 | off |
| `--skip-passive` | Skip phase 2 | off |
| `-t N` / `--threads N` | Worker count override for every phase | per-tool constants |
| `--headless-all` | Headless on ALL alive hosts | off |
| `--max-js SIZE` | Max JS download size in bytes | `5000000` |
| `--batch-size N` | Batch-split threshold | `500` |
| `--run-id NAME` | Store results in `<outdir>/<NAME>` | timestamp |
| `--resume` | Resume the most recent run | off |
| `--proxy URL` | Route all tool traffic through a proxy; empty value forces direct | `HTTPS_PROXY` env |
| `-U, --user-agent STRING` | User agent override for active tools (httpx, katana, katana-headless, curl) | `Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36` |
| `tools` | List recon tools and install status | — |

## Run Directory Layout

Each launch writes its own run directory — past runs are never overwritten:

```
out/
  20260102-150405/              # one run
    CONTEXT.md                  # human + agent orientation: run identity,
                                # scope, per-phase counts, artifact map
    lists/                      # processed URL lists, one per source
      alive.txt  passive.txt  crawl.txt  headless.txt
      spa-candidates.txt  merged.txt  merged-unfiltered.txt  js-urls.txt
    findings/
      js.jsonl                  # jsluice urls
    meta/                       # raw, unfiltered tool output (traceability)
      alive-httpx.txt  gau-raw.txt  katana-crawl-raw.txt
      katana-headless-raw.txt  fetches.jsonl  httpx-store-index.txt
    meta/responses/             # raw exchange layer: every fetched HTTP
                                # exchange (2xx and errors alike), untouched,
                                # named .http (full HTTP message)
    corpus/                     # decoded 2xx response bodies, mirrors the
                                # URL tree with true extensions
      index.txt                 # file → URL index
      host.example.com/
        index.html              # response body of / (HTML served)
        contacto.html           # response body of /contacto
        core/misc/drupal.js     # bundle with its original name
        core/misc/drupal.js.txt # response body of that URL (plain text)
  20260103-090000/              # the next launch, side by side
```

`meta/` keeps exactly what each tool printed — filters transform it into `lists/`, never in place. Organizing the corpus keeps **two layers**: `meta/responses/` holds every stored exchange untouched (2xx and non-2xx — nothing is deleted, disposable when disk is tight), while `corpus/` holds decoded 2xx bodies under readable URL-mirrored names whose extension is resolved in this order: the server `Content-Type` when it maps to a known type, else the URL's own extension, else a magic-byte sniff (extensionless URLs) with `.dat` as the last resort. A short hash infix appears only on collision.

## Behavior Notes

- **Scope enforcement**: root domains are derived from the input (e.g. `sub.domain.com` → `domain.com`) and every discovered URL list is filtered to hosts under those roots — input subdomains are analyzed in full, nothing escapes scope. A filter pass that removes everything warns loudly and keeps the original file. CRLF input is normalized before matching.
- **Resume**: a phase whose sentinel (its raw output in `meta/`, or `lists/spa-candidates.txt`) exists and is non-empty is skipped unless `--force`. Delete one sentinel to selectively re-run that phase.
- **Batching**: phases split input at `--batch-size` (×20 for response storage) with sleeps between batches; katana auto-reduces concurrency/rate on large inputs.
- **Noise filter**: Next.js chunks, `/dev/std*`, `/proc/self`, fonts, images and source maps are stripped from the fetch list; JS URLs bypass it and `merged-unfiltered.txt` keeps the pre-filter state for debugging.
- **Dry-run**: logs the exact command lines and creates no files.
- **Run context**: every completed run writes `CONTEXT.md` at its root — run
  identity, enforced scope roots, per-phase counts, and an artifact map —
  rewritten on every completion so it never goes stale. The same counts print
  to stderr as the closing summary; `CONTEXT.md` makes them persistent.
- **Tool failure semantics**: a failing batch logs a warning and continues; the run aborts only when no hosts are alive or no URLs are discovered.

## Gotchas

- **Chrome is required for phase 5**: without it, headless crawl yields nothing (`--skip-headless` avoids the attempt).
- **gau rate limits**: Wayback/Common Crawl occasionally throttle; the inter-batch sleeps mitigate, reduce `--batch-size` if needed.
- **Disk**: the corpus grows with every 2xx response and `meta/responses/` duplicates it with raw exchanges (errors included) — when space is tight the `meta/responses/` layer is safe to delete after a run; the decoded corpus is not.
- **CRLF domains files** are handled automatically.

## Development

```bash
go run . -i domains.txt -o out --dry-run   # run from source
go test ./...                              # unit tests (TOPO_E2E=1 adds an end-to-end smoke)
go vet ./...
go build -o topo .
```
