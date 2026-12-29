package tests

import (
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const (
	accountID       = "acc-1"
	workerName      = "clinic-site"
	sessionJWT      = "upload-jwt"
	completionJWT   = "completion-jwt"
	apiToken        = "api-token"
	zoneID          = "zone-1"
	zoneName        = "example.com"
	settingsPath    = "/accounts/acc-1/workers/scripts/clinic-site/settings"
	sessionPath     = "/accounts/acc-1/workers/scripts/clinic-site/assets-upload-session"
	scriptPath      = "/accounts/acc-1/workers/scripts/clinic-site"
	uploadPath      = "/accounts/acc-1/workers/assets/upload"
	domainsPath     = "/accounts/acc-1/workers/domains"
	zonesPath       = "/zones"
	httpsPath       = "/zones/zone-1/settings/always_use_https"
	minTLSPath      = "/zones/zone-1/settings/min_tls_version"
	headerAuthorize = "Authorization"
)

// fakeCloudflare answers like the Cloudflare API and records what it received.
type fakeCloudflare struct {
	mu            sync.Mutex
	missing       []string // hashes the session asks for; nil = ask for every hash in the manifest
	askNone       bool     // the session asks for nothing (all files already held)
	manifest      map[string]map[string]any
	uploadedParts []string // form part names (hashes) received
	uploadTokens  []string
	metadata      map[string]any
	scriptParts   []string
	redirectCode  string // the module of the Worker that redirects the other hostnames
	domains       []map[string]any
	settings      string // JSON of the settings result; "" = 404
	tokens        []string
	zoneHTTPS     string   // always_use_https of the zone; "" = Cloudflare's default, "off"
	zoneMinTLS    string   // min_tls_version of the zone; "" = Cloudflare's default, "1.0"
	zoneLocked    bool     // the token may not touch zone settings: 403
	order         []string // zone settings written and domains attached, as they arrive
}

// zoneSetting answers one zone setting, keeping what a PATCH writes in value.
func (f *fakeCloudflare) zoneSetting(w http.ResponseWriter, r *http.Request, value *string, byDefault string) {
	if f.zoneLocked {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"success":false,"errors":[{"code":9109,"message":"Unauthorized"}],"result":null}`)
		return
	}
	if r.Method == http.MethodPatch {
		var body struct {
			Value string `json:"value"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		*value = body.Value
		f.order = append(f.order, r.URL.Path)
	}
	if *value == "" {
		*value = byDefault
	}
	ok(w, `{"value":"`+*value+`"}`)
}

func (f *fakeCloudflare) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.tokens = append(f.tokens, r.Header.Get(headerAuthorize))
		switch {
		case r.Method == http.MethodPost && r.URL.Path == sessionPath:
			var body struct {
				Manifest map[string]map[string]any `json:"manifest"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("session body: %v", err)
			}
			f.manifest = body.Manifest
			if f.askNone {
				ok(w, `{"jwt":"`+completionJWT+`","buckets":[]}`)
				return
			}
			hashes := f.missing
			if hashes == nil {
				for _, e := range body.Manifest {
					hashes = append(hashes, e["hash"].(string))
				}
			}
			buckets, _ := json.Marshal([][]string{hashes})
			ok(w, `{"jwt":"`+sessionJWT+`","buckets":`+string(buckets)+`}`)
		case r.Method == http.MethodPost && r.URL.Path == uploadPath:
			f.uploadTokens = append(f.uploadTokens, r.Header.Get(headerAuthorize))
			for _, p := range parts(t, r) {
				f.uploadedParts = append(f.uploadedParts, p.name)
			}
			w.WriteHeader(http.StatusCreated)
			ok(w, `{"jwt":"`+completionJWT+`"}`)
		case r.Method == http.MethodPut && r.URL.Path == scriptPath:
			for _, p := range parts(t, r) {
				if p.name == "metadata" {
					if err := json.Unmarshal(p.body, &f.metadata); err != nil {
						t.Errorf("metadata: %v", err)
					}
					continue
				}
				f.scriptParts = append(f.scriptParts, p.name)
			}
			ok(w, `{}`)
		case r.Method == http.MethodPut && r.URL.Path == scriptPath+"-redirect":
			for _, p := range parts(t, r) {
				if p.name != "metadata" {
					f.redirectCode = string(p.body)
				}
			}
			ok(w, `{}`)
		case r.Method == http.MethodGet && r.URL.Path == zonesPath:
			if r.URL.Query().Get("name") == zoneName {
				ok(w, `[{"id":"`+zoneID+`","name":"`+zoneName+`"}]`)
				return
			}
			ok(w, `[]`)
		case r.Method == http.MethodPut && r.URL.Path == domainsPath:
			var d map[string]any
			_ = json.NewDecoder(r.Body).Decode(&d)
			f.domains = append(f.domains, d)
			f.order = append(f.order, r.URL.Path)
			ok(w, `{}`)
		case r.URL.Path == httpsPath:
			f.zoneSetting(w, r, &f.zoneHTTPS, "off")
		case r.URL.Path == minTLSPath:
			f.zoneSetting(w, r, &f.zoneMinTLS, "1.0")
		case r.Method == http.MethodGet && r.URL.Path == settingsPath:
			if f.settings == "" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, `{"success":false,"errors":[{"code":10007,"message":"workers.api.error.script_not_found"}],"result":null}`)
				return
			}
			ok(w, f.settings)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func ok(w http.ResponseWriter, result string) {
	_, _ = io.WriteString(w, `{"success":true,"errors":[],"result":`+result+`}`)
}

type formPart struct {
	name string
	body []byte
}

func parts(t *testing.T, r *http.Request) []formPart {
	t.Helper()
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		t.Fatalf("content type: %v", err)
	}
	mr := multipart.NewReader(r.Body, params["boundary"])
	var out []formPart
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatalf("part: %v", err)
		}
		body, _ := io.ReadAll(p)
		out = append(out, formPart{name: p.FormName(), body: body})
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if strings.Contains(s, want) {
			return true
		}
	}
	return false
}
