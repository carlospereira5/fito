package loyverse

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// GetAllReceipts obtiene todas las boletas en un rango de fechas.
func (c *Client) GetAllReceipts(ctx context.Context, since, until time.Time) ([]Receipt, error) {
	c.logger.Info("Fetching receipts", "component", "loyverse", "since", since.Format(time.RFC3339), "until", until.Format(time.RFC3339))

	var all []Receipt
	cursor := ""
	for {
		params := url.Values{
			"limit":          {"250"},
			"created_at_min": {c.formatDate(since)},
			"created_at_max": {c.formatDate(until)},
		}
		if cursor != "" {
			params.Set("cursor", cursor)
		}

		req, err := c.buildRequest(ctx, http.MethodGet, "/receipts", nil, params)
		if err != nil {
			return nil, err
		}

		var resp ReceiptsResponse
		if err := c.do(req, &resp); err != nil {
			return nil, err
		}

		all = append(all, resp.Receipts...)
		if resp.Cursor == "" {
			break
		}
		cursor = resp.Cursor
	}

	if len(all) == 0 {
		c.logger.Warn("No receipts found for date range", "component", "loyverse", "since", since.Format(time.RFC3339), "until", until.Format(time.RFC3339))
	} else {
		c.logger.Info("Receipts fetched", "component", "loyverse", "count", len(all))
	}
	return all, nil
}
