package tests

import (
	"errors"
	"slices"
	"testing"

	"webtyp.com/cloudflareapi"
)

func attach(t *testing.T, fake *fakeCloudflare) error {
	t.Helper()
	_, err := cloudflareapi.New(apiToken).WithBaseURL(fake.server(t).URL).AttachDomain(accountID, workerName, zoneName)
	return err
}

func TestAttachDomain_MakesTheZoneHTTPSOnlyBeforeServing(t *testing.T) {
	fake := &fakeCloudflare{}
	if err := attach(t, fake); err != nil {
		t.Fatalf("AttachDomain: %v", err)
	}
	if fake.zoneHTTPS != "on" || fake.zoneMinTLS != "1.2" {
		t.Fatalf("zone: always_use_https %q, min_tls_version %q; want on and 1.2", fake.zoneHTTPS, fake.zoneMinTLS)
	}
	if want := []string{httpsPath, minTLSPath, domainsPath}; !slices.Equal(fake.order, want) {
		t.Fatalf("order = %v, want the zone closed before the domain serves: %v", fake.order, want)
	}
}

func TestAttachDomain_KeepsASafeOrStricterZone(t *testing.T) {
	for _, tls := range []string{"1.2", "1.3"} {
		fake := &fakeCloudflare{zoneHTTPS: "on", zoneMinTLS: tls}
		if err := attach(t, fake); err != nil {
			t.Fatalf("AttachDomain: %v", err)
		}
		if want := []string{domainsPath}; !slices.Equal(fake.order, want) || fake.zoneMinTLS != tls {
			t.Fatalf("minimum TLS %s: writes = %v, now %s; want the settings untouched", tls, fake.order, fake.zoneMinTLS)
		}
	}
}

func TestAttachDomain_RefusesToServeWhenTheZoneCannotBeSecured(t *testing.T) {
	fake := &fakeCloudflare{zoneLocked: true}
	err := attach(t, fake)
	if !errors.Is(err, cloudflareapi.ErrHTTPSNotEnforced) || !cloudflareapi.HasStatus(err, 403) {
		t.Fatalf("err = %v, want ErrHTTPSNotEnforced keeping the 403", err)
	}
	if len(fake.domains) != 0 {
		t.Fatalf("the domain was attached to an open zone: %v", fake.domains)
	}
}
