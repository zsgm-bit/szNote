// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 szNote authors <https://github.com/zsgm-bit/szNote>
// 授权：Apache License 2.0（全文见 LICENSE）。

package main

// 日志与审计：
//   - 系统日志 system.log：进程运行状态、配置加载、异常、清理任务（给人排障看）
//   - 操作日志 audit.log：所有状态变更 / 鉴权 / 数据外带事件（JSON Lines + HMAC 链，给审计看）
//
// 两条通道物理分离、各自按大小轮转，磁盘占用有硬上限；请求路径只做一次非阻塞入队，
// 序列化、HMAC、落盘全部在后台 goroutine 批量完成，业务请求不被 I/O 拖慢。

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// logSettings 只在进程启动时装配一次；热加载不重开日志文件（避免运行期切换句柄）
type logSettings struct {
	enabled    bool
	dir        string // 空 = <data_dir>/logs；显式路径可指向独立的 logs 挂载
	sysMaxMB   int
	sysKeep    int
	auditMaxMB int
	auditKeep  int
	auditReads bool // 记录正文/附件「读取」事件（合规要求访问留痕时开启，日志量会上升）
	flushMS    int
}

var logCfg logSettings

// applyLogSettings 从文件配置装配日志设置，并允许容器用环境变量覆盖。
// 数值做钳制，避免用户误填 0/负数导致无限轮转或磁盘爆掉。
func applyLogSettings(fc fileConfig) {
	clamp := func(v, lo, hi, def int) int {
		if v <= 0 {
			return def
		}
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	c := logSettings{
		enabled:    fc.Logging.Enabled,
		dir:        strings.TrimSpace(fc.Logging.Dir),
		sysMaxMB:   clamp(fc.Logging.SystemMaxMB, 1, 64, 4),
		sysKeep:    clamp(fc.Logging.SystemKeep, 1, 20, 3),
		auditMaxMB: clamp(fc.Logging.AuditMaxMB, 1, 64, 8),
		auditKeep:  clamp(fc.Logging.AuditKeep, 1, 20, 4),
		auditReads: fc.Logging.AuditReads,
		flushMS:    clamp(fc.Logging.FlushMS, 50, 5000, 500),
	}
	if v := envOr("SZN_LOG_DIR", ""); v != "" {
		c.dir = v
	}
	if n, ok := envIntSet("SZN_LOG_ENABLED"); ok {
		c.enabled = n != 0
	}
	if n, ok := envIntSet("SZN_AUDIT_READS"); ok {
		c.auditReads = n != 0
	}
	logCfg = c
}

// effectiveLogDir 解析日志目录；默认落在 data_dir/logs，保证 docker 只挂 data 时也可写
func effectiveLogDir() string {
	if logCfg.dir != "" {
		return logCfg.dir
	}
	return filepath.Join(dataDir, "logs")
}

// ---------- 按大小轮转的文件写入器 ----------

type rotatedWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	keep     int
	f        *os.File
	size     int64
}

func newRotatedWriter(path string, maxBytes int64, keep int) (*rotatedWriter, error) {
	w := &rotatedWriter{path: path, maxBytes: maxBytes, keep: keep}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *rotatedWriter) open() error {
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	w.f, w.size = f, fi.Size()
	return nil
}

func (w *rotatedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		if err := w.open(); err != nil {
			return 0, err
		}
	}
	// 单批就超过上限时也只轮转一次；w.size>0 保证不会在空文件上反复轮转
	if w.maxBytes > 0 && w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	return n, err
}

// rotate 从旧到新滚动 .N 后缀。keep 表示「总文件数」（当前 + keep-1 份归档），
// 因此磁盘硬上限严格是 maxBytes × keep。从大到小重命名保证目标不存在
// （Windows 上 os.Rename 不允许覆盖已存在文件）。
func (w *rotatedWriter) rotate() error {
	if w.f != nil {
		_ = w.f.Close()
		w.f = nil
	}
	if w.keep <= 1 {
		_ = os.Remove(w.path) // 只保留当前文件：直接丢弃旧内容
		return w.open()
	}
	_ = os.Remove(fmt.Sprintf("%s.%d", w.path, w.keep-1))
	for i := w.keep - 2; i >= 1; i-- {
		old := fmt.Sprintf("%s.%d", w.path, i)
		if _, err := os.Stat(old); err == nil {
			if err := os.Rename(old, fmt.Sprintf("%s.%d", w.path, i+1)); err != nil {
				return err
			}
		}
	}
	if err := os.Rename(w.path, w.path+".1"); err != nil && !os.IsNotExist(err) {
		return err
	}
	return w.open()
}

