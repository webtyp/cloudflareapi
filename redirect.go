package cloudflareapi

import (
	"encoding/json"
	"fmt"
)

// redirectWorkerSuffix names the Worker that redirects a site's other hostnames, beside the site's own Worker.
const redirectWorkerSuffix = "-redirect"

const (
	redirectModule  = "redirect.js"
	redirectPattern = `export default {
  fetch(request) {
    const url = new URL(request.url);
    url.protocol = "https:";
    url.host = %s;
    return Response.redirect(url.toString(), 301);
  },
};
`
)

// redirectDomains serves site.RedirectedDomains with a small Worker that answers every request with a permanent
// redirect to the same path on the site's first domain. It is a second Worker, not a zone redirect rule, so the token
// that publishes the site needs no other permission, and the site's own Worker stays without code.
func (c *Client) redirectDomains(site StaticSite) error {
	if len(site.RedirectedDomains) == 0 {
		return nil
	}
	target, err := json.Marshal(site.Domains[0]) // a JSON string is a JavaScript string
	if err != nil {
		return err
	}
	worker := site.WorkerName + redirectWorkerSuffix
	err = c.UploadWorker(site.AccountID, worker, Worker{
		CompatibilityDate: StaticSiteCompatibilityDate,
		MainModule:        redirectModule,
		Modules:           []Module{{Name: redirectModule, Content: fmt.Appendf(nil, redirectPattern, target)}},
		Message:           site.Message,
	})
	if err != nil {
		return err
	}
	for _, hostname := range site.RedirectedDomains {
		// The hostname may still be served by the site's own Worker, from before it was redirected.
		if _, err := c.attachDomain(site.AccountID, worker, hostname, true); err != nil {
			return err
		}
	}
	return nil
}
