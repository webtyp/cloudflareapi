package cloudflareapi

import (
	"encoding/json"
	"fmt"
	"net/url"
)

const (
	d1ByNamePattern = "/accounts/%s/d1/database?name=%s"
	d1CreatePattern = "/accounts/%s/d1/database"
	r2BucketPattern = "/accounts/%s/r2/buckets/%s"
	r2CreatePattern = "/accounts/%s/r2/buckets"
	createNameField = "name"
)

// D1DatabaseID returns the id of the account's D1 database named exactly name; found is false when there is none.
func (c *Client) D1DatabaseID(accountID, name string) (id string, found bool, err error) {
	answer, err := c.Get(fmt.Sprintf(d1ByNamePattern, accountID, url.QueryEscape(name)))
	if err != nil {
		return "", false, fmt.Errorf("look up D1 database %s: %w", name, err)
	}
	var databases []struct {
		UUID string `json:"uuid"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(answer, &databases); err != nil {
		return "", false, fmt.Errorf("D1 lookup answer: %w", err)
	}
	for _, db := range databases {
		if db.Name == name {
			return db.UUID, true, nil
		}
	}
	return "", false, nil
}

// CreateD1Database creates the D1 database name in the account.
func (c *Client) CreateD1Database(accountID, name string) error {
	return c.createNamed(fmt.Sprintf(d1CreatePattern, accountID), name)
}

// R2BucketExists reports whether the account holds the R2 bucket name.
func (c *Client) R2BucketExists(accountID, name string) (bool, error) {
	_, err := c.Get(fmt.Sprintf(r2BucketPattern, accountID, url.PathEscape(name)))
	if err == nil {
		return true, nil
	}
	if IsNotFound(err) {
		return false, nil
	}
	return false, fmt.Errorf("look up R2 bucket %s: %w", name, err)
}

// CreateR2Bucket creates the R2 bucket name in the account.
func (c *Client) CreateR2Bucket(accountID, name string) error {
	return c.createNamed(fmt.Sprintf(r2CreatePattern, accountID), name)
}

// EnsureR2Bucket creates the R2 bucket name when the account does not hold it yet.
func (c *Client) EnsureR2Bucket(accountID, name string) error {
	exists, err := c.R2BucketExists(accountID, name)
	if err != nil || exists {
		return err
	}
	return c.CreateR2Bucket(accountID, name)
}

func (c *Client) createNamed(path, name string) error {
	body, err := json.Marshal(map[string]string{createNameField: name})
	if err != nil {
		return err
	}
	_, err = c.Post(path, body)
	return err
}
