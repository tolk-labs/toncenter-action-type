package actioncheck

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type apiClient struct {
	httpClient *http.Client
	endpoint   *url.URL
	apiKey     string
	limit      int
	interval   time.Duration
	lastStart  time.Time
}

func (c *apiClient) fetch(ctx context.Context, name string) ([]byte, error) {
	u := *c.endpoint
	query := u.Query()

	query.Set("action_type", name)
	query.Set("supported_action_types", name)
	query.Set("limit", strconv.Itoa(c.limit))
	query.Set("sort", "desc")

	u.RawQuery = query.Encode()

	for attempt := range 3 {
		if err := wait(ctx, time.Until(c.lastStart.Add(c.interval))); err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}

		req.Header.Set("Accept", "application/json")
		if c.apiKey != "" {
			req.Header.Set("X-API-Key", c.apiKey)
		}

		c.lastStart = time.Now()
		resp, err := c.httpClient.Do(req)

		var data []byte
		delay := c.interval * time.Duration(1<<attempt)
		retry := true

		if err == nil {
			// Metadata is included in the response, so allow ample space for 1000 actions.
			const maxResponse = 64 << 20

			data, err = io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
			resp.Body.Close()

			if err == nil && len(data) > maxResponse {
				return nil, fmt.Errorf("response exceeds %d bytes", maxResponse)
			}

			if err == nil && resp.StatusCode == http.StatusOK {
				return data, nil
			}

			retry = err != nil || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500

			if err == nil {
				err = fmt.Errorf("HTTP %d: %.1024s", resp.StatusCode, strings.TrimSpace(string(data)))
			}

			if value := resp.Header.Get("Retry-After"); value != "" {
				if seconds, parseErr := strconv.Atoi(value); parseErr == nil {
					delay = max(delay, time.Duration(seconds)*time.Second)
				} else if deadline, parseErr := http.ParseTime(value); parseErr == nil {
					delay = max(delay, time.Until(deadline))
				}
			}
		}

		if !retry || attempt == 2 || ctx.Err() != nil {
			return nil, err
		}

		if err := wait(ctx, delay); err != nil {
			return nil, err
		}
	}

	panic("unreachable")
}

func wait(ctx context.Context, duration time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if duration <= 0 {
		return nil
	}

	timer := time.NewTimer(duration)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()

	case <-timer.C:
		return nil
	}
}
