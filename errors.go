package cloudflareapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// bodyExcerptLimit is how much of an unreadable answer an APIError keeps.
const bodyExcerptLimit = 500

// APIError is a request the Cloudflare API refused, or answered with something that is not its JSON envelope.
type APIError struct {
	Status  int           // HTTP status
	Code    int           // first code in Details, 0 when there is none
	Message string        // every detail joined, readable
	Details []ErrorDetail // the envelope's errors
	Body    string        // start of the raw answer, when it was not the envelope
	Request string        // method and path that failed
}

// ErrorDetail is one entry of the envelope's errors.
type ErrorDetail struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *APIError) Error() string {
	if len(e.Details) > 0 {
		return fmt.Sprintf("Cloudflare API %s → HTTP %d: %s", e.Request, e.Status, e.Message)
	}
	return fmt.Sprintf("Cloudflare API %s → HTTP %d, body: %s", e.Request, e.Status, e.Body)
}

// IsNotFound reports whether err is an APIError with HTTP 404.
func IsNotFound(err error) bool {
	return HasStatus(err, http.StatusNotFound)
}

// HasStatus reports whether err is an APIError with the given HTTP status.
func HasStatus(err error, status int) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == status
}

type envelope struct {
	Success bool            `json:"success"`
	Errors  []ErrorDetail   `json:"errors"`
	Result  json.RawMessage `json:"result"`
}

func readAnswer(method, path string, resp *http.Response) ([]byte, error) {
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read Cloudflare answer: %w", err)
	}
	request := method + " " + path
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, &APIError{Status: resp.StatusCode, Request: request, Body: excerpt(string(data))}
	}
	if !env.Success || resp.StatusCode >= http.StatusBadRequest {
		apiErr := &APIError{Status: resp.StatusCode, Details: env.Errors, Request: request, Body: excerpt(string(data))}
		if len(env.Errors) > 0 {
			apiErr.Code = env.Errors[0].Code
			messages := make([]string, 0, len(env.Errors))
			for _, d := range env.Errors {
				messages = append(messages, fmt.Sprintf("%s (code: %d)", d.Message, d.Code))
			}
			apiErr.Message = strings.Join(messages, ", ")
		}
		return nil, apiErr
	}
	return env.Result, nil
}

func excerpt(s string) string {
	if len(s) <= bodyExcerptLimit {
		return s
	}
	return s[:bodyExcerptLimit] + "..."
}
