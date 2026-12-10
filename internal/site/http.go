package site

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// UserAgent is a current desktop Chrome's, which every site serves its web
// API to; every site package uses this one. Keep it near Chrome's stable
// release (158 in December 2026): one far behind is more likely to be
// treated as a bot. The copied clients (internal/bili, internal/dy) keep
// their own.
const UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36"

// maxBody caps what a site's answer may hold.
const maxBody = 8 << 20

// HTTP is the client the sites share. The domestic platforms connect
// directly, whatever proxy the system sets.
var HTTP = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		Proxy:               nil,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     90 * time.Second,
	},
}

// Get fetches rawURL with query added to its own, and returns the body and
// the response's cookies.
func Get(ctx context.Context, rawURL string, query url.Values, headers map[string]string) ([]byte, *http.Response, error) {
	if len(query) > 0 {
		sep := "?"
		if strings.Contains(rawURL, "?") {
			sep = "&"
		}
		rawURL += sep + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, nil, err
	}
	return do(req, headers)
}

// Post sends body to rawURL.
func Post(ctx context.Context, rawURL, contentType string, body []byte, headers map[string]string) ([]byte, *http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(string(body)))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", contentType)
	return do(req, headers)
}

func do(req *http.Request, headers map[string]string) ([]byte, *http.Response, error) {
	req.Header.Set("User-Agent", UserAgent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := HTTP.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, resp, err
	}
	if resp.StatusCode/100 != 2 {
		return body, resp, fmt.Errorf("site: %s: HTTP %d", req.URL.Host+req.URL.Path, resp.StatusCode)
	}
	return body, resp, nil
}

// GetJSON fetches rawURL and decodes its JSON into out.
func GetJSON(ctx context.Context, rawURL string, query url.Values, headers map[string]string, out any) error {
	body, _, err := Get(ctx, rawURL, query, headers)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("site: %s: %w", rawURL, err)
	}
	return nil
}

// Str is a JSON string or number, as an ID one API sends either way.
type Str string

func (s *Str) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*s = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*s = Str(v)
		return nil
	}
	*s = Str(strings.TrimSpace(string(b)))
	return nil
}

// Int is a JSON number or a string of one; anything else is 0.
type Int int64

func (n *Int) UnmarshalJSON(b []byte) error {
	var s Str
	if err := s.UnmarshalJSON(b); err != nil {
		return err
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(string(s)), 64); err == nil {
		*n = Int(v)
	} else {
		*n = 0
	}
	return nil
}

// HTTPS gives a scheme-relative URL, as //i0.hdslb.com/…, its https.
func HTTPS(u string) string {
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	if strings.HasPrefix(u, "http://") {
		return "https://" + u[len("http://"):]
	}
	return u
}
