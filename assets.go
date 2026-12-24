package cloudflareapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"path"
	"strings"
)

// File is one file of a static site, in memory. Path is relative to the site root, with or without a leading slash.
type File struct {
	Path    string
	Content []byte
}

const (
	assetHashLength   = 32 // the API accepts 2 to 32 hex characters, never a full SHA-256
	uploadPathPattern = "/accounts/%s/workers/assets/upload?base64=true"
	sessionPattern    = "/accounts/%s/workers/scripts/%s/assets-upload-session"
)

var (
	// ErrNoFiles is returned when a site has no file to upload.
	ErrNoFiles = errors.New("cloudflareapi: the site has no files")
	// ErrDuplicatePath is returned when two files share a path.
	ErrDuplicatePath = errors.New("cloudflareapi: two files share a path")
	// ErrNoCompletionToken is returned when every bucket went up but the API never handed back the completion token.
	ErrNoCompletionToken = errors.New("cloudflareapi: files uploaded but no completion token received")
)

type assetEntry struct {
	Hash string `json:"hash"`
	Size int    `json:"size"`
}

// AssetHash is the hash the API identifies a file by: sha256 of its base64 content plus its extension (without the
// dot), hex, cut to 32 characters. Two files with the same bytes and extension share it, so they go up once.
func AssetHash(content []byte, extension string) string {
	encoded := base64.StdEncoding.EncodeToString(content)
	sum := sha256.Sum256([]byte(encoded + extension))
	return hex.EncodeToString(sum[:])[:assetHashLength]
}

func sitePath(p string) string {
	return "/" + strings.TrimPrefix(p, "/")
}

// hashSuffix is what AssetHash appends to f's content: its extension, or, for a file without one, the media type read
// from its bytes. The API keeps the type a hash was first uploaded with, so a type that changes must change the hash.
func (f File) hashSuffix() string {
	if extension := strings.TrimPrefix(path.Ext(f.Path), "."); extension != "" {
		return extension
	}
	return f.ContentType()
}

// UploadAssets sends the files a Worker will serve and returns the completion token that UploadWorker attaches to it
// (Worker.Assets.CompletionToken). Only the files the account does not already hold travel: the upload session
// answers with the missing hashes.
func (c *Client) UploadAssets(accountID, workerName string, files []File) (string, error) {
	if len(files) == 0 {
		return "", ErrNoFiles
	}
	manifest := make(map[string]assetEntry, len(files))
	byHash := make(map[string]File, len(files))
	for _, f := range files {
		p := sitePath(f.Path)
		if _, dup := manifest[p]; dup {
			return "", fmt.Errorf("%w: %s", ErrDuplicatePath, p)
		}
		hash := AssetHash(f.Content, f.hashSuffix())
		manifest[p] = assetEntry{Hash: hash, Size: len(f.Content)}
		byHash[hash] = f
	}
	payload, err := json.Marshal(map[string]any{"manifest": manifest})
	if err != nil {
		return "", err
	}
	answer, err := c.Post(fmt.Sprintf(sessionPattern, accountID, workerName), payload)
	if err != nil {
		return "", fmt.Errorf("asset upload session: %w", err)
	}
	var session struct {
		JWT     string     `json:"jwt"`
		Buckets [][]string `json:"buckets"`
	}
	if err := json.Unmarshal(answer, &session); err != nil {
		return "", fmt.Errorf("asset upload session answer: %w", err)
	}
	if len(session.Buckets) == 0 {
		return session.JWT, nil
	}
	uploader := c.WithToken(session.JWT)
	completion := ""
	for _, bucket := range session.Buckets {
		if len(bucket) == 0 {
			continue
		}
		token, err := uploader.uploadBucket(accountID, bucket, byHash)
		if err != nil {
			return "", err
		}
		if token != "" {
			completion = token
		}
	}
	if completion == "" {
		return "", ErrNoCompletionToken
	}
	return completion, nil
}

func (c *Client) uploadBucket(accountID string, bucket []string, byHash map[string]File) (string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, hash := range bucket {
		f, ok := byHash[hash]
		if !ok {
			return "", fmt.Errorf("cloudflareapi: the API asked for hash %s, which no file has", hash)
		}
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"`, hash))
		h.Set(headerContentType, f.ContentType())
		part, err := mw.CreatePart(h)
		if err != nil {
			return "", err
		}
		if _, err := part.Write([]byte(base64.StdEncoding.EncodeToString(f.Content))); err != nil {
			return "", err
		}
	}
	if err := mw.Close(); err != nil {
		return "", err
	}
	answer, err := c.PostMultipart(fmt.Sprintf(uploadPathPattern, accountID), &buf, mw.FormDataContentType())
	if err != nil {
		return "", fmt.Errorf("asset upload: %w", err)
	}
	var result struct {
		JWT string `json:"jwt"`
	}
	if len(answer) > 0 {
		if err := json.Unmarshal(answer, &result); err != nil {
			return "", fmt.Errorf("asset upload answer: %w", err)
		}
	}
	return result.JWT, nil
}

// ContentType is the media type f is uploaded and served with: by its extension, or, for a file without one (a
// photo published at img/<id>), read from its first bytes, so the browser gets image/jpeg and not a download.
func (f File) ContentType() string {
	switch strings.ToLower(path.Ext(f.Path)) {
	case "":
		return http.DetectContentType(f.Content)
	case ".html":
		return "text/html"
	case ".css":
		return "text/css"
	case ".js", ".mjs":
		return "application/javascript"
	case ".json":
		return "application/json"
	case ".txt":
		return "text/plain"
	case ".xml":
		return "application/xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	case ".ico":
		return "image/x-icon"
	case ".woff2":
		return "font/woff2"
	case ".wasm":
		return "application/wasm"
	default:
		return "application/octet-stream"
	}
}
