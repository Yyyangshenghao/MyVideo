package huya

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"myvideo/internal/vod"
)

// udbReply is a UDB login answer with data.
func udbReply(code int, data any) string {
	b, _ := json.Marshal(map[string]any{"returnCode": code, "description": "说明", "data": data})
	return string(b)
}

// The QR login: a code to scan, its stages while the phone answers, and
// on confirming the cookies it left kept as the session, on disk.
func TestQRLogin(t *testing.T) {
	stage := 0
	var visited []string
	useFake(t, func(r *http.Request, body []byte) *http.Response {
		switch r.URL.Host + r.URL.Path {
		case "udblgn.huya.com/qrLgn/getQrId":
			if !strings.Contains(string(body), `"uri":"70001"`) {
				t.Errorf("getQrId body %s", body)
			}
			return reply(200, udbReply(0, map[string]string{"qrId": "Q1"}), map[string][]string{"Set-Cookie": {"udb_lgn=1; Path=/"}})
		case "udblgn.huya.com/qrLgn/getQrImg":
			if r.URL.Query().Get("k") != "Q1" {
				t.Errorf("qr image of %q", r.URL.Query().Get("k"))
			}
			return reply(200, "PNG", nil)
		case "udblgn.huya.com/qrLgn/tryQrLogin":
			if !strings.Contains(string(body), `"qrId":"Q1"`) {
				t.Errorf("tryQrLogin body %s", body)
			}
			h := map[string][]string{}
			if stage == 2 {
				h["Set-Cookie"] = []string{
					"yyuid=42; Domain=huya.com; Path=/",
					"nickname=%E5%B0%8F%E8%99%8E; Domain=huya.com; Path=/",
					"avatar=http%3A%2F%2Fx%2Fa.jpg; Domain=huya.com; Path=/",
				}
			}
			return reply(200, udbReply(0, map[string]any{"stage": stage, "domainUrlList": []string{"https://www.huya.com/x", "https://evil.example/x"}}), h)
		case "www.huya.com/x", "evil.example/x":
			visited = append(visited, r.URL.Host)
			return reply(200, "", nil)
		}
		t.Errorf("unexpected %s", r.URL)
		return nil
	})
	dir := t.TempDir()
	s := New()
	s.UseProfile(dir)
	ctx := context.Background()

	if st, err := s.PollQR(ctx, "Q1"); st != vod.QRExpired || err != nil {
		t.Fatalf("poll before a code: %v, %v", st, err)
	}
	qr, err := s.LoginQR(ctx)
	if err != nil || qr.Key != "Q1" || string(qr.Image) != "PNG" {
		t.Fatalf("LoginQR = %+v, %v", qr, err)
	}
	for _, c := range []struct {
		stage int
		want  vod.QRState
	}{{0, vod.QRWaiting}, {1, vod.QRScanned}, {2, vod.QRConfirmed}} {
		stage = c.stage
		st, err := s.PollQR(ctx, "Q1")
		if st != c.want || err != nil {
			t.Fatalf("stage %d: %v, %v", c.stage, st, err)
		}
	}
	if len(visited) != 1 || visited[0] != "www.huya.com" {
		t.Errorf("visited %v: only huya.com's are", visited)
	}
	acc, ok := s.Account()
	if !ok || acc.ID != "42" || acc.Name != "小虎" || acc.Avatar != "https://x/a.jpg" {
		t.Fatalf("account = %+v, %v", acc, ok)
	}

	path := filepath.Join(dir, "huya-session.json")
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("session file mode %v", fi.Mode().Perm())
	}
	again := New()
	again.UseProfile(dir)
	if acc, ok := again.Account(); !ok || acc.ID != "42" || acc.Name != "小虎" {
		t.Fatalf("after restart: %+v, %v", acc, ok)
	}

	if err := again.Logout(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := again.Account(); ok {
		t.Error("signed in after logout")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("session file after logout: %v", err)
	}
}

func TestQRLoginStages(t *testing.T) {
	stage, code := 5, 0
	useFake(t, func(r *http.Request, body []byte) *http.Response {
		switch r.URL.Path {
		case "/qrLgn/getQrId":
			return reply(200, udbReply(0, map[string]string{"qrId": "Q"}), nil)
		case "/qrLgn/getQrImg":
			return reply(200, "PNG", nil)
		}
		return reply(200, udbReply(code, map[string]any{"stage": stage}), nil)
	})
	s := New()
	ctx := context.Background()
	if _, err := s.LoginQR(ctx); err != nil {
		t.Fatal(err)
	}
	for _, st := range []int{5, 6, 7, 8} {
		stage = st
		if got, err := s.PollQR(ctx, "Q"); got != vod.QRExpired || err != nil {
			t.Errorf("stage %d: %v, %v", st, got, err)
		}
	}
	// Confirmed, but no account among the cookies: an error, not signed in.
	stage = 2
	if _, err := s.PollQR(ctx, "Q"); err == nil || !strings.Contains(err.Error(), "no account") {
		t.Errorf("no uid cookie: %v", err)
	}
	if _, ok := s.Account(); ok {
		t.Error("signed in without an account")
	}
	// UDB refusing: still waiting, with its error.
	code = 1
	if got, err := s.PollQR(ctx, "Q"); got != vod.QRWaiting || err == nil || !strings.Contains(err.Error(), "说明") {
		t.Errorf("refused: %v, %v", got, err)
	}
}

func TestSessionUID(t *testing.T) {
	for _, c := range []struct {
		cookies map[string]string
		want    int64
	}{
		{nil, 0},
		{map[string]string{"yyuid": "7"}, 7},
		{map[string]string{"yyuid": "x", "udb_uid": "8"}, 8},
		{map[string]string{"yyuid": "-1"}, 0},
	} {
		if got := (&session{Cookies: c.cookies}).uid(); got != c.want {
			t.Errorf("uid(%v) = %d, want %d", c.cookies, got, c.want)
		}
	}
	var nilSess *session
	if nilSess.uid() != 0 {
		t.Error("nil session has a uid")
	}
	if got := (&session{Cookies: map[string]string{"b": "2", "a": "1"}}).cookieHeader(); got != "a=1; b=2" {
		t.Errorf("cookieHeader = %q", got)
	}
}
