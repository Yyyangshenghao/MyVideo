package dy

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"myvideo/internal/sign"
)

// stuckClient answers every request with body, failing the test's pager with
// an error once it has asked more than limit times, so a pager that never
// stops fails the test rather than hanging it.
func stuckClient(t *testing.T, body string, limit int) (*Client, *int) {
	n := 0
	c := &Client{
		http: &http.Client{Transport: funcRT(func(r *http.Request) (*http.Response, error) {
			n++
			if n > limit {
				return nil, errors.New("pager kept asking")
			}
			return &http.Response{StatusCode: 200, Status: "200", Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
		})},
		signer: sign.New(ua),
	}
	return c, &n
}

// A list that says more come but gives nothing, at the same cursor, is at
// its end: asking again would never stop (Posts had no such check).
func TestPagersStopOnStuckEmptyPages(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		page func(c *Client) Pager[Video]
	}{
		{"Posts", `{"status_code":0,"has_more":1,"max_cursor":0,"aweme_list":[]}`, func(c *Client) Pager[Video] { return c.Posts("u") }},
		{"MyPosts", `{"status_code":0,"has_more":1,"max_cursor":0,"aweme_list":[]}`, func(c *Client) Pager[Video] { return c.MyPosts("u") }},
		{"Picks", `{"status_code":0,"has_more":1,"aweme_list":[]}`, func(c *Client) Pager[Video] { return c.Picks(0) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, n := stuckClient(t, tc.body, 20)
			vs, err := tc.page(c)()
			if err != nil {
				t.Fatalf("after %d requests: %v", *n, err)
			}
			if len(vs) != 0 {
				t.Fatalf("got %d videos from empty pages", len(vs))
			}
		})
	}
}

// pager itself gives up after a run of empty pages that all say more come,
// whatever list it pages, so a list without its own check cannot spin.
func TestPagerStopsAfterEmptyRun(t *testing.T) {
	n := 0
	p := pager(func() ([]int, bool, error) {
		n++
		if n > 100 {
			t.Fatal("pager kept fetching")
		}
		return nil, true, nil
	})
	if page, err := p(); err != nil || len(page) != 0 {
		t.Fatalf("page=%v err=%v", page, err)
	}
	if n > maxEmptyFetches {
		t.Fatalf("%d fetches, want at most %d", n, maxEmptyFetches)
	}
	before := n
	if page, _ := p(); len(page) != 0 || n != before {
		t.Fatalf("asked again after the end: page=%v fetches %d→%d", page, before, n)
	}
}
