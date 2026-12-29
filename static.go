package cloudflareapi

import "errors"

// StaticSiteCompatibilityDate is the Workers runtime date a static site is deployed with. A Worker without code does
// not depend on runtime behaviour, so one fixed date serves every site.
const StaticSiteCompatibilityDate = "2026-01-01"

// ErrNoWorkerName is returned when a static site names no Worker.
var ErrNoWorkerName = errors.New("cloudflareapi: the static site names no Worker")

// StaticSite is a site made only of files, served by a Worker without code.
type StaticSite struct {
	AccountID  string
	WorkerName string   // the Worker that serves the files, created on the first deploy
	Files      []File   // every file of the site: the deploy replaces the previous set
	Domains    []string // hostnames that serve the site, e.g. "example.com", "www.example.com"; none serves it on workers.dev
	// RedirectedDomains only send their visitors to the same page of Domains[0], e.g. "www.example.com": one address
	// for the site, so search engines do not see it twice. Needs Domains.
	RedirectedDomains []string
	Bindings          []Binding // plain values the deploy leaves on the Worker, e.g. TextBinding("SITE_OWNER", "office")
	Message           string    // why this version exists, kept in the Worker's version history
}

// DeployStaticSite uploads the site's files (only those the account lacks travel), deploys them on the Worker and
// serves it on each of its domains, or on its workers.dev address when it has none. It returns the address the site
// answers at: https:// and the first domain, or the workers.dev address. Every previous version stays in the Worker's
// history.
func (c *Client) DeployStaticSite(site StaticSite) (string, error) {
	if site.WorkerName == "" {
		return "", ErrNoWorkerName
	}
	token, err := c.UploadAssets(site.AccountID, site.WorkerName, site.Files)
	if err != nil {
		return "", err
	}
	err = c.UploadWorker(site.AccountID, site.WorkerName, Worker{
		CompatibilityDate: StaticSiteCompatibilityDate,
		Assets: &Assets{
			CompletionToken:  token,
			HTMLHandling:     HTMLAutoTrailingSlash,
			NotFoundHandling: NotFoundNone,
		},
		Bindings: site.Bindings,
		Message:  site.Message,
	})
	if err != nil {
		return "", err
	}
	if len(site.Domains) == 0 {
		return c.ServeOnWorkersDev(site.AccountID, site.WorkerName)
	}
	for _, hostname := range site.Domains {
		if _, err := c.AttachDomain(site.AccountID, site.WorkerName, hostname); err != nil {
			return "", err
		}
	}
	if err := c.redirectDomains(site); err != nil {
		return "", err
	}
	return httpsPrefix + site.Domains[0], nil
}

const httpsPrefix = "https://"
