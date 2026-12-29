package cloudflareapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	zonesByNamePattern     = "/zones?name=%s&account.id=%s"
	workerDomainsPattern   = "/accounts/%s/workers/domains"
	workerSubdomainPattern = "/accounts/%s/workers/scripts/%s/subdomain"
	accountSubdomainPath   = "/accounts/%s/workers/subdomain"
	productionEnvironment  = "production"
	workersDevHost         = "workers.dev"
)

var (
	// ErrNoZone is returned when no zone of the account holds the hostname.
	ErrNoZone = errors.New("cloudflareapi: no zone in the account holds the hostname")
	// ErrHTTPSNotEnforced is returned when a zone cannot be made HTTPS-only, so no domain of it is served.
	ErrHTTPSNotEnforced = errors.New("cloudflareapi: the zone could not be limited to HTTPS with TLS 1.2 or newer, so the domain was not attached: grant the API token \"Zone → Zone Settings → Edit\"")
	// ErrNoWorkersDevSubdomain is returned when the account has not chosen its workers.dev subdomain yet.
	ErrNoWorkersDevSubdomain = errors.New("cloudflareapi: the account has no workers.dev subdomain")
)

// workerDomain is the body that serves a hostname with a Worker.
type workerDomain struct {
	Environment            string `json:"environment"`
	Hostname               string `json:"hostname"`
	Service                string `json:"service"`
	ZoneID                 string `json:"zone_id"`
	OverrideExistingOrigin bool   `json:"override_existing_origin,omitempty"`
}

// ZoneOf returns the id of the account's zone that holds hostname: the longest zone name hostname ends with, so
// multi-label public suffixes ("example.co.uk") need no suffix list. ErrNoZone when none holds it.
func (c *Client) ZoneOf(accountID, hostname string) (string, error) {
	labels := strings.Split(strings.TrimSuffix(hostname, "."), ".")
	for i := 0; i+1 < len(labels); i++ {
		candidate := strings.Join(labels[i:], ".")
		answer, err := c.Get(fmt.Sprintf(zonesByNamePattern, url.QueryEscape(candidate), url.QueryEscape(accountID)))
		if err != nil {
			return "", err
		}
		var zones []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if err := json.Unmarshal(answer, &zones); err != nil {
			return "", fmt.Errorf("zones answer: %w", err)
		}
		for _, z := range zones {
			if z.Name == candidate {
				return z.ID, nil
			}
		}
	}
	return "", fmt.Errorf("%w: %s", ErrNoZone, hostname)
}

// AttachDomain serves the Worker workerName on hostname (a Workers custom domain: Cloudflare creates its DNS record
// and certificate) and returns the id of the zone that holds it. The zone is limited to HTTPS with TLS 1.2 or newer
// first; when that cannot be done the hostname is not served and the error is ErrHTTPSNotEnforced.
func (c *Client) AttachDomain(accountID, workerName, hostname string) (string, error) {
	return c.attachDomain(accountID, workerName, hostname, false)
}

// attachDomain is AttachDomain; takeFromOtherWorker also moves a hostname another Worker serves (without it Cloudflare
// answers 409, code 100116).
func (c *Client) attachDomain(accountID, workerName, hostname string, takeFromOtherWorker bool) (string, error) {
	zoneID, err := c.ZoneOf(accountID, hostname)
	if err != nil {
		return "", err
	}
	if err := c.serveOnlyOverHTTPS(zoneID); err != nil {
		return "", err
	}
	body, err := json.Marshal(workerDomain{
		Environment:            productionEnvironment,
		Hostname:               hostname,
		Service:                workerName,
		ZoneID:                 zoneID,
		OverrideExistingOrigin: takeFromOtherWorker,
	})
	if err != nil {
		return "", err
	}
	if _, err := c.Put(fmt.Sprintf(workerDomainsPattern, accountID), body); err != nil {
		return "", err
	}
	return zoneID, nil
}

// WorkersDevSubdomain returns the account's workers.dev subdomain (the "name" in name.workers.dev).
func (c *Client) WorkersDevSubdomain(accountID string) (string, error) {
	answer, err := c.Get(fmt.Sprintf(accountSubdomainPath, accountID))
	if err != nil {
		if IsNotFound(err) {
			return "", ErrNoWorkersDevSubdomain
		}
		return "", err
	}
	var result struct {
		Subdomain string `json:"subdomain"`
	}
	if err := json.Unmarshal(answer, &result); err != nil {
		return "", fmt.Errorf("workers.dev subdomain answer: %w", err)
	}
	if result.Subdomain == "" {
		return "", ErrNoWorkersDevSubdomain
	}
	return result.Subdomain, nil
}

// ServeOnWorkersDev turns on the Worker's workers.dev address and returns it (https://worker.account.workers.dev).
func (c *Client) ServeOnWorkersDev(accountID, workerName string) (string, error) {
	subdomain, err := c.WorkersDevSubdomain(accountID)
	if err != nil {
		return "", err
	}
	if _, err := c.Post(fmt.Sprintf(workerSubdomainPattern, accountID, workerName), []byte(`{"enabled":true}`)); err != nil {
		return "", err
	}
	return fmt.Sprintf("https://%s.%s.%s", workerName, subdomain, workersDevHost), nil
}
