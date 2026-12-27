package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// fake 是可从测试中改写的数据源。
type fake struct {
	mu           sync.Mutex
	snap, page   string
	snapErr, err error
	builds       int
	onBuild      func(*fake) // 构建途中触发，用来模拟源文件又被改动
}

func (f *fake) set(change func(*fake)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

func (f *fake) source() Source {
	return Source{
		Snapshot: func() (string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.snap, f.snapErr
		},
		Build: func() (map[string][]byte, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.builds++
			if f.onBuild != nil {
				f.onBuild(f)
			}
			return map[string][]byte{"index.html": []byte(f.page), "docs/中文 a.html": []byte("doc"), "docs/x.svg": []byte("<svg/>")}, f.err
		},
	}
}

// start 在随机端口启动服务，返回地址与停止函数。
func start(t *testing.T, f *fake) (string, func()) {
	t.Helper()
	ln, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return "http://" + ln.Addr().String(), serve(t, f, ln)
}

// serve 以极短轮询间隔在 ln 上运行服务；停止时核对 Run 干净退出。
func serve(t *testing.T, f *fake, ln net.Listener) (stop func()) {
	t.Helper()
	s, err := newServer(f.source(), 5*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, ln) }()
	var once sync.Once
	stop = func() {
		once.Do(func() {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("Run 应干净退出: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Error("Run 未在 5 秒内退出")
			}
		})
	}
	t.Cleanup(stop)
	return stop
}

type event struct{ Version, Error string }

// subscribe 连接 SSE，把收到的事件送入通道；连接断开时关闭通道。
func subscribe(t *testing.T, url string) (<-chan event, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	req, _ := http.NewRequestWithContext(ctx, "GET", url+EventsPath, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %s", ct)
	}
	out := make(chan event, 64)
	go func() {
		defer close(out)
		defer res.Body.Close()
		for sc := bufio.NewScanner(res.Body); sc.Scan(); {
			if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				var e event
				if json.Unmarshal([]byte(data), &e) == nil {
					out <- e
				}
			}
		}
	}()
	return out, cancel
}

func next(t *testing.T, ch <-chan event) event {
	t.Helper()
	select {
	case e, ok := <-ch:
		if !ok {
			t.Fatal("SSE 连接意外断开")
		}
		return e
	case <-time.After(3 * time.Second):
		t.Fatal("3 秒内没有收到事件")
	}
	return event{}
}

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	res, err := (&http.Client{Timeout: 5 * time.Second}).Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body)
}

func TestServesFilesWithSecurityHeaders(t *testing.T) {
	s, err := New((&fake{page: "home"}).source())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, path, host string
		code               int
		ctype, body        string
	}{
		{"GET", "/", "127.0.0.1:4173", 200, "text/html; charset=utf-8", "home"},
		{"HEAD", "/", "127.0.0.1:4173", 200, "text/html; charset=utf-8", ""},
		{"GET", "/docs/%E4%B8%AD%E6%96%87%20a.html?x=1", "localhost", 200, "text/html; charset=utf-8", "doc"},
		{"GET", "/docs/x.svg", "[::1]:4173", 200, "image/svg+xml", "<svg/>"},
		{"GET", "/index.html", "LOCALHOST:80", 200, "text/html; charset=utf-8", "home"},
		{"GET", "/nope.html", "[::1]", 404, "text/plain; charset=utf-8", "没有这个页面: nope.html\n"},
		{"GET", "/../../etc/passwd", "127.0.0.1", 404, "text/plain; charset=utf-8", "没有这个页面: ../../etc/passwd\n"},
		{"POST", "/", "127.0.0.1", 405, "text/plain; charset=utf-8", "只支持读取\n"},
		{"GET", "/", "evil.example", 403, "text/plain; charset=utf-8", "只接受本机地址访问\n"},
		{"GET", EventsPath, "evil.example:4173", 403, "text/plain; charset=utf-8", "只接受本机地址访问\n"},
		{"GET", "/", "127.0.0.1.evil.example", 403, "text/plain; charset=utf-8", "只接受本机地址访问\n"},
		{"GET", "/", "localhost.evil.example", 403, "text/plain; charset=utf-8", "只接受本机地址访问\n"},
		{"GET", "/", "192.168.1.8:4173", 403, "text/plain; charset=utf-8", "只接受本机地址访问\n"},
		{"GET", "/", "0.0.0.0:4173", 403, "text/plain; charset=utf-8", "只接受本机地址访问\n"},
		{"GET", "/", "", 403, "text/plain; charset=utf-8", "只接受本机地址访问\n"},
	} {
		r := httptest.NewRequest(c.method, "http://placeholder"+c.path, nil)
		r.Host = c.host
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != c.code || w.Header().Get("Content-Type") != c.ctype || w.Body.String() != c.body {
			t.Errorf("%s %s Host=%q: %d %q %q", c.method, c.path, c.host, w.Code, w.Header().Get("Content-Type"), w.Body)
		}
		if h := w.Header(); h.Get("Content-Security-Policy") != CSP || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" {
			t.Errorf("%s %s 缺安全响应头: %v", c.method, c.path, h)
		}
	}
}