// ---------- 操作日志（审计） ----------

// auditEvent 是请求路径里构造的轻量结构；所有重活留给后台 goroutine
type auditEvent struct {
	ts     time.Time
	actor  string
	ip     string
	ua     string
	event  string
	target string
	status int
	detail string
}

type auditLogger struct {
	ch         chan auditEvent
	w          *rotatedWriter
	key        []byte
	kid        string // 密钥指纹（8 hex），用于识别密钥轮换
	seq        uint64
	prev       string // 上一条记录的 hash，构成哈希链
	dropped    atomic.Uint64
	writeErr   atomic.Uint64
	quit       chan struct{}
	done       chan struct{}
	stopOnce   sync.Once
	flushEvery time.Duration
}

var auditInst *auditLogger // 启动后只读；nil = 审计关闭或初始化失败

// loadAuditKey 读取（或首次生成）持久化的 HMAC 密钥。
// 密钥落盘后跨重启可继续校验同一条链；0600 + 目录 0700 保护。
func loadAuditKey(dir string) ([]byte, string, error) {
	p := filepath.Join(dir, ".audit.key")
	keyID := func(k []byte) string {
		s := sha256.Sum256(k)
		return hex.EncodeToString(s[:4])
	}
	if b, err := os.ReadFile(p); err == nil && len(b) >= 32 {
		return b[:32], keyID(b[:32]), nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, "", err
	}
	if err := os.WriteFile(p, key, 0o600); err != nil {
		return nil, "", err
	}
	return key, keyID(key), nil
}

// resume 续上 seq 与哈希链，避免重启造成断链。
// 候选按「新 → 旧」：当前文件 → .1 → .2 …；当前文件可能刚轮转完还是空的，
// 此时必须回退到最近归档，否则新第一条的 prev 会是空串、校验器报链断裂。
// 密钥指纹不匹配说明密钥被换过（例如日志目录被清空），链从新代次重新开始，
// 校验命令会明确报告轮换点而不是误报「被篡改」。
func (a *auditLogger) resume() {
	paths := []string{a.w.path}
	for i := 1; i <= 20; i++ {
		paths = append(paths, fmt.Sprintf("%s.%d", a.w.path, i))
	}
	for _, p := range paths {
		last, ok := lastAuditLine(p)
		if !ok {
			continue
		}
		if kid, _ := last["kid"].(string); kid != a.kid {
			return
		}
		if s, ok := last["seq"].(json.Number); ok {
			if n, err := s.Int64(); err == nil && n > 0 {
				a.seq = uint64(n)
			}
		}
		if h, ok := last["hash"].(string); ok {
			a.prev = h
		}
		return
	}
}

