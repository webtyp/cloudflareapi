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

// A photo published without an extension (img/<id>) is served as the image it is, read from its first bytes; a
// file with an extension keeps the type of its extension.
func TestFileContentType_ReadsTheTypeOfAFileWithoutExtension(t *testing.T) {
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10, 'J', 'F', 'I', 'F', 0}
	cases := []struct {
		file cloudflareapi.File
		want string
	}{
		{cloudflareapi.File{Path: "img/1798095698743070013", Content: jpeg}, "image/jpeg"},
		{cloudflareapi.File{Path: "style.css", Content: []byte("body{}")}, "text/css"},
		{cloudflareapi.File{Path: "icon-512.png", Content: jpeg}, "image/png"},
	}
	for _, c := range cases {
		if got := c.file.ContentType(); got != c.want {
			t.Errorf("%s: ContentType() = %q, want %q", c.file.Path, got, c.want)
		}
	}
}

// Cloudflare keeps the type a hash was first uploaded with, so a photo without an extension is identified by the type
// read from its bytes: once served as a download, it goes up again as the image it is.
func TestUploadAssets_AFileWithoutExtensionIsIdentifiedByItsType(t *testing.T) {
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10, 'J', 'F', 'I', 'F', 0}
	fake := &fakeCloudflare{askNone: true}
	srv := fake.server(t)
	defer srv.Close()

	photo := cloudflareapi.File{Path: "img/1798095698743070013", Content: jpeg}
	if _, err := cloudflareapi.New(apiToken).WithBaseURL(srv.URL).UploadAssets(accountID, workerName, []cloudflareapi.File{photo}); err != nil {
		t.Fatalf("UploadAssets: %v", err)
	}
	got := fake.manifest["/img/1798095698743070013"]["hash"]
	if want := cloudflareapi.AssetHash(jpeg, "image/jpeg"); got != want {
		t.Fatalf("manifest hash %v, want %q (content plus its detected type)", got, want)
	}
}
