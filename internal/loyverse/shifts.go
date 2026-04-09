package loyverse

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// GetAllShifts obtiene todos los turnos en un rango de fechas.
func (c *Client) GetAllShifts(ctx context.Context, since, until time.Time) ([]Shift, error) {
	c.logger.Info("Fetching shifts", "component", "loyverse", "since", since.Format(time.RFC3339), "until", until.Format(time.RFC3339))

	var all []Shift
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

		req, err := c.buildRequest(ctx, http.MethodGet, "/shifts", nil, params)
		if err != nil {
			return nil, err
		}

		var resp ShiftsResponse
		if err := c.do(req, &resp); err != nil {
			return nil, err
		}

		all = append(all, resp.Shifts...)
		if resp.Cursor == "" {
			break
		}
		cursor = resp.Cursor
	}

	if len(all) == 0 {
		c.logger.Warn("No shifts found for date range", "component", "loyverse", "since", since.Format(time.RFC3339), "until", until.Format(time.RFC3339))
	} else {
		c.logger.Info("Shifts fetched", "component", "loyverse", "count", len(all))
	}
	return all, nil
}
