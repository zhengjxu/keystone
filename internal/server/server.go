// Package server 提供本机回环预览：分发内存中的整站产物，轮询源文档并通过 SSE 通知浏览器。
package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// CSP 是随每个响应下发的内容安全策略；connect-src 只为 SSE 放行同源。
const CSP = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'"

// EventsPath 是 SSE 端点。每条消息为 {"version","error"}，连接建立时先发当前状态。
const EventsPath = "/_ci/events"

// Source 是服务的数据来源。
type Source struct {
	Snapshot func() (string, error)            // 源文档元信息指纹
	Build    func() (map[string][]byte, error) // 整站产物：路径 → 字节
}

// Server 持有当前对外提供的一版站点。
type Server struct {
	src      Source
	interval time.Duration
	state    atomic.Pointer[state]

	// 以下只由轮询协程读写。快照用指针保存：空仓库的快照是合法的空串，nil 才表示没有。
	last  *string // 上一拍取得的快照
	built *string // 当前页面所对应的快照；为 nil 时必须重建
	rest  int     // 构建失败后还要歇几拍再重试
}

const (
	startAttempts = 5               // 首次构建途中源文件有改动时，最多构建几次
	retryTicks    = 4               // 构建失败后的重试间隔
	writeWait     = 2 * time.Second // SSE 单次写入的时限，须短于退出宽限期
	graceful      = 3 * time.Second // 退出宽限期
)

// state 发布后不再修改；被下一版取代时关闭 replaced，所有 SSE 连接据此醒来。
type state struct {
	files    map[string][]byte
	version  string
	err      string
	replaced chan struct{}
}

// New 完成首次构建；失败即返回错误，因为此时没有旧版可用。
func New(src Source) (*Server, error) { return newServer(src, 500*time.Millisecond) }

func newServer(src Source, interval time.Duration) (*Server, error) {
	s := &Server{src: src, interval: interval}
	for i := range startAttempts {
		if i > 0 {
			time.Sleep(interval)
		}
		snap, err := src.Snapshot()
		if err != nil {
			return nil, err
		}
		files, buildErr := src.Build()
		changed, err := s.changed(snap)
		if err != nil {
			return nil, err
		}
		if changed {
			continue
		}
		if buildErr != nil {
			return nil, buildErr
		}
		s.last, s.built = &snap, &snap
		s.state.Store(newState(files, ""))
		return s, nil
	}
	return nil, fmt.Errorf("仓库文件持续变动，构建 %d 次都没有得到前后一致的内容，请稍后重试", startAttempts)
}

// changed 在构建之后复核快照。源文件若已改动，产物可能新旧混杂，连同构建错误一起作废。
func (s *Server) changed(snap string) (bool, error) {
	now, err := s.src.Snapshot()
	return now != snap, err
}

func newState(files map[string][]byte, errText string) *state {
	h := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(h, "%s\x00%d\x00", name, len(files[name]))
		h.Write(files[name])
	}
	return &state{files, hex.EncodeToString(h.Sum(nil)[:8]), errText, make(chan struct{})}
}

// Run 在 ln 上提供服务并持续轮询，直到 ctx 取消；返回时监听与轮询均已停止，连接均已关闭。
func (s *Server) Run(ctx context.Context, ln net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var silent sync.Map // 已连上但还没发出请求的连接，如浏览器预连接；Shutdown 会一直等它们，须主动关闭
	srv := &http.Server{
		Handler:           s,
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx }, // 取消后 SSE 随之退出
		ConnState: func(c net.Conn, st http.ConnState) {
			if st != http.StateNew {
				silent.Delete(c)
				return
			}
			silent.Store(c, nil)
			if ctx.Err() != nil { // 下方遍历之后才到的连接
				c.Close()
			}
		},
	}
	polled, served := make(chan struct{}), make(chan error, 1)
	go func() { defer close(polled); s.poll(ctx) }()
	go func() {
		err := srv.Serve(ln)
		cancel() // 监听异常时同样走退出流程
		served <- err
	}()

	<-ctx.Done()
	silent.Range(func(c, _ any) bool { c.(net.Conn).Close(); return true })
	grace, done := context.WithTimeout(context.Background(), graceful)
	defer done()
	if srv.Shutdown(grace) != nil {
		srv.Close() // 宽限期后仍未结束的连接强制断开，这也是正常退出
	}
	<-polled
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *Server) poll(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tick()
		}
	}
}

// tick 取一次快照：与当前页面不同且连续两次一致才重建，避免读到写了一半的文件。
func (s *Server) tick() {
	snap, err := s.src.Snapshot()
	if err != nil {
		s.lose(err)
		return
	}
	stable := s.last != nil && *s.last == snap
	s.last = &snap
	switch {
	case !stable:
		s.rest = 0
		return
	case s.built != nil && *s.built == snap:
		return
	case s.rest > 0:
		s.rest--
		return
	}
	files, buildErr := s.src.Build()
	changed, err := s.changed(snap)
	if err != nil {
		s.lose(err)
		return
	}
	if changed {
		s.last = nil // 丢弃这次结果，重新判稳
		return
	}
	s.publish(files, buildErr)
	if buildErr != nil {
		s.built, s.rest = nil, retryTicks
		return
	}
	s.built = &snap
}

