package zinnapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

// Site reads one site.
func (c *Client) Site(ctx context.Context, siteID string) (*Site, error) {
	var out Site
	err := c.Do(ctx, http.MethodGet, "/v1/sites/"+url.PathEscape(siteID), nil, nil, &out)
	return &out, err
}

// CreateSite orders a site. The API provisions it asynchronously: the returned site may still be
// provisioning, and the call bills the organisation's subscription exactly as the dashboard does.
func (c *Client) CreateSite(ctx context.Context, w SiteCreate) (*Site, error) {
	var out Site
	err := c.Do(ctx, http.MethodPost, "/v1/sites", nil, w, &out)
	return &out, err
}

// RenameSite changes a site's display name.
func (c *Client) RenameSite(ctx context.Context, siteID string, w SiteRename) (*Site, error) {
	var out Site
	err := c.Do(ctx, http.MethodPatch, "/v1/sites/"+url.PathEscape(siteID), nil, w, &out)
	return &out, err
}

// DeleteSite schedules a site's deletion (the API keeps it recoverable for its grace period);
// confirmDomain is the site's primary domain, which the API requires. A site already gone is
// not an error.
func (c *Client) DeleteSite(ctx context.Context, siteID, confirmDomain string) error {
	body := map[string]string{"confirm_domain": confirmDomain}
	err := c.Do(ctx, http.MethodDelete, "/v1/sites/"+url.PathEscape(siteID), nil, body, nil)
	if NotFound(err) {
		return nil
	}
	return err
}

// ConnectDomain attaches a domain the organisation already owns elsewhere.
func (c *Client) ConnectDomain(ctx context.Context, w DomainConnectRequest) (*Domain, error) {
	var out Domain
	err := c.Do(ctx, http.MethodPost, "/v1/domains/connect", nil, w, &out)
	return &out, err
}

// DisconnectDomain detaches a connected domain; a domain already gone is not an error.
func (c *Client) DisconnectDomain(ctx context.Context, domainID string) error {
	err := c.Do(ctx, http.MethodDelete, "/v1/domains/"+url.PathEscape(domainID)+"/disconnect", nil, nil, nil)
	if NotFound(err) {
		return nil
	}
	return err
}

// Mailboxes lists a mail service's mailboxes.
func (c *Client) Mailboxes(ctx context.Context, mailServiceID string) ([]Mailbox, error) {
	path := "/v1/mail/services/" + url.PathEscape(mailServiceID) + "/mailboxes"
	return pages(ctx, c, path, nil, func(b []byte) ([]Mailbox, PageMeta, error) {
		var p MailboxList
		err := json.Unmarshal(b, &p)
		return p.Data, p.Page, err
	})
}

// Mailbox finds one mailbox by id (the API has no single-mailbox GET), or a 404 Error.
func (c *Client) Mailbox(ctx context.Context, mailServiceID, mailboxID string) (*Mailbox, error) {
	boxes, err := c.Mailboxes(ctx, mailServiceID)
	if err != nil {
		return nil, err
	}
	for i := range boxes {
		if boxes[i].ID == mailboxID {
			return &boxes[i], nil
		}
	}
	return nil, &Error{Status: http.StatusNotFound, Body: "mailbox " + mailboxID + " not found"}
}

// CreateMailbox creates a mailbox; the response carries the password once, never again.
func (c *Client) CreateMailbox(ctx context.Context, mailServiceID string, w MailboxCreate) (*MailboxCreated, error) {
	var out MailboxCreated
	err := c.Do(ctx, http.MethodPost, "/v1/mail/services/"+url.PathEscape(mailServiceID)+"/mailboxes", nil, w, &out)
	return &out, err
}

// UpdateMailbox changes quota and the send and receive switches.
func (c *Client) UpdateMailbox(ctx context.Context, mailboxID string, w MailboxUpdate) (*Mailbox, error) {
	var out Mailbox
	err := c.Do(ctx, http.MethodPut, "/v1/mail/mailboxes/"+url.PathEscape(mailboxID), nil, w, &out)
	return &out, err
}

// DeleteMailbox deletes a mailbox; one already gone is not an error.
func (c *Client) DeleteMailbox(ctx context.Context, mailboxID string) error {
	err := c.Do(ctx, http.MethodDelete, "/v1/mail/mailboxes/"+url.PathEscape(mailboxID), nil, nil, nil)
	if NotFound(err) {
		return nil
	}
	return err
}
