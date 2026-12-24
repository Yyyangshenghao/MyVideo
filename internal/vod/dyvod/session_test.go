package dyvod

import (
	"errors"
	"testing"
	"time"

	"myvideo/internal/dy"
	"myvideo/internal/vod"
)

// lostClient refuses likes for want of a login and counts logouts.
type lostClient struct {
	*fake
	logouts int
}

func (c *lostClient) SetLiked(string, bool) error { return dy.ErrNeedLogin }
func (c *lostClient) Logout() error               { c.logouts++; return nil }

func signedProvider(check loginCheck) (*Provider, *lostClient, chan struct{}) {
	c := &lostClient{fake: &fake{signedOut: signedOut{liked: map[string]bool{}}}}
	p := &Provider{c: c, videos: map[string]dy.Video{}, pagers: map[string]any{}, watched: map[string]bool{}, shown: loadShown(""),
		signed: true, self: &dy.User{ID: "1", Name: "me", Avatar: "https://a/me.jpg"}}
	p.check = func(time.Duration) loginCheck { return check }
	lost := make(chan struct{}, 1)
	p.OnSessionLost(func() { lost <- struct{}{} })
	return p, c, lost
}

// A write Douyin refuses for want of a login, the page confirming the
// session gone, signs the account out: its avatar no longer shows.
func TestSessionLostSignsOut(t *testing.T) {
	p, c, lost := signedProvider(checkInvalid)
	if err := p.Like(t.Context(), vod.Target{VideoID: "v"}, true); !errors.Is(err, vod.ErrLoginRequired) {
		t.Fatalf("Like = %v, want ErrLoginRequired", err)
	}
	select {
	case <-lost:
	case <-time.After(2 * time.Second):
		t.Fatal("the app was not told the session is gone")
	}
	if acct, ok := p.Account(); ok {
		t.Fatalf("Account = %+v, still signed in", acct)
	}
	if c.logouts != 1 {
		t.Fatalf("client logouts = %d, want 1", c.logouts)
	}
}

// The page not saying the session is gone (it holds, or did not answer)
// keeps the account: a read from Go is turned away now and then.
func TestSessionDoubtKeepsAccountPageDoesNotConfirm(t *testing.T) {
	for _, check := range []loginCheck{checkValid, ""} {
		p, c, lost := signedProvider(check)
		p.Like(t.Context(), vod.Target{VideoID: "v"}, true)
		deadline := time.Now().Add(2 * time.Second)
		for {
			p.mu.Lock()
			busy := p.rechecking
			p.mu.Unlock()
			if !busy || time.Now().After(deadline) {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		select {
		case <-lost:
			t.Fatalf("check %q: told the session is gone", check)
		default:
		}
		if acct, ok := p.Account(); !ok || acct.Avatar == "" {
			t.Fatalf("check %q: Account = %+v, %v; want the account kept", check, acct, ok)
		}
		if c.logouts != 0 {
			t.Fatalf("check %q: client logged out", check)
		}
	}
}