func TestListen(t *testing.T) {
	for _, addr := range []string{"", "4173", ":4173", "0.0.0.0:0", "192.168.1.8:0", "example.com:0", "[::]:0"} {
		if ln, err := Listen(addr); !errors.Is(err, ErrAddr) {
			t.Errorf("%q 应判为参数非法: %v", addr, err)
			if err == nil {
				ln.Close()
			}
		}
	}
	ln, err := Listen("localhost:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if !ln.Addr().(*net.TCPAddr).IP.IsLoopback() {
		t.Errorf("绑定到了非回环地址 %s", ln.Addr())
	}
	if _, err := Listen(ln.Addr().String()); err == nil || errors.Is(err, ErrAddr) {
		t.Errorf("端口占用应是运行错误而非参数错误: %v", err)
	}
}

func TestNewFailsWithoutFirstBuild(t *testing.T) {
	for _, f := range []*fake{{err: errors.New("x")}, {snapErr: errors.New("x")}} {
		if _, err := New(f.source()); err == nil {
			t.Error("首次构建失败应直接返回错误")
		}
	}
}

func TestRebuildReplacesSiteAndNotifies(t *testing.T) {
	f := &fake{snap: "1", page: "一"}
	url, _ := start(t, f)
	events, cancel := subscribe(t, url)
	defer cancel()
	first := next(t, events)
	f.set(func(f *fake) { f.snap, f.page = "2", "二" })
	second := next(t, events)
	if first.Version == "" || second.Version == first.Version || second.Error != "" {
		t.Errorf("事件 = %+v → %+v", first, second)
	}
	if _, body := get(t, url); body != "二" {
		t.Errorf("首页 = %q", body)
	}
}

func TestFailedRebuildKeepsOldSiteThenRecovers(t *testing.T) {
	f := &fake{snap: "1", page: "旧版"}
	url, _ := start(t, f)
	events, cancel := subscribe(t, url)
	defer cancel()
	first := next(t, events)

	f.set(func(f *fake) { f.snap, f.page, f.err = "2", "坏版", errors.New("docs/a.md 读取失败\n堆栈") })
	failed := next(t, events)
	if failed.Error != "docs/a.md 读取失败" || failed.Version != first.Version {
		t.Errorf("失败事件 = %+v", failed)
	}
	if code, body := get(t, url); code != 200 || body != "旧版" {
		t.Errorf("失败后应保留旧版: %d %q", code, body)
	}
	late, cancelLate := subscribe(t, url)
	defer cancelLate()
	if e := next(t, late); e != failed {
		t.Errorf("新连接应立即得知当前错误: %+v", e)
	}

	// 内容改回原样：产物与旧版相同，也必须通知以清除错误
	f.set(func(f *fake) { f.snap, f.page, f.err = "3", "旧版", nil })
	if e := next(t, events); e != first {
		t.Errorf("恢复事件 = %+v, want %+v", e, first)
	}

	f.set(func(f *fake) { f.snapErr = errors.New("目录不可读") })
	if e := next(t, events); e.Error != "目录不可读" {
		t.Errorf("快照失败事件 = %+v", e)
	}
	f.set(func(f *fake) { f.snapErr = nil })
	if e := next(t, events); e != first {
		t.Errorf("快照恢复后应清除错误: %+v", e)
	}
}

// 逐拍推进，精确核对「连续两次一致才重建」与失败重试的节奏。
func TestTickRebuildsOnlyStableSnapshots(t *testing.T) {
	f := &fake{snap: "a"}
	s, err := New(f.source())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	f.onBuild = func(f *fake) { got = append(got, f.snap) }
	for _, f.snap = range []string{"a", "b", "c", "c", "c", "d", "c", "c", "e", "e", "e"} {
		s.tick()
	}
	if fmt.Sprint(got) != "[c e]" {
		t.Errorf("构建序列 = %v，应只在 c、e 稳定时各一次", got)
	}

	f.err, f.snap, got = errors.New("x"), "g", nil
	for range 2 + 2*(retryTicks+1) {
		s.tick()
	}
	if len(got) != 3 {
		t.Errorf("首次失败后应每 %d 拍重试一次，实际构建 %d 次", retryTicks+1, len(got))
	}
	f.snap = "h" // 源文件有新改动时不必等重试间隔
	s.tick()
	s.tick()
	if fmt.Sprint(got) != "[g g g h]" {
		t.Errorf("构建序列 = %v", got)
	}
}

