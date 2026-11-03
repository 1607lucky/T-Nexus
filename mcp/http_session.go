package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const mcpSessionHeader = "Mcp-Session-Id"

// sessionRegistry 记录本进程已签发的 MCP 会话 ID。
//
// 会话只存在于进程内：T-Nexus 重启后旧 ID 全部作废，而客户端（Qoder / Cursor）
// 往往会缓存上一轮的 Mcp-Session-Id 继续发送。SDK 对未知会话回 404，指望客户端
// 重新 initialize，但实际客户端常常不做，表现为「工具全都用不了」。
// 这里把这类旧会话识别出来，改用无状态处理，工具调用立刻恢复可用。
type sessionRegistry struct {
	mu   sync.Mutex
	ids  map[string]struct{}
	hint map[string]time.Time
}

func newSessionRegistry() *sessionRegistry {
	return &sessionRegistry{ids: map[string]struct{}{}, hint: map[string]time.Time{}}
}

// add 记录 SDK 新签发的会话 ID
func (r *sessionRegistry) add(id string) {
	if id == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ids[id] = struct{}{}
}

// known 判断是否为本进程签发的会话
func (r *sessionRegistry) known(id string) bool {
	if id == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.ids[id]
	return ok
}

// forget 会话被客户端结束时移除记录
func (r *sessionRegistry) forget(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.ids, id)
}

// reset 清空登记（MCP HTTP 重新监听时旧会话全部失效）
func (r *sessionRegistry) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ids = map[string]struct{}{}
	r.hint = map[string]time.Time{}
}

// shouldHint 同一客户端在间隔内只提示一次，避免轮询把界面刷爆
func (r *sessionRegistry) shouldHint(key string, gap time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	if len(r.hint) > 128 {
		// 只用于限流提示，数量过多时直接清空，避免长跑进程无限增长
		r.hint = map[string]time.Time{}
	}
	if at, ok := r.hint[key]; ok && now.Sub(at) < gap {
		return false
	}
	r.hint[key] = now
	return true
}

// sessionRecorder 透传响应，同时把 SDK 在 initialize 响应里回写的会话 ID 记下来
type sessionRecorder struct {
	http.ResponseWriter
	reg      *sessionRegistry
	captured bool
	status   int
}

func (w *sessionRecorder) capture() {
	if w.captured {
		return
	}
	w.captured = true
	if id := strings.TrimSpace(w.Header().Get(mcpSessionHeader)); id != "" {
		w.reg.add(id)
	}
}

func (w *sessionRecorder) WriteHeader(code int) {
	w.status = code
	w.capture()
	w.ResponseWriter.WriteHeader(code)
}

func (w *sessionRecorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.capture()
	return w.ResponseWriter.Write(b)
}

// statusCode 返回实际写出的状态码，未写出按 200 算
func (w *sessionRecorder) statusCode() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

// Flush 保留 SSE 能力：SDK 会断言 http.Flusher
func (w *sessionRecorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap 供 http.ResponseController 逐层取到底层 ResponseWriter
func (w *sessionRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// sessionAwareHandler 在 SDK 的 Streamable HTTP 处理前拦一层：
//   - 正常会话：交给有状态 handler，保留 SSE 与服务端推送能力；
//   - 旧会话（重启后残留）：DELETE 当成已关闭；initialize 去掉旧 ID 交给有状态 handler
//     签发新会话；其余请求交给无状态 handler 兜底，保证工具立即可用；
//   - 没带会话头且没做 initialize：同样走无状态，避免落进「未初始化会话」触发
//     method "tools/call" is invalid during session initialization（code 51500）。
func (s *Service) sessionAwareHandler(stateful, stateless http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sid := strings.TrimSpace(r.Header.Get(mcpSessionHeader))
		if sid != "" && s.sessions.known(sid) {
			rec := &sessionRecorder{ResponseWriter: w, reg: s.sessions}
			stateful.ServeHTTP(rec, r)
			if r.Method == http.MethodDelete || rec.statusCode() == http.StatusNotFound {
				// SDK 已关闭该会话（DELETE / 空闲超时），本地登记同步移除，
				// 下次同 ID 请求就会走下面的旧会话兜底，而不是一直 404
				s.sessions.forget(sid)
			}
			return
		}
		if sid != "" {
			// 客户端还在用应用/客户端重启前的会话
			if r.Method == http.MethodDelete {
				// 结束一个本进程不存在的会话：当作已关闭，避免它卡在错误上
				s.sessions.forget(sid)
				w.WriteHeader(http.StatusNoContent)
				return
			}
			s.hintStaleSession(r, sid)
			if r.Method == http.MethodGet {
				// SSE 长连接无法凭空恢复，按规范回 404 让客户端重新 initialize
				http.Error(w, "session not found", http.StatusNotFound)
				return
			}
		}
		if r.Method == http.MethodPost && !requestHasInitialize(r) {
			// 当前没有可用会话，客户端又没重新握手就直接调工具：无状态兜底，先保证能用
			r.Header.Del(mcpSessionHeader)
			if s.sessions.shouldHint("nohandshake|"+clientNameFromUA(r.UserAgent()), 30*time.Second) {
				fmt.Fprintf(os.Stderr, "MCP 请求未握手: client=%s，已按无状态处理\n", clientNameFromUA(r.UserAgent()))
			}
			stateless.ServeHTTP(w, r)
			return
		}
		// initialize（或 GET/DELETE 缺会话头）：交给有状态 handler 正常处理
		// 旧会话 ID 不能带进握手，否则 SDK 会把它当成未登记会话直接 404
		r.Header.Del(mcpSessionHeader)
		next := &sessionRecorder{ResponseWriter: w, reg: s.sessions}
		stateful.ServeHTTP(next, r)
	})
}