// lastAuditLine 只读文件尾部 64KB 找最后一条完整记录，避免启动时扫全量日志
func lastAuditLine(p string) (map[string]any, bool) {
	f, err := os.Open(p)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.Size() == 0 {
		return nil, false
	}
	start := fi.Size() - 64<<10
	if start < 0 {
		start = 0
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return nil, false
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, false
	}
	lines := bytes.Split(bytes.TrimRight(b, "\n"), []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		line := bytes.TrimSpace(lines[i])
		if len(line) == 0 {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.UseNumber()
		var m map[string]any
		if dec.Decode(&m) == nil && m["hash"] != nil {
			return m, true
		}
	}
	return nil, false
}

func (a *auditLogger) run() {
	defer close(a.done)
	tick := time.NewTicker(a.flushEvery)
	defer tick.Stop()
	buf := make([]auditEvent, 0, 64)
	flush := func() {
		if d := a.dropped.Swap(0); d > 0 {
			// 队列溢出 = 审计完整性告警，写进链里并同时提醒运维
			buf = append(buf, auditEvent{
				ts: time.Now(), event: "audit.overflow", status: 0,
				detail: fmt.Sprintf("dropped=%d (raise logging.flush_ms or reduce traffic)", d),
			})
			log.Printf("audit: WARNING queue full, %d event(s) not recorded", d)
		}
		if len(buf) == 0 {
			return
		}
		a.flush(buf)
		buf = buf[:0]
	}
	for {
		select {
		case ev := <-a.ch:
			buf = append(buf, ev)
			if len(buf) >= 64 {
				flush()
			}
		case <-tick.C:
			flush()
		case <-a.quit:
			for {
				select {
				case ev := <-a.ch:
					buf = append(buf, ev)
				default:
					flush()
					return
				}
			}
		}
	}
}

// flush 把一批事件序列化成 JSON Lines，串成 HMAC 链，一次 Write 落盘。
// hash = HMAC-SHA256(key, prevHash || "\n" || canonicalJSON)
// canonicalJSON 用 map 序列化（键按字典序稳定），校验端用 UseNumber 复现同一字节串。
func (a *auditLogger) flush(evs []auditEvent) {
	var out bytes.Buffer
	for _, ev := range evs {
		ts := ev.ts
		if ts.IsZero() {
			ts = time.Now()
		}
		a.seq++
		m := map[string]any{
			"v":      1,
			"ts":     ts.UTC().Format(time.RFC3339Nano),
			"seq":    a.seq,
			"prev":   a.prev,
			"kid":    a.kid,
			"actor":  ev.actor,
			"ip":     ev.ip,
			"ua":     truncateRunes(ev.ua, 120),
			"event":  ev.event,
			"target": ev.target,
			"status": ev.status,
			"result": auditResult(ev.status),
			"detail": ev.detail,
		}
		canonical, err := json.Marshal(m)
		if err != nil {
			continue
		}
		mac := hmac.New(sha256.New, a.key)
		_, _ = mac.Write([]byte(a.prev))
		_, _ = mac.Write([]byte{'\n'})
		_, _ = mac.Write(canonical)
		h := hex.EncodeToString(mac.Sum(nil))
		m["hash"] = h
		line, err := json.Marshal(m)
		if err != nil {
			continue
		}
		out.Write(line)
		out.WriteByte('\n')
		a.prev = h
	}
	if out.Len() == 0 {
		return
	}
	if _, err := a.w.Write(out.Bytes()); err != nil {
		n := a.writeErr.Add(1)
		if n == 1 || n%100 == 0 {
			log.Printf("audit: write failed (%d batches): %v", n, err)
		}
	}
}

func (a *auditLogger) stop() {
	a.stopOnce.Do(func() { close(a.quit) })
	<-a.done
}

func auditResult(s int) string {
	switch {
	case s == 0:
		return "internal"
	case s >= 200 && s < 300:
		return "ok"
	case s == 304:
		return "cached"
	case s == 401 || s == 403:
		return "denied"
	case s == 409:
		return "conflict"
	case s == 413:
		return "too_large"
	case s == 429:
		return "throttled"
	case s >= 500:
		return "error"
	default:
		return "rejected"
	}
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// emitAudit 请求路径唯一入口：非阻塞入队，队列满只计数不阻塞业务
func emitAudit(ev auditEvent) {
	a := auditInst
	if a == nil {
		return
	}
	select {
	case a.ch <- ev:
	default:
		a.dropped.Add(1)
	}
}

// ---------- 采集：集中在 HTTP 中间件，不侵入各业务 handler ----------

type auditResponseWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *auditResponseWriter) WriteHeader(code int) {
	if !w.wrote {
		w.status, w.wrote = code, true
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *auditResponseWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.status, w.wrote = http.StatusOK, true
	}
	return w.ResponseWriter.Write(b)
}
func (w *auditResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
func (w *auditResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// classifyAudit 把 method+path 映射成稳定的事件名。
// 只取 URL.Path，绝不记录 RawQuery（附件令牌 ntok 在 query 里）、任何请求头/正文/凭据。
func classifyAudit(r *http.Request) (auditEvent, bool) {
	p, m := r.URL.Path, r.Method
	seg := strings.Split(strings.Trim(p, "/"), "/")
	reads := logCfg.auditReads
	e := auditEvent{}

	// 高频且无审计价值的探测与静态资源，直接放行
	if m == "GET" && (p == "/" || p == "/favicon.ico" || p == "/api/health" ||
		p == "/api/session" || p == "/api/transfer" || p == "/api/transfer/info" ||
		p == "/transfer" || strings.HasPrefix(p, "/static/")) {
		return e, false
	}

	switch {
	case p == "/api/login" && m == "POST":
		e.event = "auth.login"
	case p == "/api/logout" && m == "POST":
		e.event = "auth.logout"

	case len(seg) >= 2 && seg[0] == "api" && seg[1] == "transfer":
		switch {
		case p == "/api/transfer/init" && m == "POST":
			e.event = "transfer.init"
		case p == "/api/transfer/download" && m == "GET":
			e.event = "transfer.download" // 数据外带，默认留痕
		case len(seg) == 3 && m == "DELETE":
			e.event, e.target = "transfer.delete", seg[2]
		case len(seg) == 4 && seg[3] == "chunk" && m == "PUT":
			return e, false // 分片上传高频，由 init/complete 覆盖该操作
		case len(seg) == 4 && seg[3] == "complete" && m == "POST":
			e.event, e.target = "transfer.complete", seg[2]
		default:
			e.event = "http." + m + "." + p
		}

	case len(seg) >= 2 && seg[0] == "api":
		slug := seg[1]
		e.target = slug
		rest := seg[2:]
		switch {
		case len(rest) == 0 && m == "PUT":
			e.event = "note.save"
		case len(rest) == 0 && m == "GET":
			if !reads {
				return e, false
			}
			e.event = "note.read"
		case len(rest) == 1 && rest[0] == "raw" && (m == "PUT" || m == "POST"):
			e.event = "note.save.raw"
		case len(rest) == 1 && rest[0] == "raw" && m == "GET":
			if !reads {
				return e, false
			}
			e.event = "note.read.raw"
		case len(rest) == 1 && rest[0] == "upload" && m == "POST":
			e.event = "note.attach.upload"
		case len(rest) == 1 && rest[0] == "password" && m == "POST":
			e.event = "note.password"
		case len(rest) == 1 && rest[0] == "export" && m == "GET":
			e.event = "note.export"
		case len(rest) == 1 && rest[0] == "ntok" && m == "GET":
			return e, false // 短时令牌签发，预览时高频且无状态变更
		case len(rest) >= 1 && rest[0] == "history" && m == "GET":
			if len(rest) >= 2 {
				e.event, e.target = "note.history.read", slug+"@"+rest[1] // 找回旧版本，默认留痕
			} else if reads {
				e.event = "note.history.list"
			} else {
				return e, false
			}
		case len(rest) == 2 && rest[0] == "file" && m == "DELETE":
			e.event, e.target = "note.attach.delete", slug+"/"+rest[1]
		default:
			// 未归类的写操作也要留痕，避免审计盲区
			e.event = "http." + m + "." + p
		}

	case len(seg) >= 2 && seg[0] == "f" && m == "GET":
		if !reads {
			return e, false
		}
		e.event, e.target = "note.attach.download", seg[1]+"/"+strings.Join(seg[2:], "/")

	case len(seg) == 1 && (m == "PUT" || m == "POST"):
		e.event, e.target = "note.save.raw", seg[0] // /{slug} 写入别名
	case len(seg) == 1 && m == "GET":
		if !reads {
			return e, false
		}
		e.event, e.target = "note.page", seg[0]
	default:
		e.event = "http." + m + "." + p
	}
	return e, true
}

// actorFingerprint 用会话令牌的哈希短指纹关联同一操作者，绝不写入原始 token
func actorFingerprint(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return "anon"
	}
	s := sha256.Sum256([]byte(c.Value))
	return "s:" + hex.EncodeToString(s[:5])
}

// auditMiddleware 捕获最终状态码作为操作结果；失败/被拒的请求同样留痕。
func auditMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ev, ok := classifyAudit(r)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		aw := &auditResponseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(aw, r)
		ev.ts, ev.status = start, aw.status
		ev.ip = clientIP(r)
		ev.actor = actorFingerprint(r)
		ev.ua = r.UserAgent()
		ev.detail = fmt.Sprintf("dur_ms=%d", time.Since(start).Milliseconds())
		emitAudit(ev)
	})
}

