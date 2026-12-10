package app

// The app's log keeps what happened for a report to bring: log.Printf's
// lines, each error a page or player shows (humanErr), and a crash's
// stack. A packaged build has no console, so without it a report has only
// what its writer remembers. Adapted from MyDouyin's applog.go
// (Apache-2.0).

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/egoist/mygo"
)

const (
	logRotateAt = 2 << 20   // bytes app.log grows to before it becomes app.1.log
	crashKeep   = 512 << 10 // bytes crash.log keeps before a start moves it to crash.1.log
)

// logDir is where the log files go, beside settings.json; "" without a
// config folder.
func logDir() string { return dataDir("logs") }

// startLog sends the log package's lines to dir/app.log as well as stderr,
// and a crash's stack to dir/crash.log.
func startLog(dir string) {
	if dir == "" {
		return
	}
	l := &logFile{path: filepath.Join(dir, "app.log")}
	if err := l.open(); err != nil {
		log.Printf("myvideo: log: %v", err)
		return
	}
	// The file first: io.MultiWriter stops at the first error, and a
	// Windows GUI's stderr may be no handle at all.
	log.SetOutput(io.MultiWriter(l, os.Stderr))
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	crash := filepath.Join(dir, "crash.log")
	if fi, err := os.Stat(crash); err == nil && fi.Size() > crashKeep {
		_ = os.Rename(crash, filepath.Join(dir, "crash.1.log"))
	}
	if f, err := os.OpenFile(crash, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
			log.Printf("myvideo: crash log: %v", err)
		}
		f.Close() // SetCrashOutput holds its own copy
	}
	log.Printf("myvideo: start %s, %s/%s", appVersion(), runtime.GOOS, runtime.GOARCH)
}

// logFile is app.log, which becomes app.1.log at logRotateAt bytes, so the
// two hold the latest 4 MB at most. Each line is redacted on its way in.
type logFile struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
}

func (l *logFile) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	l.f, l.size = f, fi.Size()
	return nil
}

func (l *logFile) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return len(p), nil
	}
	if l.size+int64(len(p)) > logRotateAt {
		l.f.Close()
		_ = os.Rename(l.path, strings.TrimSuffix(l.path, ".log")+".1.log")
		if err := l.open(); err != nil {
			l.f = nil
			return len(p), err
		}
	}
	n, err := l.f.WriteString(redactLog(string(p)))
	l.size += int64(n)
	return len(p), err
}

// urlQuery is a URL's query or fragment, where signatures, tokens and
// device ids ride.
var urlQuery = regexp.MustCompile(`(https?://[^\s"'<>?#]+)[?#][^\s"'<>]*`)

var homeDir = sync.OnceValue(func() string {
	h, _ := os.UserHomeDir()
	return h
})

// redactLog drops what a log line should not carry into a report: URLs'
// queries, and the user's name in their home folder's path.
func redactLog(s string) string {
	s = urlQuery.ReplaceAllString(s, "$1?…")
	if h := homeDir(); len(h) > 3 {
		s = strings.ReplaceAll(s, h, "~")
	}
	return s
}

func appVersion() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return "开发版"
}

// Lines of each file 复制诊断信息 brings.
const (
	diagLogLines   = 150
	diagStackLines = 60
	diagLineChars  = 300
)

// diagnostics is what 复制诊断信息 copies: the app, the machine, the
// platforms on, the log's last lines and the last crash's stack.
func (a *App) diagnostics() string {
	var b strings.Builder
	fmt.Fprintf(&b, "MyVideo %s（%s/%s，%s）\n", appVersion(), runtime.GOOS, runtime.GOARCH, runtime.Version())
	var on []string
	for _, p := range a.shownPlatforms() {
		s := p.name
		if auth := p.auth(); auth != nil {
			if _, ok := auth.Account(); ok {
				s += "（已登录）"
			}
		}
		on = append(on, s)
	}
	fmt.Fprintf(&b, "平台：%s\n", strings.Join(on, "、"))
	fmt.Fprintf(&b, "播放窗口：%d 个\n", len(a.managedWindows()))
	section := func(title, file string, pick func([]byte) []byte) {
		data, err := os.ReadFile(file)
		if err != nil || len(bytes.TrimSpace(data)) == 0 {
			return
		}
		when := ""
		if fi, err := os.Stat(file); err == nil {
			when = "（" + fi.ModTime().Format("2006-01-02 15:04") + "）"
		}
		fmt.Fprintf(&b, "\n--- %s%s\n%s\n", title, when, redactLog(string(pick(data))))
	}
	if dir := logDir(); dir != "" {
		section("最近日志", filepath.Join(dir, "app.log"), func(d []byte) []byte { return lastLines(d, diagLogLines) })
		section("上次闪退", filepath.Join(dir, "crash.log"), lastCrash)
	}
	return b.String()
}

// lastLines is d's last n lines, each cut to diagLineChars.
func lastLines(d []byte, n int) []byte {
	lines := strings.Split(strings.TrimRight(string(d), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	for i, l := range lines {
		if r := []rune(l); len(r) > diagLineChars {
			lines[i] = string(r[:diagLineChars]) + "…"
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

// lastCrash is crash.log's last crash, from its panic or fatal error line,
// cut to diagStackLines.
func lastCrash(d []byte) []byte {
	at := max(bytes.LastIndex(d, []byte("\npanic: ")), bytes.LastIndex(d, []byte("\nfatal error: ")))
	if at >= 0 {
		d = d[at+1:]
	} else if !bytes.HasPrefix(d, []byte("panic: ")) && !bytes.HasPrefix(d, []byte("fatal error: ")) {
		return lastLines(d, diagStackLines)
	}
	return firstLines(d, diagStackLines)
}

func firstLines(d []byte, n int) []byte {
	lines := strings.SplitN(string(d), "\n", n+1)
	if len(lines) > n {
		lines = lines[:n]
	}
	return []byte(strings.TrimRight(strings.Join(lines, "\n"), "\n"))
}
