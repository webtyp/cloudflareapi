---
status: local
executor: planner (local execution)
---
# cloudflareapi — Cloudflare REST client and static site deploy from memory

Owner decisions: D7, D8 in `webtyp/docs/PUBLIC_PRESENCE_MASTER_PLAN.md`.

## Ecosystem search

- `webtyp/goflare` holds the only full client (`CfClient`, `cfError`, `parseCFResponse`, `uploadAssets`, `matchZone`,
  `configureWorkerDomain`): **extend → move here**; goflare imports this repo and deletes its copies.
- `webtyp/email` builds its own requests to `https://api.cloudflare.com/client/v4`: second copy, moves onto `Client`
  in a later plan against `email`.
- `webtyp/cloudflare` is the runtime compiled into a Worker (WASM/JS), not an API client: does not fit.
- `webtyp/deploy` is contract-only (no provider code): does not fit. `webtyp/sitepub` publishes to git after `sitec`.

## 1. Prior art (read 2026-12-24)

- Cloudflare Workers static assets direct upload — <https://developers.cloudflare.com/workers/static-assets/direct-upload/>:
  manifest `path → {hash, size}` → upload session answers only the missing hashes in buckets → upload buckets →
  `PUT .../scripts/{name}` with `assets.jwt`. An assets-only Worker omits `main_module`. Each version keeps its files.
- Netlify file digest — <https://docs.netlify.com/api/get-started/#file-digest-method>: `files: path → sha1` → `required`
  → `PUT` each file → deploy becomes `ready`; custom domain on the site; old deploys restorable.
- Vercel deployments — <https://vercel.com/docs/rest-api/reference/endpoints/deployments/create-a-new-deployment>:
  `files[]` inline or by `sha` → deployment `READY` → promoted; domains are project-level.

All three share the shape: **send the list of hashes, upload only what is missing, then activate**. This repo follows
it with Cloudflare's own endpoints; nothing invented.

## 2. Names

- `cloudflareapi.New(token)` → `*Client`; `Client.Get/Post/Put/Delete/PostMultipart/PutMultipart` (the REST verbs).
- `APIError` (what the API answered: status, codes, path) — replaces goflare's `cfError`.
- `File{Path, Content}` — one file of a site, in memory.
- `Client.UploadAssets(accountID, workerName, files) (completionToken, error)`.
- `Worker{...}` + `Client.UploadWorker(accountID, name, Worker)`; bindings are built only by `TextBinding`,
  `D1Binding`, `R2Binding` (no half-filled binding can exist).
- `Client.AttachDomain(accountID, workerName, hostname) (zoneID, error)`.
- `Client.ReadTextBinding(accountID, workerName, name) (value string, found bool, err error)`.
- `Client.DeployStaticSite(StaticSite)`: the glue every static publisher would repeat (upload, Worker without script,
  domains).

## 3. Complexity ledger

```
Concepts the developer must learn   +1 (cloudflareapi) / −1 (goflare.CfClient)
Files they must touch to do X       0
Lines at the call site              publish a static site: one DeployStaticSite call
Ways to do the same thing           0 (goflare's copies are deleted in this change)
```

## 4. Where it belongs

Own repo (D8): goflare carries 57 dependencies (sitec, CLI, keyring) that a CMS server never instantiates; a subpackage
would keep them in the same `go.mod`. Coupling: goflare and publicsite depend on this, never on each other.

## 5. What it deletes

In `goflare`: `CfClient`, `cfError`, `cfEnvelope`, `cfAPIError`, `parseCFResponse`, `truncate`, `detectContentType`,
`uploadAssets`, `assetHash`, `matchZone`, `configureWorkerDomain`, the hand-built metadata maps of `Deploy`,
and their `Export*` test hooks (moved to tests of this repo).

## Stages

1. This repo: client, errors, assets upload, worker upload, domains, text binding read, `DeployStaticSite`;
   tests against an `httptest` fake of the API (`tests/`).
2. `goflare` on `cloudflareapi` (all 56 call sites), its tests green.
3. Live check: `DeployStaticSite` to a test Worker on `*.workers.dev`.