// requestHasInitialize 判断 POST 体里是否含 initialize 请求（兼容批量数组）
// 只窥探前 1MB；剩余数据通过 MultiReader 原样接回 body，避免大参数（脚本/文件内容）被截断
func requestHasInitialize(r *http.Request) bool {
	if r.Body == nil || r.Method != http.MethodPost {
		return false
	}
	const peekLimit = 1 << 20
	original := r.Body
	head, err := io.ReadAll(io.LimitReader(original, peekLimit))
	r.Body = replayBody{Reader: io.MultiReader(bytes.NewReader(head), original), Closer: original}
	if err != nil || len(head) == 0 {
		return false
	}
	truncated := len(head) >= peekLimit
	type rawRPC struct {
		Method string `json:"method"`
	}
	var single rawRPC
	if err := json.Unmarshal(head, &single); err == nil {
		return single.Method == "initialize"
	}
	if truncated {
		// 超长请求不可能是 initialize，按普通调用处理
		return false
	}
	var batch []rawRPC
	if err := json.Unmarshal(head, &batch); err == nil {
		for _, msg := range batch {
			if msg.Method == "initialize" {
				return true
			}
		}
	}
	return false
}

// replayBody 把窥探过的字节重新拼回请求体，同时保留原始 Close
type replayBody struct {
	io.Reader
	io.Closer
}

// hintStaleSession 提示界面：客户端拿着重启前的会话在连，建议它重新加载 MCP
func (s *Service) hintStaleSession(r *http.Request, sid string) {
	client := clientNameFromUA(r.UserAgent())
	if client == "MCP Client" {
		client = "MCP 客户端"
	}
	if !s.sessions.shouldHint(client+"|"+sid, 30*time.Second) {
		return
	}
	short := sid
	if len(short) > 8 {
		short = short[:8]
	}
	fmt.Fprintf(os.Stderr, "MCP 旧会话: client=%s session=%s\n", client, short)
	if s.emit == nil {
		return
	}
	s.emit("mcp:session-stale", map[string]any{
		"client":  client,
		"session": short,
		"at":      time.Now().Format(time.RFC3339),
		"hint":    "该客户端仍在使用重启前的会话，已自动接管；建议在客户端重新加载 MCP 以重新 initialize",
	})
}

// newStreamableHandlers 构造有状态与无状态两个 handler，共用同一个 MCP Server
func (s *Service) newStreamableHandlers() (stateful, stateless http.Handler) {
	getServer := func(*http.Request) *mcpsdk.Server { return s.mcp }
	// 有状态：支持 Mcp-Session-Id、SSE 长连接与服务端推送
	stateful = mcpsdk.NewStreamableHTTPHandler(getServer, nil)
	// 无状态：每次请求用默认初始化状态处理，用于兜底旧会话，绝不回 404
	stateless = mcpsdk.NewStreamableHTTPHandler(getServer, &mcpsdk.StreamableHTTPOptions{Stateless: true})
	return stateful, stateless
}