// ---------- 初始化与关闭 ----------

func initLogging() {
	if !logCfg.enabled {
		log.Printf("logging: file logging disabled (system messages still go to stderr)")
		return
	}
	dir := effectiveLogDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Printf("logging: cannot create %s (%v), falling back to stderr only", dir, err)
		return
	}
	sysPath := filepath.Join(dir, "system.log")
	sw, err := newRotatedWriter(sysPath, int64(logCfg.sysMaxMB)<<20, logCfg.sysKeep)
	if err != nil {
		log.Printf("logging: cannot open system log (%v), falling back to stderr only", err)
		return
	}
	// 保留 stderr（docker logs / journald 仍可见），同时写入独立系统日志文件
	log.SetOutput(io.MultiWriter(os.Stderr, sw))

	aw, err := newRotatedWriter(filepath.Join(dir, "audit.log"), int64(logCfg.auditMaxMB)<<20, logCfg.auditKeep)
	if err != nil {
		log.Printf("logging: cannot open audit log (%v); audit trail disabled", err)
		return
	}
	key, kid, err := loadAuditKey(dir)
	if err != nil {
		log.Printf("logging: cannot load audit key (%v); audit trail disabled", err)
		return
	}
	a := &auditLogger{
		ch:         make(chan auditEvent, 1024),
		w:          aw,
		key:        key,
		kid:        kid,
		quit:       make(chan struct{}),
		done:       make(chan struct{}),
		flushEvery: time.Duration(logCfg.flushMS) * time.Millisecond,
	}
	a.resume()
	go a.run()
	auditInst = a
	log.Printf("logging: system=%s (%dMB x%d)  audit=%s (%dMB x%d)  reads=%v  flush=%dms  chain_kid=%s",
		sysPath, logCfg.sysMaxMB, logCfg.sysKeep,
		filepath.Join(dir, "audit.log"), logCfg.auditMaxMB, logCfg.auditKeep,
		logCfg.auditReads, logCfg.flushMS, kid)
}

