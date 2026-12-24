// Package cloudflareapi calls the Cloudflare REST API with one API token: the requests, the answer envelope and its
// errors, uploading a static site's files from memory, uploading a Worker and attaching a domain to it.
//
//	client := cloudflareapi.New(token)
//	err := client.DeployStaticSite(cloudflareapi.StaticSite{AccountID: account, WorkerName: "my-site", Files: files})
package cloudflareapi

import (
	"bytes"
	"io"
	"net/http"
)

// DefaultBaseURL is the root of the Cloudflare REST API, version 4.
const DefaultBaseURL = "https://api.cloudflare.com/client/v4"

const (
	headerAuthorization = "Authorization"
	headerContentType   = "Content-Type"
	bearerPrefix        = "Bearer "
	contentTypeJSON     = "application/json"
)

// Client sends requests to the Cloudflare API with one token. Build it with New.
type Client struct {
	token   string
	baseURL string
	http    *http.Client
}

// New returns a client that authenticates every request with token against DefaultBaseURL.
func New(token string) *Client {
	return &Client{token: token, baseURL: DefaultBaseURL, http: http.DefaultClient}
}

// WithBaseURL returns a copy of the client that sends its requests to baseURL instead of DefaultBaseURL.
func (c *Client) WithBaseURL(baseURL string) *Client {
	copied := *c
	copied.baseURL = baseURL
	return &copied
}

// WithHTTPClient returns a copy of the client that sends its requests through hc.
func (c *Client) WithHTTPClient(hc *http.Client) *Client {
	copied := *c
	copied.http = hc
	return &copied
}

// WithToken returns a copy of the client that authenticates with token (an upload session hands out its own).
func (c *Client) WithToken(token string) *Client {
	copied := *c
	copied.token = token
	return &copied
}

// BaseURL is the API root the client sends its requests to.
func (c *Client) BaseURL() string { return c.baseURL }

// HTTPClient is the HTTP client the requests go through.
func (c *Client) HTTPClient() *http.Client { return c.http }

// Get sends a GET to path (relative to the API root) and returns the answer's result.
func (c *Client) Get(path string) ([]byte, error) {
	return c.send(http.MethodGet, path, nil, "")
}

// Post sends body as JSON to path and returns the answer's result.
func (c *Client) Post(path string, body []byte) ([]byte, error) {
	return c.send(http.MethodPost, path, bytes.NewReader(body), contentTypeJSON)
}

// Put sends body as JSON to path with PUT and returns the answer's result.
func (c *Client) Put(path string, body []byte) ([]byte, error) {
	return c.send(http.MethodPut, path, bytes.NewReader(body), contentTypeJSON)
}

// Patch sends body as JSON to path with PATCH and returns the answer's result.
func (c *Client) Patch(path string, body []byte) ([]byte, error) {
	return c.send(http.MethodPatch, path, bytes.NewReader(body), contentTypeJSON)
}

// Delete sends a DELETE to path and returns the answer's result.
func (c *Client) Delete(path string) ([]byte, error) {
	return c.send(http.MethodDelete, path, nil, "")
}

// PostMultipart sends a multipart body (contentType carries its boundary) to path.
func (c *Client) PostMultipart(path string, body io.Reader, contentType string) ([]byte, error) {
	return c.send(http.MethodPost, path, body, contentType)
}

// PutMultipart sends a multipart body (contentType carries its boundary) to path with PUT.
func (c *Client) PutMultipart(path string, body io.Reader, contentType string) ([]byte, error) {
	return c.send(http.MethodPut, path, body, contentType)
}

func (c *Client) send(method, path string, body io.Reader, contentType string) ([]byte, error) {
	req, err := http.NewRequest(method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set(headerAuthorization, bearerPrefix+c.token)
	if contentType != "" {
		req.Header.Set(headerContentType, contentType)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return readAnswer(method, path, resp)
}
