package tests

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"webtyp.com/cloudflareapi"
)

func TestAssetHash_IsTheTruncatedSHA256OfBase64AndExtension(t *testing.T) {
	content := []byte("<h1>hello</h1>")
	sum := sha256.Sum256([]byte(base64.StdEncoding.EncodeToString(content) + "html"))
	want := hex.EncodeToString(sum[:])[:32]
	if got := cloudflareapi.AssetHash(content, "html"); got != want {
		t.Fatalf("AssetHash = %q, want %q", got, want)
	}
}

func TestUploadAssets_EachBucketGoesUpWithTheSessionTokenAndTheLastTokenWins(t *testing.T) {
	a := cloudflareapi.File{Path: "a.txt", Content: []byte("a")}
	b := cloudflareapi.File{Path: "b.txt", Content: []byte("b")}
	hashA, hashB := cloudflareapi.AssetHash(a.Content, "txt"), cloudflareapi.AssetHash(b.Content, "txt")
	var uploads int
	var auth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/assets-upload-session"):
			ok(w, `{"jwt":"session-jwt","buckets":[["`+hashA+`"],["`+hashB+`"]]}`)
		case r.URL.Path == uploadPath:
			uploads++
			auth = append(auth, r.Header.Get(headerAuthorize))
			if uploads == 1 {
				ok(w, `{"jwt":"completion-jwt-1"}`)
				return
			}
			ok(w, `{"jwt":"completion-jwt-2"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	token, err := cloudflareapi.New(apiToken).WithBaseURL(srv.URL).UploadAssets(accountID, workerName, []cloudflareapi.File{a, b})
	if err != nil {
		t.Fatalf("UploadAssets: %v", err)
	}
	if uploads != 2 || token != "completion-jwt-2" {
		t.Fatalf("uploads %d, token %q: want one upload per bucket and the last token", uploads, token)
	}
	for _, h := range auth {
		if h != "Bearer session-jwt" {
			t.Fatalf("bucket uploaded with %q, want the session token", h)
		}
	}
}