// stopAudit 只在进程退出时调用：排空队列并落盘，最多丢一个 flush 周期
func stopAudit() {
	if auditInst != nil {
		auditInst.stop()
	}
}

// installSignalHandler 让 docker stop / Ctrl+C 也能排空审计队列，不丢最后一批记录
func installSignalHandler(srv *http.Server) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-ch
		log.Printf("shutdown: signal received, draining audit log")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		stopAudit()
		os.Exit(0)
	}()
}

// ---------- 离线完整性校验：sznote -verify-audit [dir] ----------

type auditVerifyError struct{ msg string }

func (e *auditVerifyError) Error() string { return e.msg }

// verifyAuditLog 按文件从旧到新拼接，逐条重算 HMAC 链，检测删行/改行/插行/密钥轮换。
func verifyAuditLog(dir string) (int, int, error) {
	b, err := os.ReadFile(filepath.Join(dir, ".audit.key"))
	if err != nil || len(b) < 32 {
		return 0, 0, fmt.Errorf("audit key not found in %s (nothing to verify)", dir)
	}
	key := b[:32]
	s := sha256.Sum256(key)
	kid := hex.EncodeToString(s[:4])

	var files []string
	for i := 20; i >= 1; i-- {
		p := filepath.Join(dir, fmt.Sprintf("audit.log.%d", i))
		if _, err := os.Stat(p); err == nil {
			files = append(files, p)
		}
	}
	files = append(files, filepath.Join(dir, "audit.log"))

	var prev string
	var seq uint64
	count := 0
	for _, p := range files {
		f, err := os.Open(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return count, len(files), err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		lineNo := 0
		for sc.Scan() {
			lineNo++
			line := bytes.TrimSpace(sc.Bytes())
			if len(line) == 0 {
				continue
			}
			dec := json.NewDecoder(bytes.NewReader(line))
			dec.UseNumber() // 保持数字字面量，保证 canonical JSON 与写入端字节一致
			var m map[string]any
			if err := dec.Decode(&m); err != nil {
				_ = f.Close()
				return count, len(files), &auditVerifyError{fmt.Sprintf("%s:%d invalid JSON: %v", p, lineNo, err)}
			}
			gotHash, _ := m["hash"].(string)
			gotKid, _ := m["kid"].(string)
			gotPrev, _ := m["prev"].(string)
			seqNum, _ := m["seq"].(json.Number)
			n, _ := seqNum.Int64()
			loc := fmt.Sprintf("%s:%d", p, lineNo)
			if gotKid != kid {
				_ = f.Close()
				return count, len(files), &auditVerifyError{fmt.Sprintf("%s key rotation (kid=%s, current=%s): this file was written with a different .audit.key", loc, gotKid, kid)}
			}
			if n != int64(seq+1) {
				_ = f.Close()
				return count, len(files), &auditVerifyError{fmt.Sprintf("%s sequence gap: got %d, want %d (line deleted or reordered?)", loc, n, seq+1)}
			}
			if gotPrev != prev {
				_ = f.Close()
				return count, len(files), &auditVerifyError{fmt.Sprintf("%s chain broken: prev=%s, want=%s", loc, gotPrev, prev)}
			}
			delete(m, "hash")
			canonical, err := json.Marshal(m)
			if err != nil {
				_ = f.Close()
				return count, len(files), err
			}
			mac := hmac.New(sha256.New, key)
			_, _ = mac.Write([]byte(prev))
			_, _ = mac.Write([]byte{'\n'})
			_, _ = mac.Write(canonical)
			want := hex.EncodeToString(mac.Sum(nil))
			if !hmac.Equal([]byte(want), []byte(gotHash)) {
				_ = f.Close()
				return count, len(files), &auditVerifyError{fmt.Sprintf("%s TAMPERED: hash mismatch (content modified)", loc)}
			}
			prev, seq = gotHash, uint64(n)
			count++
		}
		if err := sc.Err(); err != nil {
			_ = f.Close()
			return count, len(files), err
		}
		_ = f.Close()
	}
	return count, len(files), nil
}
