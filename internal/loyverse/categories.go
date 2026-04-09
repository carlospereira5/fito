package loyverse

import (
	"context"
	"net/http"
	"net/url"
)

// GetAllCategories obtiene todas las categorías de productos manejando paginación.
func (c *Client) GetAllCategories(ctx context.Context) ([]Category, error) {
	c.logger.Info("Fetching all categories", "component", "loyverse")
	var all []Category
	cursor := ""
	for {
		params := url.Values{"limit": {"250"}}
		if cursor != "" {
			params.Set("cursor", cursor)
		}

		req, err := c.buildRequest(ctx, http.MethodGet, "/categories", nil, params)
		if err != nil {
			return nil, err
		}

		var resp CategoriesResponse
		if err := c.do(req, &resp); err != nil {
			return nil, err
		}

		all = append(all, resp.Categories...)
		if resp.Cursor == "" {
			break
		}
		cursor = resp.Cursor
	}

	if len(all) == 0 {
		c.logger.Warn("No categories returned from Loyverse", "component", "loyverse")
	} else {
		c.logger.Info("Categories fetched", "component", "loyverse", "count", len(all))
	}
	return all, nil
}
