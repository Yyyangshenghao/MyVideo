package huya

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"testing"

	"myvideo/internal/site"
)

// fakeHuya answers the sites' requests in place of the network, by a
// handler given each request; it is put back after the test.
type fakeHuya func(r *http.Request, body []byte) *http.Response

func (f fakeHuya) RoundTrip(r *http.Request) (*http.Response, error) {
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
	}
	resp := f(r, body)
	if resp == nil {
		resp = reply(http.StatusNotFound, "", nil)
	}
	resp.Request = r
	return resp, nil
}

func useFake(t *testing.T, f fakeHuya) {
	t.Helper()
	old := site.HTTP.Transport
	site.HTTP.Transport = f
	t.Cleanup(func() { site.HTTP.Transport = old })
}

// reply is a response with body and header's key-value pairs.
func reply(code int, body string, header map[string][]string) *http.Response {
	h := http.Header{}
	for k, v := range header {
		h[k] = v
	}
	return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(bytes.NewReader([]byte(body)))}
}

// tupReply is a wup.huya.com answer: TUP3 with its return code and tRsp.
func tupReply(code int64, rsp func(*tarsWriter)) []byte {
	var c, r tarsWriter
	c.int(code, 0)
	r.structure(0, rsp)
	var buf tarsWriter
	buf.bytesMap(map[string][]byte{"": c.Bytes(), "tRsp": r.Bytes()}, 0)
	var p tarsWriter
	p.int(3, 1)
	p.bytes(buf.Bytes(), 7)
	out := make([]byte, 4, 4+p.Len())
	binary.BigEndian.PutUint32(out, uint32(4+p.Len()))
	return append(out, p.Bytes()...)
}

// structList writes a vector of structs.
func (w *tarsWriter) structList(tag int, items ...func(*tarsWriter)) {
	w.head(tList, tag)
	w.int(int64(len(items)), 0)
	for _, it := range items {
		w.structure(0, it)
	}
}
