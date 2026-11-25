package actioncheck

import (
	"context"
	"fmt"
	"io"
	"math"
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
	attempts   int
	lastStart  time.Time
}

const (
	DefaultActionsEndpoint = "https://toncenter.com/api/v3/actions"
	testnetActionsEndpoint = "https://testnet.toncenter.com/api/v3/actions"
	maxPageLimit           = 1000
)

func newAPIClient(cfg Config) (*apiClient, error) {
	if cfg.Limit < 1 || cfg.Limit > maxPageLimit {
		return nil, fmt.Errorf("limit must be between 1 and %d", maxPageLimit)
	}

	if cfg.Interval < 0 || cfg.Timeout <= 0 {
		return nil, fmt.Errorf("interval must be nonnegative and timeout must be positive")
	}

	if cfg.Attempts < 1 {
		return nil, fmt.Errorf("attempts must be positive")
	}

	endpoint, err := parseActionsEndpoint(cfg.Endpoint)
	if err != nil {
		return nil, err
	}

	return &apiClient{
		httpClient: &http.Client{Timeout: cfg.Timeout},
		endpoint:   endpoint,
		apiKey:     cfg.APIKey,
		limit:      cfg.Limit,
		interval:   cfg.Interval,
		attempts:   cfg.Attempts,
	}, nil
}

func parseActionsEndpoint(rawURL string) (*url.URL, error) {
	endpoint, err := url.Parse(rawURL)
	if err != nil || endpoint.Host == "" || (endpoint.Scheme != "https" && endpoint.Scheme != "http") {
		return nil, fmt.Errorf("invalid actions endpoint %q", rawURL)
	}
	return endpoint, nil
}

func (c *apiClient) fetch(ctx context.Context, name string, seqno int32, testnet bool) ([]byte, error) {
	u := *c.endpoint
	if testnet {
		u = url.URL{Scheme: "https", Host: "testnet.toncenter.com", Path: "/api/v3/actions"}
	}
	query := u.Query()

	query.Set("action_type", name)
	query.Set("supported_action_types", name)
	query.Set("limit", strconv.Itoa(c.limit))
	query.Set("sort", "desc")
	if seqno != 0 {
		query.Set("mc_seqno", strconv.FormatInt(int64(seqno), 10))
	}

	u.RawQuery = query.Encode()
	return c.get(ctx, u)
}

func (c *apiClient) fetchTrace(ctx context.Context, endpoint *url.URL, traceID, cursor string, shortcuts []string) ([]byte, error) {
	u := *endpoint
	query := u.Query()
	query.Set("trace_id", traceID)
	query["supported_action_types"] = shortcuts
	query.Set("include_accounts", "true")
	query.Set("include_transactions", "true")
	query.Set("limit", strconv.Itoa(c.limit))
	query.Set("sort", "desc")
	query.Del("offset")
	query.Del("cursor")
	if cursor != "" {
		query.Set("cursor", cursor)
	}

	u.RawQuery = query.Encode()
	return c.get(ctx, u)
}

func (c *apiClient) get(ctx context.Context, u url.URL) ([]byte, error) {
	backoff := c.interval

	for attempt := 1; ; attempt++ {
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

		retry := true
		var retryAfter string

		if err == nil {
			// Metadata is included in the response, so allow ample space for 1000 actions.
			const maxResponse = 64 << 20

			var data []byte
			data, err = io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
			resp.Body.Close()

			if err == nil && len(data) > maxResponse {
				return nil, fmt.Errorf("response exceeds %d bytes", maxResponse)
			}

			if err == nil && resp.StatusCode == http.StatusOK {
				return data, nil
			}

			retry = err != nil || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
			retryAfter = resp.Header.Get("Retry-After")

			if err == nil {
				err = fmt.Errorf("HTTP %d: %.1024s", resp.StatusCode, strings.TrimSpace(string(data)))
			}
		}

		if !retry || attempt >= c.attempts || ctx.Err() != nil {
			return nil, err
		}

		delay := backoff
		if retryAfter != "" {
			if seconds, parseErr := strconv.ParseUint(retryAfter, 10, 64); parseErr == nil {
				seconds = min(seconds, uint64(math.MaxInt64/int64(time.Second)))
				delay = max(delay, time.Duration(seconds)*time.Second)
			} else if deadline, parseErr := http.ParseTime(retryAfter); parseErr == nil {
				delay = max(delay, time.Until(deadline))
			}
		}

		if err := wait(ctx, delay); err != nil {
			return nil, err
		}

		backoff = min(backoff, math.MaxInt64/2) * 2
	}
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
