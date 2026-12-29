# cloudflareapi
<img src="docs/img/badges.svg">

Calls the Cloudflare REST API (v4) with one API token: requests and their errors, deploying a static site from memory
to a Worker with its own domain, tunnels, DNS for a tunnel, custom WAF rules, and D1/R2 lookups. Server-side only.

`goflare` (build and deploy CLI) and `publicsite/backend` (the public website publisher) both use it, so there is one
Cloudflare client in the ecosystem.

## Deploy a static site

```go
client := cloudflareapi.New(token) // a token that may edit the account's Workers
err := client.DeployStaticSite(cloudflareapi.StaticSite{
	AccountID:  accountID,
	WorkerName: "clinic-site",
	Files:      []cloudflareapi.File{{Path: "index.html", Content: page}, {Path: "style.css", Content: css}},
	Domains:    []string{"example.com"},
	RedirectedDomains: []string{"www.example.com"}, // answers 301 to the same page of example.com
	Message:    "new opening hours",
})
```

- Only the files the account does not hold yet travel: the upload session answers with the missing hashes.
- The Worker carries no code; Cloudflare keeps every earlier version, so a bad publish rolls back from its dashboard.
- Each domain becomes a Workers custom domain: Cloudflare creates its DNS record and certificate. The hostname must be
  in a zone of the account, and must not already have a DNS record of its own.
- The zone is limited to HTTPS with TLS 1.2 or newer before any domain of it is served (Cloudflare leaves both open).
  The token needs "Zone → Zone Settings → Edit"; without it the answer is `ErrHTTPSNotEnforced`.

## Pieces

| Need | Call |
|---|---|
| Any endpoint | `Get`, `Post`, `Put`, `Patch`, `Delete`, `PostMultipart`, `PutMultipart` (answer's `result`, or `*APIError`) |
| A refused call | `*APIError` (`Status`, `Code`, `Details`), `IsNotFound(err)`, `HasStatus(err, status)` |
| Files for a Worker | `UploadAssets` → completion token |
| A Worker | `UploadWorker(accountID, name, Worker{...})`, bindings by `TextBinding`, `D1Binding`, `R2Binding` |
| A value left on a Worker | `ReadTextBinding` |
| Domains | `ZoneOf`, `AttachDomain`, `WorkersDevSubdomain`, `ServeOnWorkersDev` |
| Storage | `D1DatabaseID`, `CreateD1Database`, `R2BucketExists`, `CreateR2Bucket`, `EnsureR2Bucket` |
| Tunnels | `EnsureTunnel`, `EnsureTunnelIngress`, `EnsureTunnelDNS`, `EnsureCustomWAFRules` |

The token is a secret: the caller reads it from where secrets live (skill **secrets**), never from `.env`.

## Documentation

- [Tests](docs/TESTS.md)
