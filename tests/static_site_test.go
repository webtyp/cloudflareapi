package tests

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"webtyp.com/cloudflareapi"
)

func siteFiles() []cloudflareapi.File {
	return []cloudflareapi.File{
		{Path: "index.html", Content: []byte("<h1>Clinic</h1>")},
		{Path: "/style.css", Content: []byte("h1{}")},
	}
}

func TestDeployStaticSite_UploadsOnlyMissingFilesAndServesThemWithoutCode(t *testing.T) {
	fake := &fakeCloudflare{missing: []string{cloudflareapi.AssetHash([]byte("h1{}"), "css")}}
	client := cloudflareapi.New(apiToken).WithBaseURL(fake.server(t).URL)

	address, err := client.DeployStaticSite(cloudflareapi.StaticSite{
		AccountID:  accountID,
		WorkerName: workerName,
		Files:      siteFiles(),
		Domains:    []string{"example.com", "www.example.com"},
		Bindings:   []cloudflareapi.Binding{cloudflareapi.TextBinding("SITE_OWNER", "office")},
	})
	if err != nil {
		t.Fatalf("DeployStaticSite: %v", err)
	}
	if address != "https://example.com" {
		t.Fatalf("address = %q, want the first domain", address)
	}

	if len(fake.manifest) != 2 || fake.manifest["/index.html"] == nil || fake.manifest["/style.css"] == nil {
		t.Fatalf("manifest = %v, want /index.html and /style.css", fake.manifest)
	}
	if len(fake.uploadedParts) != 1 || fake.uploadedParts[0] != cloudflareapi.AssetHash([]byte("h1{}"), "css") {
		t.Fatalf("uploaded %v, want only the missing stylesheet", fake.uploadedParts)
	}
	if len(fake.uploadTokens) != 1 || fake.uploadTokens[0] != "Bearer "+sessionJWT {
		t.Fatalf("upload authenticated with %v, want the session token", fake.uploadTokens)
	}
	if _, hasCode := fake.metadata["main_module"]; hasCode || len(fake.scriptParts) != 0 {
		t.Fatalf("a static site carries no code: metadata %v, parts %v", fake.metadata, fake.scriptParts)
	}
	assets, _ := fake.metadata["assets"].(map[string]any)
	if assets["jwt"] != completionJWT {
		t.Fatalf("assets jwt = %v, want the completion token", assets["jwt"])
	}
	// No path runs the Worker first: Cloudflare takes false and rejects an empty list (code 100335).
	if config, _ := assets["config"].(map[string]any); config["run_worker_first"] != false {
		t.Fatalf("run_worker_first = %v, want false", config["run_worker_first"])
	}
	bindings, _ := fake.metadata["bindings"].([]any)
	if len(bindings) != 1 {
		t.Fatalf("bindings = %v", bindings)
	}
	b := bindings[0].(map[string]any)
	if b["type"] != "plain_text" || b["name"] != "SITE_OWNER" || b["text"] != "office" {
		t.Fatalf("binding = %v", b)
	}
	if len(fake.domains) != 2 || fake.domains[1]["hostname"] != "www.example.com" || fake.domains[1]["zone_id"] != zoneID ||
		fake.domains[1]["service"] != workerName {
		t.Fatalf("domains = %v, want both hostnames on zone %s", fake.domains, zoneID)
	}
	if !contains(fake.tokens, "Bearer "+apiToken) {
		t.Fatalf("API calls never used the account token: %v", fake.tokens)
	}
}

// www served the same page as the bare domain: search engines saw the site twice.
func TestDeployStaticSite_OtherHostnamesOnlyRedirectToTheSite(t *testing.T) {
	fake := &fakeCloudflare{askNone: true}
	client := cloudflareapi.New(apiToken).WithBaseURL(fake.server(t).URL)

	address, err := client.DeployStaticSite(cloudflareapi.StaticSite{
		AccountID: accountID, WorkerName: workerName, Files: siteFiles(),
		Domains: []string{"example.com"}, RedirectedDomains: []string{"www.example.com"},
	})
	if err != nil || address != "https://example.com" {
		t.Fatalf("DeployStaticSite = %q, %v", address, err)
	}
	if len(fake.domains) != 2 {
		t.Fatalf("domains = %v, want the site and its redirect", fake.domains)
	}
	site, www := fake.domains[0], fake.domains[1]
	if site["service"] != workerName || site["override_existing_origin"] != nil {
		t.Fatalf("site domain = %v: it must never take a hostname from another Worker", site)
	}
	if www["hostname"] != "www.example.com" || www["service"] != workerName+"-redirect" || www["override_existing_origin"] != true {
		t.Fatalf("www = %v, want it moved to the redirect Worker", www)
	}
	for _, want := range []string{`url.host = "example.com"`, "301"} {
		if !strings.Contains(fake.redirectCode, want) {
			t.Errorf("redirect code lacks %q:\n%s", want, fake.redirectCode)
		}
	}
	if _, hasCode := fake.metadata["main_module"]; hasCode {
		t.Fatal("the site's own Worker must stay without code")
	}
}

