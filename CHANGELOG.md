# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.3.0] - 2027-01-01

### Added

- **Operator tuning flags**: `-t` sets the worker count for every phase,
  passive and active alike, overriding the per-tool constants (which remain
  the defaults). Large-input auto-reduction still lowers the rate limit and
  depth on big runs and logs the effective mix.
- **User agent control**: `-U/--user-agent` overrides the UA for active tools
  (httpx, katana, katana-headless, curl). The default is a single modern
  browser UA — no scanner-default headers reach the wire. Passive lookups
  (gau) are untouched.
- **Proxification**: `--proxy URL` routes every tool's traffic through one
  proxy (httpx, katana including headless Chrome, curl, gau), falling back to
  `HTTPS_PROXY`/`ALL_PROXY`; `--proxy ""` forces direct.

### Changed

- **`-v` now prints the build version** (`--version` alias; module version
  when installed via `go install`, `dev` for unstamped builds). Verbose
  output moved to `-V`, which echoes every executed command line at
  execution time — previously `-v` was parsed but inert.

## [0.2.0] - 2026-12-31

### Added

- **Decoded corpus with honest extensions**: the organize phase dechunks and
  gunzips stored responses and writes 2xx bodies named by the server's
  Content-Type (fallbacks: URL extension → magic-byte sniff → `.dat`).
  `login.txt` holding HTML is now `login.html`.
- **Raw exchange layer**: every fetched exchange — 2xx and errors alike — is
  kept byte-identical as `.http` files under `meta/responses/` and indexed by
  the store index copy. Non-2xx responses are no longer destroyed.
- **Self-describing runs**: every completed run writes `CONTEXT.md` at its
  root — run identity, enforced scope roots, per-phase counts, and an
  artifact map — rewritten on every completion so it never goes stale.
- Downloader names saves by response content type: bundles keep their
  original `.js` filenames; HTML pages served at `.js` URLs land as
  `.js.html`.

### Changed

- Test fixtures and docs use RFC-2606 reserved domains only.

[0.2.0]: https://github.com/dkadev/topo/releases/tag/v0.2.0

## [0.1.0] - 2026-12-29

First release: the `topo.sh` zsh pipeline, rewritten as a single Go binary.

### Added

- 8-phase recon pipeline: alive detection (httpx) → passive discovery (gau) →
  crawl (katana) → SPA detection → headless crawl → merge + noise filter →
  response storage → JS bundle download + `jsluice urls`.
- Scope enforcement: root domains derived from the input; every URL list is
  filtered to hosts under those roots (loud warning on total removal, CRLF
  normalization).
- Run directories: each launch stores results in `<outdir>/<timestamp>`;
  `--run-id` reuses a named run, `--resume` the most recent one; sentinel
  skip per phase, `--force` re-run, selective re-run by deleting outputs.
- Human-navigable corpus: `corpus/{host}/{url-path}/` mirroring the URL tree,
  original bundle filenames, 2xx-only bodies (403/404/redirect/5xx deleted),
  `corpus/index.txt` mapping files to URLs.
- `meta/` raw tool output for debug/traceability; `lists/` processed lists
  (incl. `merged-unfiltered.txt`); `findings/js.jsonl`.
- Batch splitting with rate-limit sleeps (×20 for response storage) and
  katana auto-reduction on large inputs.
- `--dry-run` command preview (creates no files), `--skip-passive`,
  `--skip-headless`, `--headless-all`, `--max-js`, `--batch-size`, `tools`
  subcommand listing tool install status.

### Removed

- `topo.sh` — superseded by the Go binary; `README.md` is the reference.
- Secret detection (`jsluice secrets`) — out of scope for topo; use
  [sstk](https://github.com/dkadev/sstk) against a run's `corpus/` directory.

[0.1.0]: https://github.com/dkadev/topo/releases/tag/v0.1.0