// 首次构建也要复核快照：对外提供的第一个版本就必须前后一致。
func TestFirstVersionIsAlreadyConsistent(t *testing.T) {
	f := &fake{snap: "1", page: "新旧混杂", err: errors.New("读到一半")}
	f.onBuild = func(f *fake) {
		switch f.builds {
		case 1, 2: // 前一次构建失败，后一次构建成功但途中又有改动
			f.snap += "x"
		case 3:
			f.page = "一致"
		}
		if f.builds > 1 {
			f.err = nil
		}
	}
	s, err := newServer(f.source(), time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if got := page(s); got != "一致" || f.builds != 3 {
		t.Errorf("首个版本 = %q，构建 %d 次", got, f.builds)
	}
	first := s.state.Load()
	s.tick()
	s.tick()
	if s.state.Load() != first || f.builds != 3 {
		t.Error("源文件没有再变，不应重建或通知")
	}
}

func TestStableStartupNeitherWaitsNorRebuilds(t *testing.T) {
	f := &fake{}
	if _, err := newServer(f.source(), time.Hour); err != nil || f.builds != 1 {
		t.Errorf("err = %v，构建 %d 次", err, f.builds)
	}
}

func TestStartupGivesUpWhenFilesKeepChanging(t *testing.T) {
	f := &fake{onBuild: func(f *fake) { f.snap += "x" }}
	if _, err := newServer(f.source(), time.Millisecond); err == nil || !strings.Contains(err.Error(), "持续变动") || f.builds != startAttempts {
		t.Errorf("err = %v，构建 %d 次", err, f.builds)
	}
}

func TestStartupReportsFailedRecheck(t *testing.T) {
	f := &fake{onBuild: func(f *fake) { f.snapErr = errors.New("目录不可读") }}
	if _, err := newServer(f.source(), time.Millisecond); err == nil || err.Error() != "目录不可读" {
		t.Errorf("err = %v", err)
	}
}

// 构建后的复核本身失败时，与首拍读不到一样：保留旧版、上报错误，恢复后重新判稳。
func TestFailedRecheckIsReported(t *testing.T) {
	for _, buildErr := range []error{nil, errors.New("构建失败")} {
		f := &fake{snap: "A", page: "旧"}
		s, err := newServer(f.source(), time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		old := s.state.Load()
		check := func(step, body, errText string, sameVersion bool) {
			t.Helper()
			st := s.state.Load()
			if page(s) != body || st.err != errText || (st.version == old.version) != sameVersion {
				t.Errorf("构建错误 %v，%s：页面 %q 错误 %q 版本未变 %v", buildErr, step, page(s), st.err, st.version == old.version)
			}
		}
		f.snap, f.page, f.err = "B", "新旧混杂", buildErr
		f.onBuild = func(f *fake) { f.snapErr = errors.New("目录不可读") }
		s.tick()
		check("首次见到改动", "旧", "", true)
		s.tick()
		check("复核失败", "旧", "目录不可读", true)
		f.snapErr, f.onBuild, f.page, f.err = nil, nil, "新", nil
		s.tick()
		check("恢复后重新判稳", "旧", "目录不可读", true)
		s.tick()
		check("稳定后", "新", "", false)
	}
}

// 晚到的订阅者只收到当前版本，不会补收之前的；随后的改动照常送达。
func TestLateSubscriberSeesOnlyTheCurrentVersion(t *testing.T) {
	f := &fake{snap: "1", page: "一"}
	s, err := newServer(f.source(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s)
	defer ts.Close()
	edit := func(text string) string { // 改动一次并推进到稳定，返回新版本号
		f.set(func(f *fake) { f.snap, f.page = text, text })
		s.tick()
		s.tick()
		return s.state.Load().version
	}
	edit("二")
	current := edit("三")
	events, cancel := subscribe(t, ts.URL)
	defer cancel()
	if e := next(t, events); e.Version != current || e.Error != "" {
		t.Errorf("首个事件 = %+v，应为当前版本 %s", e, current)
	}
	latest := edit("四")
	if e := next(t, events); e.Version != latest {
		t.Errorf("次个事件 = %+v，应为 %s：中间不应夹有旧版本", e, latest)
	}
}

// page 直接向处理函数请求首页。
func page(s *Server) string {
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "localhost"
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w.Body.String()
}

func TestListenAddressIsAlwaysALoopbackLiteral(t *testing.T) {
	for addr, want := range map[string]string{
		"localhost:0": "127.0.0.1:0", "LocalHost:4173": "127.0.0.1:4173", "127.0.0.1:80": "127.0.0.1:80", "127.0.0.2:80": "127.0.0.2:80", "[::1]:0": "[::1]:0", "[0:0:0:0:0:0:0:1]:9": "[::1]:9",
	} {
		if got, err := literalAddr(addr); err != nil || got != want {
			t.Errorf("%s → %q %v，应为 %s", addr, got, err, want)
		}
	}
}

func TestIdenticalOutputDoesNotRefreshBrowsers(t *testing.T) {
	f := &fake{snap: "1", page: "同"}
	url, _ := start(t, f)
	events, cancel := subscribe(t, url)
	defer cancel()
	next(t, events)
	f.set(func(f *fake) { f.snap = "2" })
	deadline := time.Now().Add(3 * time.Second)
	for built := 0; built < 2; {
		f.set(func(f *fake) { built = f.builds })
		if time.Now().After(deadline) {
			t.Fatal("没有重建")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case e := <-events:
		t.Errorf("产物没变不应推送: %+v", e)
	case <-time.After(50 * time.Millisecond):
	}
}

// 页面要带上发送它的那个版本，浏览器才能判断自己是否过期；取页与推送必须出自同一份状态。
func TestPagesCarryTheVersionTheyWereServedFrom(t *testing.T) {
	const head = "<!DOCTYPE html>\n<html lang=\"zh-CN\" data-dev"
	f := &fake{snap: "1", page: head + ">甲 " + head + ">"}
	url, _ := start(t, f)
	events, cancel := subscribe(t, url)
	defer cancel()
	stamped := func(e event, text string) string {
		return head + ` data-version="` + e.Version + `">` + text + " " + head + ">" // 只标开头，不动正文
	}
	first := next(t, events)
	if _, body := get(t, url+"/"); body != stamped(first, "甲") {
		t.Errorf("首版页面 = %s", body)
	}
	res, err := (&http.Client{Timeout: 5 * time.Second}).Head(url + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if want := int64(len(stamped(first, "甲"))); res.ContentLength != want {
		t.Errorf("HEAD 的长度 = %d，应与正文一致，为 %d", res.ContentLength, want)
	}

	f.set(func(f *fake) { f.snap, f.err = "2", errors.New("坏了") })
	if e := next(t, events); e.Error == "" || e.Version != first.Version {
		t.Errorf("只报错时版本不应变化: %+v，原为 %+v", e, first)
	}
	if _, body := get(t, url+"/"); body != stamped(first, "甲") {
		t.Errorf("只报错时页面不应变化: %s", body)
	}

	f.set(func(f *fake) { f.snap, f.err, f.page = "3", nil, head+">乙 "+head+">" })
	second := next(t, events)
	if _, body := get(t, url+"/"); second.Version == first.Version || body != stamped(second, "乙") {
		t.Errorf("重建后 %+v 的页面 = %s", second, body)
	}
}

func TestConcurrentReadersDuringRebuildsAndShutdownLeaksNothing(t *testing.T) {
	http.DefaultClient.CloseIdleConnections()
	before := runtime.NumGoroutine()
	f := &fake{snap: "0", page: "0"}
	url, stop := start(t, f)

	const readers, rounds = 8, 20
	var ready, finished sync.WaitGroup
	for range readers {
		ready.Add(1)
		finished.Add(1)
		events, cancel := subscribe(t, url)
		go func() {
			defer finished.Done()
			defer cancel()
			seen := map[string]bool{}
			for e := range events {
				if len(seen) == 0 {
					ready.Done()
				}
				seen[e.Version] = true
			}
			if len(seen) < 2 {
				t.Errorf("只看到 %d 个版本", len(seen))
			}
		}()
	}
	ready.Wait()
	for i := 1; i <= rounds; i++ {
		f.set(func(f *fake) { f.snap, f.page = fmt.Sprint(i), fmt.Sprint(i) })
		get(t, url)
		time.Sleep(5 * time.Millisecond)
	}
	deadline := time.Now().Add(3 * time.Second)
	for body := ""; body != fmt.Sprint(rounds); _, body = get(t, url) {
		if time.Now().After(deadline) {
			t.Fatalf("最终版本未生效，停在 %s", body)
		}
	}
	stop() // SSE 连接仍开着，也必须及时退出
	finished.Wait()
	http.DefaultClient.CloseIdleConnections()
	for deadline := time.Now().Add(3 * time.Second); runtime.NumGoroutine() > before; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			buf := make([]byte, 1<<16)
			t.Fatalf("协程泄漏：%d → %d\n%s", before, runtime.NumGoroutine(), buf[:runtime.Stack(buf, true)])
		}
	}
}
