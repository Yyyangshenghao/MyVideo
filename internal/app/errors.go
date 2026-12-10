package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unicode"

	"myvideo/internal/site"
	"myvideo/internal/vod"
)

// humanErr is err as the person watching reads it: what went wrong and,
// where it helps, what to do — not a Go error's text, as "site:
// api.huya.com/…: HTTP 412" or "context deadline exceeded". The first time
// each error shows, its own text goes to the log for a report to bring.
func humanErr(err error) string {
	if err == nil {
		return ""
	}
	logShown(err)
	var verify *vod.VerifyRequired
	var dns *net.DNSError
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case errors.Is(err, context.Canceled):
		return "已取消"
	case errors.Is(err, vod.ErrLoginRequired):
		return "需要登录才能看"
	case errors.Is(err, site.ErrOffline):
		return "主播未开播"
	case errors.As(err, &verify):
		return verify.Error()
	case isTimeout(err):
		return "网络超时，检查网络后重试"
	case errors.As(err, &dns):
		return "连不上网络，检查网络后重试"
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, syscall.ECONNRESET),
		errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, syscall.ENETUNREACH):
		return "网络连接中断，检查网络后重试"
	case errors.As(err, &syntax), errors.As(err, &typ):
		return "平台返回的数据读不懂，可能是接口变了，稍后重试"
	}
	msg := err.Error()
	if m := httpStatus.FindStringSubmatch(msg); m != nil {
		if s := statusText(m[1]); s != "" {
			return s
		}
	}
	var op *net.OpError
	if errors.As(err, &op) {
		return "网络连接失败，检查网络后重试"
	}
	if hasHan(msg) {
		return strings.TrimSpace(techPrefix.ReplaceAllString(msg, ""))
	}
	return "加载失败，稍后重试"
}

// httpStatus is an HTTP status in an error's text, as site.do and the
// copied clients write it.
var httpStatus = regexp.MustCompile(`\bHTTP (\d{3})\b`)

// techPrefix is the "pkg: what: " an error's text begins with before the
// part in Chinese, as "bili: " or "huya: login: ".
var techPrefix = regexp.MustCompile(`^(?:[A-Za-z][\w./-]*: )+`)

func statusText(code string) string {
	n, _ := strconv.Atoi(code)
	switch {
	case n == 401 || n == 403 || n == 412:
		return "平台拒绝了这次访问（" + code + "），可能是访问太频繁，稍后重试或登录后再试"
	case n == 404 || n == 410:
		return "内容不存在或已删除"
	case n == 429:
		return "访问太频繁，稍等一会儿再试"
	case n >= 500:
		return "平台服务暂时不可用（" + code + "），稍后重试"
	}
	return ""
}

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// shownErrs is the errors already logged by humanErr, which a view calls
// on every frame: each is logged once, until there are too many to keep.
var shownErrs = struct {
	sync.Mutex
	seen map[string]bool
}{seen: map[string]bool{}}

func logShown(err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	s := err.Error()
	shownErrs.Lock()
	defer shownErrs.Unlock()
	if shownErrs.seen[s] {
		return
	}
	if len(shownErrs.seen) >= 512 {
		clear(shownErrs.seen)
	}
	shownErrs.seen[s] = true
	log.Printf("myvideo: shown: %v", err)
}
