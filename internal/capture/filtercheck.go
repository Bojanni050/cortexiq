package capture

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// FilterReader is a Poster that can also say which write-filter mode the
// server runs. Only the real Client implements it; the sweep checks for it so
// test posters and older callers keep working.
type FilterReader interface {
	WriteFilterMode(ctx context.Context) (mode string, err error)
}

// WriteFilterMode reads the server's write-filter mode from /api/v1/status.
// An empty mode with no error means the server did not say (a build from
// before the field existed): the caller cannot tell, and must not treat that as
// "off".
func (c *Client) WriteFilterMode(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/v1/status", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	var v struct {
		WriteFilter *struct {
			Mode string `json:"mode"`
		} `json:"write_filter"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return "", err
	}
	if v.WriteFilter == nil {
		return "", nil
	}
	return v.WriteFilter.Mode, nil
}

// filterRefuses decides whether the sweep must not send: only a server that
// reports mode "off" stops it. A server that does not report a mode (older
// build) or cannot be asked is not a reason to stop: the write itself then
// succeeds or fails on its own, and a missing field must not silence a working
// archive until the server is upgraded.
func filterRefuses(ctx context.Context, p Poster) (refused bool, note string) {
	fr, ok := p.(FilterReader)
	if !ok {
		return false, ""
	}
	mode, err := fr.WriteFilterMode(ctx)
	if err != nil || mode == "" {
		return false, ""
	}
	if mode == "off" {
		return true, "write filter van de server staat op off: niets verstuurd (zet CORTEXIQ_WRITE_FILTER=warn)"
	}
	return false, ""
}
