package publicapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
)

// maxPublicContractBytes bounds the live public contract a preflight reads. It is its own limit,
// above maxResponseBytes: the contract is a few MB and grows with every public method, and every
// preflight would fail at once if it outgrew an ordinary answer's bound.
const maxPublicContractBytes = 16 << 20

// fetchPublicContract reads sim-api's live public contract (GET /api/2.0/doc/public) for a
// preflight that refuses old servers which silently ignore new request fields. It sends no
// credential (the endpoint needs none, and a key must never follow a redirect) and makes no promise
// about other replicas behind the origin. subject names the check, refused what was not sent, for
// the caller's errors.
func (c *Client) fetchPublicContract(ctx context.Context, subject, refused string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.config.Origin, "/")+"/api/2.0/doc/public", nil)
	if err != nil {
		return nil, errors.New("invalid public contract request")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, errors.New("cannot verify " + subject + " contract; " + refused)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(subject + " public contract unavailable; " + refused)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxPublicContractBytes+1))
	if err != nil || len(raw) > maxPublicContractBytes {
		return nil, errors.New("invalid or oversized public contract; " + refused)
	}
	return raw, nil
}
