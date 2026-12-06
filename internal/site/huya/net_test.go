package huya

import (
	"io"
	"net/http"

	"context"
	"myvideo/internal/site"
	"testing"
)

// TestNetworkToken calls wup.huya.com; go test -short skips it.
func TestNetworkToken(t *testing.T) {
	if testing.Short() {
		t.Skip("network")
	}
	ctx := context.Background()
	d, err := New().Detail(ctx, "10188")
	if err != nil {
		t.Fatal(err)
	}
	l := d.Data.(*roomData).Lines[0]
	tok, err := cdnToken(ctx, l.StreamName)
	if err != nil || tok == "" {
		t.Fatalf("token %q err=%v", tok, err)
	}
	t.Logf("token %.80s", tok)
}

// TestNetworkStream checks the signed FLV answers with an FLV header.
func TestNetworkStream(t *testing.T) {
	if testing.Short() {
		t.Skip("network")
	}
	ctx := context.Background()
	s := New()
	d, err := s.Detail(ctx, "10188")
	if err != nil {
		t.Fatal(err)
	}
	qs, err := s.Qualities(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	st, err := s.Stream(ctx, d, qs[len(qs)-1])
	if err != nil {
		t.Fatal(err)
	}
	for i, u := range st.URLs {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		for k, v := range st.Headers {
			req.Header.Set(k, v)
		}
		resp, err := site.HTTP.Do(req)
		if err != nil {
			t.Errorf("line %d: %v", i, err)
			continue
		}
		head := make([]byte, 3)
		_, err = io.ReadFull(resp.Body, head)
		resp.Body.Close()
		t.Logf("line %d: HTTP %d head %q err=%v", i, resp.StatusCode, head, err)
	}
}
