package cloudflareapi

import (
	"encoding/json"
	"fmt"
)

const (
	zoneSettingPattern = "/zones/%s/settings/%s"
	alwaysUseHTTPS     = "always_use_https"
	minTLSVersion      = "min_tls_version"
	settingOn          = "on"
	tls12              = "1.2"
	tls13              = "1.3"
)

// serveOnlyOverHTTPS closes what Cloudflare leaves open in a new zone: plain HTTP is redirected to HTTPS and TLS below
// 1.2 is refused. A zone already that strict, or stricter, is not written to. Both settings belong to the whole zone.
func (c *Client) serveOnlyOverHTTPS(zoneID string) error {
	if err := c.requireZoneSetting(zoneID, alwaysUseHTTPS, settingOn); err != nil {
		return err
	}
	return c.requireZoneSetting(zoneID, minTLSVersion, tls12, tls13)
}

// requireZoneSetting leaves the setting as it is when it already holds want or one of alsoSafe, and writes want otherwise.
func (c *Client) requireZoneSetting(zoneID, setting, want string, alsoSafe ...string) error {
	path := fmt.Sprintf(zoneSettingPattern, zoneID, setting)
	answer, err := c.Get(path)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrHTTPSNotEnforced, err)
	}
	var current struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(answer, &current); err != nil {
		return fmt.Errorf("%w: %s answer: %w", ErrHTTPSNotEnforced, setting, err)
	}
	for _, safe := range append(alsoSafe, want) {
		if current.Value == safe {
			return nil
		}
	}
	current.Value = want
	body, err := json.Marshal(current)
	if err != nil {
		return err
	}
	if _, err := c.Patch(path, body); err != nil {
		return fmt.Errorf("%w: %w", ErrHTTPSNotEnforced, err)
	}
	return nil
}
