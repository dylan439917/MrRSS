package freshrss

import (
	"context"
	"encoding/json"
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
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "OK" {
		return fmt.Errorf("%w (HTTP %d)", ErrServerRejected, resp.StatusCode)
	}
	return nil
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
			folders = append(folders, Folder{ID: tag.ID, Name: name})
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
