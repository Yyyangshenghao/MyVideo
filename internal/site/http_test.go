package site

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestStrInt(t *testing.T) {
	var v struct {
		A, B, C Str
		D, E, F Int
		G       Int
	}
	in := `{"A":"12","B":34,"C":null,"D":"56","E":7.9,"F":"x","G":null}`
	if err := json.Unmarshal([]byte(in), &v); err != nil {
		t.Fatal(err)
	}
	if v.A != "12" || v.B != "34" || v.C != "" {
		t.Errorf("Str: %q %q %q", v.A, v.B, v.C)
	}
	if v.D != 56 || v.E != 7 || v.F != 0 || v.G != 0 {
		t.Errorf("Int: %d %d %d %d", v.D, v.E, v.F, v.G)
	}
}

func TestHTTPS(t *testing.T) {
	for in, want := range map[string]string{
		"//i0.hdslb.com/a.jpg":   "https://i0.hdslb.com/a.jpg",
		"http://x.com/a":         "https://x.com/a",
		"https://x.com/a":        "https://x.com/a",
		"":                       "",
		"data:image/png;base64,": "data:image/png;base64,",
	} {
		if got := HTTPS(in); got != want {
			t.Errorf("HTTPS(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			if r.UserAgent() != UserAgent || r.Header.Get("Referer") != "https://ref/" {
				http.Error(w, "headers", http.StatusBadRequest)
				return
			}
			w.Write([]byte(`{"a":"` + r.URL.Query().Get("a") + `","b":"` + r.URL.Query().Get("b") + `"}`))
		case "/big":
			w.Write([]byte(strings.Repeat("x", maxBody+100)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()

	var out struct{ A, B string }
	err := GetJSON(ctx, srv.URL+"/ok?a=1", url.Values{"b": {"2"}}, map[string]string{"Referer": "https://ref/"}, &out)
	if err != nil || out.A != "1" || out.B != "2" {
		t.Fatalf("GetJSON: %+v %v", out, err)
	}

	// The app shows "HTTP 404" errors by their status (app/errors.go reads
	// it with this pattern): the message must keep it.
	_, resp, err := Get(ctx, srv.URL+"/missing", nil, nil)
	if err == nil || resp == nil || resp.StatusCode != 404 {
		t.Fatalf("missing: %v %v", resp, err)
	}
	if !regexp.MustCompile(`\bHTTP 404\b`).MatchString(err.Error()) {
		t.Errorf("error %q has no HTTP 404", err)
	}

	body, _, err := Get(ctx, srv.URL+"/big", nil, nil)
	if err != nil || len(body) != maxBody {
		t.Errorf("big: %d bytes, %v; want %d", len(body), err, maxBody)
	}

	if err := GetJSON(ctx, srv.URL+"/big", nil, nil, &out); err == nil {
		t.Error("GetJSON decoded a body that is not JSON")
	}
}
