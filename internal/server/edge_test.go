package server

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func quiet(t *testing.T, events <-chan event) {
	t.Helper()
	select {
	case e, ok := <-events:
		t.Errorf("不应再有事件: %+v（连接仍在: %v）", e, ok)
	case <-time.After(80 * time.Millisecond):
	}
}

// 构建失败后源文件没有再变，故障消除时也必须自行恢复。
func TestRecoversFromTransientBuildFailureWithoutFurtherEdits(t *testing.T) {
	f := &fake{snap: "1", page: "旧"}
	url, _ := start(t, f)
	events, cancel := subscribe(t, url)
	defer cancel()
	first := next(t, events)
	f.set(func(f *fake) { f.snap, f.page, f.err = "2", "新", errors.New("暂时读不到") })
	if e := next(t, events); e.Error != "暂时读不到" || e.Version != first.Version {
		t.Fatalf("失败事件 = %+v", e)
	}
	quiet(t, events) // 重试仍失败时不重复通知
	f.set(func(f *fake) { f.err = nil })
	if e := next(t, events); e.Error != "" || e.Version == first.Version {
		t.Errorf("恢复事件 = %+v", e)
	}
	if _, body := get(t, url); body != "新" {
		t.Errorf("恢复后首页 = %q", body)
	}
	quiet(t, events)
}

func TestFailedBuildsAreRetriedAtALimitedRate(t *testing.T) {
	f := &fake{snap: "1"}
	start(t, f)
	f.set(func(f *fake) { f.snap, f.err = "2", errors.New("x") })
	time.Sleep(200 * time.Millisecond) // 约 40 拍
	f.set(func(f *fake) {
		if f.builds < 3 || f.builds > 15 {
			t.Errorf("40 拍内构建了 %d 次，应持续重试但有间隔", f.builds)
		}
	})
}

// 空仓库的快照是合法的空串，不能与「没有样本」混淆。
func TestRecoversToAnEmptyRepo(t *testing.T) {
	f := &fake{snap: "", page: "空站"}
	url, _ := start(t, f)
	events, cancel := subscribe(t, url)
	defer cancel()
	first := next(t, events)
	f.set(func(f *fake) { f.snapErr = errors.New("目录不可读") })
	if e := next(t, events); e.Error != "目录不可读" {
		t.Fatalf("事件 = %+v", e)
	}
	if _, body := get(t, url); body != "空站" {
		t.Errorf("出错期间应保留旧页: %q", body)
	}
	f.set(func(f *fake) { f.snapErr = nil })
	if e := next(t, events); e != first {
		t.Errorf("恢复事件 = %+v，应为 %+v", e, first)
	}
	quiet(t, events)
}

// 构建途中源文件又变了，产物可能新旧混杂，不得发布。
func TestBuildOverlappingAnEditIsDiscarded(t *testing.T) {
	f := &fake{snap: "1", page: "一"}
	url, _ := start(t, f)
	events, cancel := subscribe(t, url)
	defer cancel()
	next(t, events)
	f.set(func(f *fake) {
		f.snap = "2"
		f.onBuild = func(f *fake) {
			if f.snap == "2" {
				f.snap, f.page = "3", "新旧混杂"
			} else {
				f.page = "三"
			}
		}
	})
	next(t, events)
	if _, body := get(t, url); body != "三" {
		t.Errorf("首个通知对应的页面 = %q", body)
	}
	quiet(t, events)
}

func TestMalformedHostsAndAddressesAreRejected(t *testing.T) {
	s, err := New((&fake{page: "home"}).source())
	if err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]int{
		"localhost": 200, "127.0.0.1:1": 200, "127.9.9.9": 200, "[::1]:65535": 200, "[::1]": 200,
		"localhost:nope": 403, "localhost:": 403, "localhost:-1": 403, "localhost:+80": 403, "[::1]:65536": 403, "127.0.0.1:99999999999": 403,
		"[[::1]]": 403, "[::1": 403, "::1": 403, "::1:80": 403, "[127.0.0.1]:80": 403, "[localhost]": 403, "127.0.0.1:80:80": 403, "[::1]x:80": 403, " localhost": 403,
	} {
		r := httptest.NewRequest("GET", "http://placeholder/", nil)
		r.Host = host
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("Host %q: %d，应为 %d", host, w.Code, want)
		}
	}
	for _, addr := range []string{"127.0.0.1", "127.0.0.1:", "127.0.0.1:65536", "127.0.0.1:http", "localhost:-1", "[[::1]]:0", "::1:0", "[127.0.0.1]:0"} {
		if ln, err := Listen(addr); !errors.Is(err, ErrAddr) {
			t.Errorf("%q 应判为参数非法: %v", addr, err)
			if err == nil {
				ln.Close()
			}
		}
	}
}

