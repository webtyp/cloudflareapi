package cloudflareapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/textproto"
)

const (
	scriptPattern            = "/accounts/%s/workers/scripts/%s"
	settingsPattern          = "/accounts/%s/workers/scripts/%s/settings"
	contentTypeESModule      = "application/javascript+module"
	metadataPart             = "metadata"
	versionMessageAnnotation = "workers/message"
	bindingTypeText          = "plain_text"
	bindingTypeD1            = "d1"
	bindingTypeR2            = "r2_bucket"
	partDispositionNamed     = `form-data; name="%s"; filename="%s"`
)

// Worker is everything one upload of a Worker carries. A Worker without Modules serves only its assets.
type Worker struct {
	CompatibilityDate string   // e.g. "2026-01-01"
	MainModule        string   // name of the module that starts the Worker; empty without Modules
	Modules           []Module // the Worker's code; none for a static site
	Assets            *Assets  // the files it serves; nil for a Worker that is only code
	Bindings          []Binding
	Message           string // why this version exists, kept in the Worker's version history; may be empty
}

// Module is one ES module of a Worker.
type Module struct {
	Name    string
	Content []byte
}

// Assets attaches files uploaded with UploadAssets to the Worker and says how they are served.
type Assets struct {
	CompletionToken  string   // what UploadAssets returned
	HTMLHandling     string   // e.g. HTMLAutoTrailingSlash
	NotFoundHandling string   // e.g. NotFoundNone, NotFoundSinglePage, NotFound404Page
	RunWorkerFirst   []string // paths the Worker's code answers before the files; none (sent as false) for a static site
	Headers          string   // a _headers file, empty for Cloudflare's defaults
}

// Values the API accepts for Assets.HTMLHandling and Assets.NotFoundHandling.
const (
	HTMLAutoTrailingSlash = "auto-trailing-slash"
	NotFoundNone          = "none"
	NotFoundSinglePage    = "single-page-application"
	NotFound404Page       = "404-page"
)

// Binding is one value or resource the Worker reaches by name. Build it with TextBinding, D1Binding or R2Binding.
type Binding struct {
	kind     string
	name     string
	text     string
	database string
	bucket   string
}

// TextBinding gives the Worker a plain text value named name.
func TextBinding(name, value string) Binding {
	return Binding{kind: bindingTypeText, name: name, text: value}
}

// D1Binding gives the Worker the D1 database databaseID under name.
func D1Binding(name, databaseID string) Binding {
	return Binding{kind: bindingTypeD1, name: name, database: databaseID}
}

// R2Binding gives the Worker the R2 bucket bucketName under name.
func R2Binding(name, bucketName string) Binding {
	return Binding{kind: bindingTypeR2, name: name, bucket: bucketName}
}

// MarshalJSON writes the binding the way the API reads it.
func (b Binding) MarshalJSON() ([]byte, error) {
	out := struct {
		Type       string `json:"type"`
		Name       string `json:"name"`
		Text       string `json:"text,omitempty"`
		ID         string `json:"id,omitempty"`
		BucketName string `json:"bucket_name,omitempty"`
	}{Type: b.kind, Name: b.name, Text: b.text, ID: b.database, BucketName: b.bucket}
	return json.Marshal(out)
}

// UploadWorker uploads w as the Worker name and deploys it at once.
func (c *Client) UploadWorker(accountID, name string, w Worker) error {
	metadata := map[string]any{"compatibility_date": w.CompatibilityDate}
	if w.MainModule != "" {
		metadata["main_module"] = w.MainModule
	}
	if w.Assets != nil {
		// Cloudflare takes false or at least one path: an empty list is rejected (code 100335). false, sent always,
		// also clears paths a previous version had.
		var runWorkerFirst any = false
		if len(w.Assets.RunWorkerFirst) > 0 {
			runWorkerFirst = w.Assets.RunWorkerFirst
		}
		config := map[string]any{
			"html_handling":      w.Assets.HTMLHandling,
			"not_found_handling": w.Assets.NotFoundHandling,
			"run_worker_first":   runWorkerFirst,
		}
		if w.Assets.Headers != "" {
			config["_headers"] = w.Assets.Headers
		}
		metadata["assets"] = map[string]any{"jwt": w.Assets.CompletionToken, "config": config}
	}
	if len(w.Bindings) > 0 {
		metadata["bindings"] = w.Bindings
	}
	if w.Message != "" {
		metadata["annotations"] = map[string]string{versionMessageAnnotation: w.Message}
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField(metadataPart, string(metadataJSON)); err != nil {
		return err
	}
	for _, m := range w.Modules {
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", fmt.Sprintf(partDispositionNamed, m.Name, m.Name))
		h.Set(headerContentType, contentTypeESModule)
		part, err := mw.CreatePart(h)
		if err != nil {
			return err
		}
		if _, err := part.Write(m.Content); err != nil {
			return err
		}
	}
	if err := mw.Close(); err != nil {
		return err
	}
	_, err = c.PutMultipart(fmt.Sprintf(scriptPattern, accountID, name), &buf, mw.FormDataContentType())
	return err
}

// ReadTextBinding returns the plain text value named name of the deployed Worker workerName. found is false when the
// Worker does not exist or has no such value.
func (c *Client) ReadTextBinding(accountID, workerName, name string) (value string, found bool, err error) {
	answer, err := c.Get(fmt.Sprintf(settingsPattern, accountID, workerName))
	if err != nil {
		if IsNotFound(err) {
			return "", false, nil
		}
		return "", false, err
	}
	var settings struct {
		Bindings []struct {
			Type string `json:"type"`
			Name string `json:"name"`
			Text string `json:"text"`
		} `json:"bindings"`
	}
	if err := json.Unmarshal(answer, &settings); err != nil {
		return "", false, fmt.Errorf("worker settings answer: %w", err)
	}
	for _, b := range settings.Bindings {
		if b.Type == bindingTypeText && b.Name == name {
			return b.Text, true, nil
		}
	}
	return "", false, nil
}
