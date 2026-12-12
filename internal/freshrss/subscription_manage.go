package freshrss

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Folder is a category on the reader server. Google Reader calls categories
// and article labels both "tags"; only folders hold subscriptions.
type Folder struct {
	ID   string `json:"id"`   // user/-/label/<name>
	Name string `json:"name"` // <name>
	// Default marks the server's default category, named in the account's
	// language ("未分类" in Chinese).
	Default bool `json:"default,omitempty"`
}

// ErrServerRejected reports a write the server refused. FreshRSS answers
// such requests with HTTP 400 and no reason.
var ErrServerRejected = errors.New("the reader server rejected the change")

const labelPrefix = "/label/"

// folderID returns the stream ID FreshRSS uses for a category name.
func folderID(name string) string {
	return "user/-/label/" + name
}

func folderName(id string) string {
	if i := strings.Index(id, labelPrefix); i >= 0 {
		return id[i+len(labelPrefix):]
	}
	return ""
}

// postWrite sends a write request. Success needs HTTP 200 and the body "OK":
// FreshRSS also answers "OK" to requests it ignored, so callers must still
// read the result back from the server.
func (c *Client) postWrite(ctx context.Context, path string, form url.Values) error {
	if c.authToken == "" {
		return fmt.Errorf("not authenticated")
	}
	token, err := c.GetToken(ctx)
	if err != nil {
		return fmt.Errorf("get token: %w", err)
	}
	form.Set("T", strings.TrimSpace(token))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "GoogleLogin auth="+c.authToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode == http.StatusOK && strings.TrimSpace(string(body)) == "OK":
		return nil
	case resp.StatusCode == http.StatusOK, resp.StatusCode >= 400 && resp.StatusCode < 500 &&
		resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusTooManyRequests &&
		resp.StatusCode != http.StatusRequestTimeout:
		// The request itself was refused; sending it again will not help.
		return fmt.Errorf("%w (HTTP %d)", ErrServerRejected, resp.StatusCode)
	default:
		// Server trouble, rate limiting or an expired session: worth retrying.
		return fmt.Errorf("the server answered HTTP %d", resp.StatusCode)
	}
}

// ListFolders returns the server's categories, including empty ones, and
// leaves out article labels and states.
func (c *Client) ListFolders(ctx context.Context) ([]Folder, error) {
	if c.authToken == "" {
		return nil, fmt.Errorf("not authenticated")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/reader/api/0/tag/list?output=json", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "GoogleLogin auth="+c.authToken)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("categories request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("categories request failed with status %d", resp.StatusCode)
	}
	var result struct {
		Tags []struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		} `json:"tags"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode categories response: %w", err)
	}
	folders := []Folder{}
	for _, tag := range result.Tags {
		if tag.Type != "folder" {
			continue
		}
		if name := folderName(tag.ID); name != "" {
			folders = append(folders, Folder{ID: tag.ID, Name: name, Default: isDefaultCategory(name)})
		}
	}
	return folders, nil
}

// SubscribeToFeed subscribes to a feed. title and category are optional; an
// unknown category is created by the server. The server does not return the
// new subscription's ID: read the subscription list afterwards.
func (c *Client) SubscribeToFeed(ctx context.Context, feedURL, title, category string) error {
	form := url.Values{}
	form.Set("ac", "subscribe")
	form.Set("s", "feed/"+feedURL)
	if title != "" {
		form.Set("t", title)
	}
	if category != "" {
		form.Set("a", folderID(category))
	}
	return c.postWrite(ctx, "/reader/api/0/subscription/edit", form)
}

// Unsubscribe removes a subscription by its server ID ("feed/12"). The server
// also deletes the feed's articles and favorites.
func (c *Client) Unsubscribe(ctx context.Context, streamID string) error {
	if !strings.HasPrefix(streamID, "feed/") || len(streamID) == len("feed/") {
		return fmt.Errorf("invalid subscription id %q", streamID)
	}
	form := url.Values{}
	form.Set("ac", "unsubscribe")
	form.Set("s", streamID)
	return c.postWrite(ctx, "/reader/api/0/subscription/edit", form)
}

// DeleteFolder deletes a category; its subscriptions move to the default
// category and keep their articles.
func (c *Client) DeleteFolder(ctx context.Context, name string) error {
	if name == "" {
		return fmt.Errorf("category name is required")
	}
	form := url.Values{}
	form.Set("s", folderID(name))
	return c.postWrite(ctx, "/reader/api/0/disable-tag", form)
}

// SubscriptionEdit changes a subscription's title and/or category.
type SubscriptionEdit struct {
	StreamID string // feed/<n>
	// Title is applied when non-empty; the server cannot clear a title.
	Title string
	// MoveTo is the target category when Move is set; empty moves the
	// subscription to the default category.
	Move   bool
	MoveTo string
	// From is the current category, needed to move to the default category.
	From string
}

// EditSubscription renames and/or moves a subscription. FreshRSS creates an
// unknown target category.
func (c *Client) EditSubscription(ctx context.Context, edit SubscriptionEdit) error {
	if !strings.HasPrefix(edit.StreamID, "feed/") || len(edit.StreamID) == len("feed/") {
		return fmt.Errorf("invalid subscription id %q", edit.StreamID)
	}
	form := url.Values{}
	form.Set("ac", "edit")
	form.Set("s", edit.StreamID)
	if edit.Title != "" {
		form.Set("t", edit.Title)
	}
	if edit.Move {
		if edit.MoveTo != "" {
			form.Set("a", folderID(edit.MoveTo))
		} else {
			// FreshRSS moves a subscription to its default category when it
			// is only removed from one.
			from := edit.From
			if from == "" {
				from = "Uncategorized"
			}
			form.Set("r", folderID(from))
		}
	}
	return c.postWrite(ctx, "/reader/api/0/subscription/edit", form)
}

// RenameFolder renames a category. FreshRSS answers "OK" without renaming
// when the new name is taken, so callers must read the result back.
func (c *Client) RenameFolder(ctx context.Context, from, to string) error {
	if from == "" || to == "" {
		return fmt.Errorf("category names are required")
	}
	form := url.Values{}
	form.Set("s", folderID(from))
	form.Set("dest", folderID(to))
	return c.postWrite(ctx, "/reader/api/0/rename-tag", form)
}

// ExportedFeedURLs returns the feed addresses in the server's OPML export.
// Unlike the subscription list, the export includes feeds FreshRSS hides, so
// a feed missing from both is no longer subscribed. Anything but a complete
// OPML document is an error.
func (c *Client) ExportedFeedURLs(ctx context.Context) ([]string, error) {
	if c.authToken == "" {
		return nil, fmt.Errorf("not authenticated")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/reader/api/0/subscription/export", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "GoogleLogin auth="+c.authToken)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("export request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("export request failed with status %d", resp.StatusCode)
	}
	type outline struct {
		XMLURL   string    `xml:"xmlUrl,attr"`
		Outlines []outline `xml:"outline"`
	}
	var doc struct {
		XMLName xml.Name `xml:"opml"`
		Body    *struct {
			Outlines []outline `xml:"outline"`
		} `xml:"body"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode export: %w", err)
	}
	if doc.Body == nil {
		return nil, fmt.Errorf("the export has no body")
	}
	urls := []string{}
	var walk func([]outline)
	walk = func(items []outline) {
		for _, item := range items {
			if item.XMLURL != "" {
				urls = append(urls, item.XMLURL)
			}
			walk(item.Outlines)
		}
	}
	walk(doc.Body.Outlines)
	return urls, nil
}
