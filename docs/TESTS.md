# Tests

| Test | Rule |
|---|---|
| [TestDeployStaticSite_UploadsOnlyMissingFilesAndServesThemWithoutCode](../tests/static_site_test.go) | 2 files, the API lacks only the stylesheet → only it travels (with the session token); the Worker carries no code, the completion token, the text binding, and both domains on the zone; answers at https:// + the first domain |
| [TestDeployStaticSite_OtherHostnamesOnlyRedirectToTheSite](../tests/static_site_test.go) | `RedirectedDomains: www.example.com` → a second Worker answers 301 to the same page of `example.com` and takes the hostname from the site's Worker; the site's own Worker keeps no code and never takes a hostname |
| [TestDeployStaticSite_WithoutDomainsAnswersOnWorkersDev](../tests/static_site_test.go) | No domains → the Worker is served on workers.dev and the address is https://<worker>.<account subdomain>.workers.dev |
| [TestUploadAssets_NothingMissingSkipsTheUpload](../tests/static_site_test.go) | Session asks for no hash → no upload; its token is the completion token |
| [TestUploadAssets_RefusesAnEmptyOrAmbiguousSite](../tests/static_site_test.go) | No files → ErrNoFiles; `index.html` and `/index.html` → ErrDuplicatePath |
| [TestReadTextBinding_AbsentWorkerIsNotAnError](../tests/static_site_test.go) | Worker missing (404) → not found, no error; deployed Worker → its value |
| [TestAPIError_KeepsStatusAndCodes](../tests/static_site_test.go) | 404 envelope with code 10007 → APIError{Status 404, Code 10007}, IsNotFound |
| [TestZoneOf_FindsTheZoneThatHoldsASubdomain](../tests/static_site_test.go) | `www.example.com` → zone `example.com`; `other.org` → ErrNoZone |
| [TestDeployStaticSite_NeedsAWorkerName](../tests/static_site_test.go) | No Worker name → ErrNoWorkerName |
| [TestAssetHash_IsTheTruncatedSHA256OfBase64AndExtension](../tests/assets_test.go) | Hash = first 32 hex of sha256(base64(content) + extension) |
| [TestUploadAssets_EachBucketGoesUpWithTheSessionTokenAndTheLastTokenWins](../tests/assets_test.go) | 2 buckets → 2 uploads with the session token; the last answer's token is the completion token |
| [TestCloudflareTunnelWAFAndR2API](../tests/tunnel_test.go) | EnsureTunnel creates and fetches the token, then ingress, DNS CNAME, custom WAF rules and a missing R2 bucket are created |
| [TestFileContentType_ReadsTheTypeOfAFileWithoutExtension](../tests/assets_test.go) | `img/<id>` with JPEG bytes → `image/jpeg`; `style.css` → `text/css`; an extension wins over the bytes |
| [TestUploadAssets_AFileWithoutExtensionIsIdentifiedByItsType](../tests/assets_test.go) | `img/<id>` hashes with its detected type (`image/jpeg`), so a photo once stored as a download goes up again as an image |
| [TestAttachDomain_MakesTheZoneHTTPSOnlyBeforeServing](../tests/https_test.go) | Zone with Cloudflare's defaults (HTTP allowed, TLS 1.0) → always_use_https on and min_tls_version 1.2, both before the domain is attached |
| [TestAttachDomain_KeepsASafeOrStricterZone](../tests/https_test.go) | HTTPS already on and minimum TLS 1.2 or 1.3 → no setting is written |
| [TestAttachDomain_RefusesToServeWhenTheZoneCannotBeSecured](../tests/https_test.go) | Token without zone settings (403) → ErrHTTPSNotEnforced and no domain attached |
