package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	maxListItems         = 10000
	maxCursorBytes       = 4096
	maxResourceBytes     = 8 << 20
	maxResourceURILength = 8192
	maxResourcePages     = 100
	resourceCursorPrefix = "yukino-page:"
)

type resourcePage struct {
	Items      []any  `json:"items"`
	NextCursor string `json:"nextCursor,omitempty"`
	templates  bool
	bytes      int
}

func (c *Client) resourceSession() (*mcp.ClientSession, error) {
	if c.config.Exposure == "hidden" || c.config.Exposure == "code-mode" {
		return nil, errors.New("MCP resource access unavailable")
	}
	session := c.currentSession()
	if session == nil {
		return nil, errors.New(MCPNotConnectedError)
	}
	return session, nil
}

func (c *Client) ListResourcePage(ctx context.Context, templates bool, cursor string, limit int) (resourcePage, error) {
	if limit < 1 || limit > maxListItems || len(cursor) > maxCursorBytes {
		return resourcePage{}, errors.New("invalid MCP pagination")
	}
	if err := ctx.Err(); err != nil {
		return resourcePage{}, err
	}
	session, err := c.resourceSession()
	if err != nil {
		return resourcePage{}, err
	}
	page := resourcePage{templates: templates, Items: []any{}}
	if strings.HasPrefix(cursor, resourceCursorPrefix) {
		c.mu.Lock()
		cached, ok := c.pages[cursor]
		if !ok || cached.templates != templates || session != c.session {
			c.mu.Unlock()
			return resourcePage{}, errors.New("expired or mismatched MCP cursor")
		}
		delete(c.pages, cursor)
		c.mu.Unlock()
		page = cached
	} else if templates {
		result, err := session.ListResourceTemplates(ctx, &mcp.ListResourceTemplatesParams{Cursor: cursor})
		if err != nil {
			return resourcePage{}, err
		}
		for _, item := range result.ResourceTemplates {
			page.Items = append(page.Items, item)
		}
		page.NextCursor = result.NextCursor
	} else {
		result, err := session.ListResources(ctx, &mcp.ListResourcesParams{Cursor: cursor})
		if err != nil {
			return resourcePage{}, err
		}
		for _, item := range result.Resources {
			page.Items = append(page.Items, item)
		}
		page.NextCursor = result.NextCursor
	}
	if err := ctx.Err(); err != nil {
		return resourcePage{}, err
	}
	if len(page.Items) > maxListItems || len(page.NextCursor) > maxCursorBytes || page.NextCursor != "" && page.NextCursor == cursor {
		return resourcePage{}, errors.New("invalid MCP resource page")
	}
	if page.bytes == 0 {
		data, err := json.Marshal(page.Items)
		if err != nil || len(data) > maxResourceBytes {
			return resourcePage{}, errors.New("oversized MCP resource page")
		}
		page.bytes = len(data)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != session {
		return resourcePage{}, errors.New(MCPNotConnectedError)
	}
	return c.splitPage(page, limit)
}

func (c *Client) splitPage(page resourcePage, limit int) (resourcePage, error) {
	if len(page.Items) <= limit {
		return page, nil
	}
	retained := page.bytes
	for _, p := range c.pages {
		retained += p.bytes
	}
	if len(c.pages) >= maxResourcePages || retained > maxResourceBytes {
		return resourcePage{}, errors.New("MCP resource cursor storage limit exceeded")
	}
	if c.pages == nil {
		c.pages = map[string]resourcePage{}
	}
	first := resourcePage{Items: page.Items[:limit:limit], NextCursor: resourceCursorPrefix + uuid.NewString()}
	page.Items = page.Items[limit:]
	c.pages[first.NextCursor] = page
	return first, nil
}
func (c *Client) ReadBoundedResource(ctx context.Context, uri string) (*mcp.ReadResourceResult, error) {
	if !validResourceURI(uri) {
		return nil, errors.New("A bounded non-Apps MCP resource URI is required")
	}
	session, err := c.resourceSession()
	if err != nil {
		return nil, err
	}
	result, err := c.ReadResource(ctx, uri)
	if err != nil {
		return nil, err
	}
	if c.currentSession() != session {
		return nil, errors.New(MCPNotConnectedError)
	}
	if result == nil || len(result.Contents) > 100 {
		return nil, errors.New("Too many MCP resource content entries")
	}
	total := 0
	for _, item := range result.Contents {
		if item == nil || !validResourceURI(item.URI) {
			return nil, errors.New("MCP Apps resources require the dedicated Apps host")
		}
		if item.Blob != nil && item.Text != "" {
			return nil, errors.New("Invalid MCP resource content")
		}
		total += len(item.Blob) + len(item.Text)
		if total > maxResourceBytes {
			return nil, errors.New("MCP resource exceeds total byte limit")
		}
	}
	return result, ctx.Err()
}
