package bili

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A nav refused for risk or a passing fault must not log the user out:
// only -101, or a plain "not logged in", ends the session.
func TestNavAccountKeepsSessionOnOtherCodes(t *testing.T) {
	for _, tc := range []struct {
		body     string
		loggedIn bool // still logged in after
		wantErr  bool
	}{
		{`{"code":-352,"message":"风控校验失败","data":{}}`, true, true},
		{`{"code":-412,"message":"请求被拦截","data":{}}`, true, true},
		{`{"code":-500,"message":"服务器错误","data":{}}`, true, true},
		{`{"code":-101,"message":"账号未登录","data":{"isLogin":false}}`, false, false},
		{`{"code":0,"data":{"isLogin":false}}`, false, false},
	} {
		t.Run(tc.body, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			c := New(Config{BaseURL: srv.URL, HTTPClient: srv.Client()})
			c.SetSession(Session{SESSDATA: "s", BiliJCT: "j", DedeUserID: "77"})

			_, ok, err := c.NavAccount(context.Background())
			if ok {
				t.Fatal("ok for a nav that is not logged in")
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want an error: %v", err, tc.wantErr)
			}
			var ae *apiError
			if tc.wantErr && !errors.As(err, &ae) {
				t.Fatalf("err = %T %v, want *apiError", err, err)
			}
			if got := c.LoggedIn(); got != tc.loggedIn {
				t.Fatalf("LoggedIn() = %v, want %v", got, tc.loggedIn)
			}
		})
	}
}