// lose 处理取不到快照的情形：保留旧页并报错，恢复后重新判稳、重建。
func (s *Server) lose(err error) {
	s.publish(nil, err)
	s.last, s.built = nil, nil
}

// publish 原子替换当前版本；构建失败时保留旧产物，只更新错误摘要。内容与错误都没变则不打扰浏览器。
func (s *Server) publish(files map[string][]byte, err error) {
	old, errText := s.state.Load(), ""
	if err != nil {
		files, errText = old.files, summary(err)
	}
	next := newState(files, errText)
	if next.version == old.version && next.err == old.err {
		return
	}
	s.state.Store(next)
	close(old.replaced)
}

// summary 取错误首行，过长则截断。
func summary(err error) string {
	text, _, _ := strings.Cut(err.Error(), "\n")
	if r := []rune(text); len(r) > 200 {
		return string(r[:200]) + "…"
	}
	return text
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", CSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	_, _, trusted := loopback(r.Host)
	switch {
	case !trusted:
		http.Error(w, "只接受本机地址访问", http.StatusForbidden)
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		h.Set("Allow", "GET, HEAD")
		http.Error(w, "只支持读取", http.StatusMethodNotAllowed)
	case r.URL.Path == EventsPath:
		s.events(w, r)
	default:
		s.file(w, r)
	}
}

// devMark 是预览页的开头，静态导出的页面没有 data-dev。
const devMark = `<html lang="zh-CN" data-dev`

func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	st := s.state.Load()
	body, ok := st.files[name]
	if !ok {
		http.Error(w, "没有这个页面: "+name, http.StatusNotFound)
		return
	}
	if path.Ext(name) == ".html" { // 标上出自哪个版本，页面据此与推送比对；发送时才标，版本号仍只取决于产物本身
		body = bytes.Replace(body, []byte(devMark), []byte(devMark+` data-version="`+st.version+`"`), 1)
	}
	w.Header().Set("Content-Type", contentType(name))
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method == http.MethodGet {
		w.Write(body)
	}
}

// contentTypes 写死而不用 mime 包，避免结果随操作系统变化。
var contentTypes = map[string]string{
	".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8",
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml",
}

func contentType(name string) string {
	if t := contentTypes[strings.ToLower(path.Ext(name))]; t != "" {
		return t
	}
	return "text/plain; charset=utf-8"
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	conn := http.NewResponseController(w)
	for {
		st := s.state.Load()
		data, _ := json.Marshal(map[string]string{"version": st.version, "error": st.err})
		conn.SetWriteDeadline(time.Now().Add(writeWait)) // 客户端不收数据时放弃它
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil || conn.Flush() != nil {
			return
		}
		conn.SetWriteDeadline(time.Time{}) // 空闲等待不限时
		if r.Method == http.MethodHead {
			return
		}
		select {
		case <-st.replaced:
		case <-r.Context().Done():
			return
		}
	}
}

// ErrAddr 表示监听地址参数非法，区别于端口被占用等运行错误。
var ErrAddr = errors.New("监听地址无效")

// Listen 只允许绑定本机回环地址；地址不合法时返回 ErrAddr。
func Listen(addr string) (net.Listener, error) {
	literal, err := literalAddr(addr)
	if err != nil {
		return nil, err
	}
	return net.Listen("tcp", literal)
}

// literalAddr 把监听地址换成 IP 字面量，使实际绑定不受系统域名解析影响。
func literalAddr(addr string) (string, error) {
	ip, port, ok := loopback(addr)
	if !ok || port == "" {
		return "", fmt.Errorf("%w: %q 不是本机回环地址加端口", ErrAddr, addr)
	}
	return net.JoinHostPort(ip, port), nil
}

var hostPortRe = regexp.MustCompile(`^(?:\[([0-9A-Fa-f:.]+)\]|([^\[\]:]+))(?::(\d{1,5}))?$`)

// loopback 解析 host 或 host:port：主机须为 localhost 或回环 IP，IPv6 必须带方括号，端口须为 0–65535。
// Host 请求头也用它校验，以拦截 DNS 重绑定。
func loopback(hostport string) (ip, port string, ok bool) {
	m := hostPortRe.FindStringSubmatch(hostport)
	if m == nil {
		return "", "", false
	}
	v6, host, port := m[1], m[2], m[3]
	if n, _ := strconv.Atoi(port); n > 65535 {
		return "", "", false
	}
	if strings.EqualFold(host, "localhost") {
		return "127.0.0.1", port, true
	}
	addr, err := netip.ParseAddr(v6 + host)
	return addr.String(), port, err == nil && addr.IsLoopback() && addr.Is6() == (v6 != "")
}