// 浏览器会预先建立连接而不发请求，这类连接不能拖慢退出。
func TestShutdownDoesNotWaitForSilentConnections(t *testing.T) {
	url, stop := start(t, &fake{})
	conn, err := net.Dial("tcp", strings.TrimPrefix(url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	get(t, url) // 按到达次序接受，此时上面的连接必已被接受
	begin := time.Now()
	stop()
	if d := time.Since(begin); d > time.Second {
		t.Errorf("退出用了 %v", d)
	}
	conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := conn.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Errorf("连接应已关闭: %v", err)
	}
}

// pipes 用无缓冲的内存管道充当监听器，对端不读时服务端立即写阻塞。
type pipes struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newPipes() *pipes { return &pipes{conns: make(chan net.Conn), closed: make(chan struct{})} }

func (p *pipes) Accept() (net.Conn, error) {
	select {
	case c := <-p.conns:
		return c, nil
	case <-p.closed:
		return nil, net.ErrClosed
	}
}
func (p *pipes) Close() error   { p.once.Do(func() { close(p.closed) }); return nil }
func (p *pipes) Addr() net.Addr { return &net.UnixAddr{} }

type watched struct {
	net.Conn
	closed chan struct{}
	once   *sync.Once
}

func (w watched) Close() error { w.once.Do(func() { close(w.closed) }); return w.Conn.Close() }

// open 建立连接并请求 path，返回客户端一侧与「服务端已关闭该连接」的信号。
func (p *pipes) open(t *testing.T, path string) (net.Conn, <-chan struct{}) {
	t.Helper()
	client, srv := net.Pipe()
	t.Cleanup(func() { client.Close() })
	w := watched{srv, make(chan struct{}), new(sync.Once)}
	select {
	case p.conns <- w:
	case <-time.After(5 * time.Second):
		t.Fatal("服务没有接受连接")
	}
	client.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(client, "GET "+path+" HTTP/1.1\r\nHost: localhost\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	return client, w.closed
}

func TestStalledSubscriberIsDroppedWithoutHurtingOthers(t *testing.T) {
	t.Parallel()
	f, ln := &fake{snap: "1", page: "一"}, newPipes()
	stop := serve(t, f, ln)
	_, stalled := ln.open(t, EventsPath) // 从不读取

	healthy, _ := ln.open(t, EventsPath)
	events := make(chan string, 8)
	go func() {
		for sc := bufio.NewScanner(healthy); sc.Scan(); {
			if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				events <- data
			}
		}
	}()
	receive := func() string {
		select {
		case e := <-events:
			return e
		case <-time.After(time.Second):
			t.Fatal("正常订阅者 1 秒内没有收到事件")
			return ""
		}
	}
	first := receive()
	f.set(func(f *fake) { f.snap, f.page = "2", "二" })
	if receive() == first {
		t.Error("正常订阅者应收到新版本")
	}
	select {
	case <-stalled:
	case <-time.After(4 * time.Second):
		t.Error("不收数据的连接没有被释放")
	}
	time.Sleep(100 * time.Millisecond)
	f.set(func(f *fake) { f.snap, f.page = "3", "三" })
	receive() // 写时限只约束单次写入，空闲连接不受影响
	stop()
}

func TestShutdownReleasesStalledSubscriber(t *testing.T) {
	t.Parallel()
	ln := newPipes()
	stop := serve(t, &fake{}, ln)
	_, stalled := ln.open(t, EventsPath)
	time.Sleep(50 * time.Millisecond) // 等处理函数进入写阻塞
	stop()
	select {
	case <-stalled:
	default:
		t.Error("退出后连接仍未关闭")
	}
}

type deadlines struct {
	*httptest.ResponseRecorder
	t    *testing.T
	last time.Time
}

func (d *deadlines) SetWriteDeadline(at time.Time) error { d.last = at; return nil }

func (d *deadlines) Write(b []byte) (int, error) {
	if left := time.Until(d.last); left <= 0 || left > graceful {
		d.t.Errorf("写入时的时限不合理: %v", left)
	}
	return d.ResponseRecorder.Write(b)
}

// 写时限只约束单次写入，写完即清除，HEAD 请求也不例外。
func TestWriteDeadlineIsClearedAfterEveryWrite(t *testing.T) {
	s, err := New((&fake{}).source())
	if err != nil {
		t.Fatal(err)
	}
	w := &deadlines{ResponseRecorder: httptest.NewRecorder(), t: t}
	r := httptest.NewRequest("HEAD", EventsPath, nil)
	r.Host = "localhost"
	s.ServeHTTP(w, r)
	if w.Code != 200 || !w.last.IsZero() {
		t.Errorf("状态 %d，遗留时限 %v", w.Code, w.last)
	}
}

// 退出时，已经在处理的请求应完整返回，而不是随空闲连接一起被切断。
func TestShutdownLetsInFlightResponsesFinish(t *testing.T) {
	t.Parallel()
	ln := newPipes()
	stop := serve(t, &fake{page: "完整内容"}, ln)
	client, _ := ln.open(t, "/")
	time.Sleep(50 * time.Millisecond) // 等响应写到一半（对端还没读）
	stopped := make(chan struct{})
	go func() { defer close(stopped); stop() }()
	time.Sleep(50 * time.Millisecond) // 此时已进入退出流程
	client.SetReadDeadline(time.Now().Add(time.Second))
	res, err := http.ReadResponse(bufio.NewReader(client), nil)
	if err != nil {
		t.Fatal(err)
	}
	if body, err := io.ReadAll(res.Body); err != nil || string(body) != "完整内容" {
		t.Errorf("响应 = %q %v", body, err)
	}
	<-stopped
}

// 宽限期后仍不收数据的连接要强制断开，且这仍算正常退出。
func TestShutdownForcesOutConnectionsThatNeverRead(t *testing.T) {
	t.Parallel()
	ln := newPipes()
	stop := serve(t, &fake{page: "x"}, ln)
	_, stalled := ln.open(t, "/")
	time.Sleep(50 * time.Millisecond)
	stop()
	select {
	case <-stalled:
	case <-time.After(time.Second):
		t.Error("宽限期后连接仍未关闭")
	}
}

func TestRunReportsListenerFailure(t *testing.T) {
	s, err := New((&fake{}).source())
	if err != nil {
		t.Fatal(err)
	}
	ln, done := newPipes(), make(chan error, 1)
	go func() { done <- s.Run(context.Background(), ln) }()
	ln.Close()
	select {
	case err := <-done:
		if !errors.Is(err, net.ErrClosed) {
			t.Errorf("Run = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Error("监听失效后 Run 没有返回")
	}
}