func TestUploadAssets_NothingMissingSkipsTheUpload(t *testing.T) {
	fake := &fakeCloudflare{askNone: true}
	client := cloudflareapi.New(apiToken).WithBaseURL(fake.server(t).URL)

	token, err := client.UploadAssets(accountID, workerName, siteFiles())
	if err != nil {
		t.Fatalf("UploadAssets: %v", err)
	}
	if token != completionJWT || len(fake.uploadedParts) != 0 {
		t.Fatalf("token %q, uploaded %v: want the session's completion token and no upload", token, fake.uploadedParts)
	}
}

func TestUploadAssets_RefusesAnEmptyOrAmbiguousSite(t *testing.T) {
	client := cloudflareapi.New(apiToken)
	if _, err := client.UploadAssets(accountID, workerName, nil); !errors.Is(err, cloudflareapi.ErrNoFiles) {
		t.Fatalf("no files: err = %v", err)
	}
	dup := []cloudflareapi.File{{Path: "index.html"}, {Path: "/index.html"}}
	if _, err := client.UploadAssets(accountID, workerName, dup); !errors.Is(err, cloudflareapi.ErrDuplicatePath) {
		t.Fatalf("duplicate path: err = %v", err)
	}
}

func TestReadTextBinding_AbsentWorkerIsNotAnError(t *testing.T) {
	fake := &fakeCloudflare{}
	client := cloudflareapi.New(apiToken).WithBaseURL(fake.server(t).URL)

	value, found, err := client.ReadTextBinding(accountID, workerName, "SITE_OWNER")
	if err != nil || found || value != "" {
		t.Fatalf("absent worker: %q %v %v, want not found and no error", value, found, err)
	}

	fake.settings = `{"bindings":[{"type":"plain_text","name":"SITE_OWNER","text":"office"}]}`
	value, found, err = client.ReadTextBinding(accountID, workerName, "SITE_OWNER")
	if err != nil || !found || value != "office" {
		t.Fatalf("deployed worker: %q %v %v, want office", value, found, err)
	}
}

func TestAPIError_KeepsStatusAndCodes(t *testing.T) {
	fake := &fakeCloudflare{}
	client := cloudflareapi.New(apiToken).WithBaseURL(fake.server(t).URL)

	_, err := client.Get(settingsPath)
	var apiErr *cloudflareapi.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Code != 10007 || !cloudflareapi.IsNotFound(err) {
		t.Fatalf("err = %#v, want an APIError 404 with code 10007", err)
	}
}

func TestZoneOf_FindsTheZoneThatHoldsASubdomain(t *testing.T) {
	fake := &fakeCloudflare{}
	client := cloudflareapi.New(apiToken).WithBaseURL(fake.server(t).URL)

	id, err := client.ZoneOf(accountID, "www.example.com")
	if err != nil || id != zoneID {
		t.Fatalf("ZoneOf = %q, %v", id, err)
	}
	if _, err := client.ZoneOf(accountID, "other.org"); !errors.Is(err, cloudflareapi.ErrNoZone) {
		t.Fatalf("foreign hostname: err = %v", err)
	}
}

func TestDeployStaticSite_NeedsAWorkerName(t *testing.T) {
	_, err := cloudflareapi.New(apiToken).DeployStaticSite(cloudflareapi.StaticSite{Files: siteFiles()})
	if !errors.Is(err, cloudflareapi.ErrNoWorkerName) {
		t.Fatalf("err = %v", err)
	}
}

func TestDeployStaticSite_WithoutDomainsAnswersOnWorkersDev(t *testing.T) {
	var enabled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/assets-upload-session"):
			ok(w, `{"jwt":"done","buckets":[]}`)
		case r.Method == http.MethodPut && r.URL.Path == scriptPath:
			ok(w, `{}`)
		case r.URL.Path == "/accounts/acc-1/workers/subdomain":
			ok(w, `{"subdomain":"clinic-account"}`)
		case r.Method == http.MethodPost && r.URL.Path == scriptPath+"/subdomain":
			enabled = true
			ok(w, `{"enabled":true}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	address, err := cloudflareapi.New(apiToken).WithBaseURL(srv.URL).DeployStaticSite(cloudflareapi.StaticSite{
		AccountID: accountID, WorkerName: workerName, Files: siteFiles(),
	})
	if err != nil || !enabled || address != "https://clinic-site.clinic-account.workers.dev" {
		t.Fatalf("address %q, enabled %v, err %v", address, enabled, err)
	}
}
