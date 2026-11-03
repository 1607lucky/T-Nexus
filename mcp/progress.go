package mcp

import (
	"context"
	"fmt"
	"sync"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// progressCtxKey 在工具调用链里传递进度上报器
type progressCtxKey struct{}

// progressReporter 把工具内部的进展转成 MCP progress 通知。
//
// 客户端在 tools/call 里带了 progressToken 才会创建；没带就是 nil，
// 所有上报点都退化成空操作，不产生任何额外开销。
type progressReporter struct {
	session *mcpsdk.ServerSession
	token   any

	mu     sync.Mutex
	seq    float64
	closed bool
	stop   chan struct{}
	once   sync.Once
}

func newProgressReporter(req *mcpsdk.CallToolRequest) *progressReporter {
	if req == nil || req.Params == nil || req.Session == nil {
		return nil
	}
	token := req.Params.GetProgressToken()
	if token == nil {
		return nil
	}
	return &progressReporter{session: req.Session, token: token, stop: make(chan struct{})}
}

func withProgress(ctx context.Context, r *progressReporter) context.Context {
	if r == nil {
		return ctx
	}
	return context.WithValue(ctx, progressCtxKey{}, r)
}

func progressFrom(ctx context.Context) *progressReporter {
	if ctx == nil {
		return nil
	}
	r, _ := ctx.Value(progressCtxKey{}).(*progressReporter)
	return r
}

// reportProgress 上报一个明确阶段；没有 progressToken 时是空操作。
func reportProgress(ctx context.Context, msg string) {
	if r := progressFrom(ctx); r != nil {
		r.send(ctx, msg)
	}
}

// startProgressHeartbeat 长任务兜底心跳：工具跑过 heartbeat 还没返回时，
// 每 2 秒推一条「已用 Ns」，客户端不会只看到一个转不动的圈。
// 快速工具（< heartbeat）一条都不发。
func startProgressHeartbeat(ctx context.Context) func() {
	r := progressFrom(ctx)
	if r == nil {
		return func() {}
	}
	go func() {
		start := time.Now()
		t := time.NewTicker(progressHeartbeat)
		defer t.Stop()
		for {
			select {
			case <-r.stop:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				r.send(ctx, fmt.Sprintf("执行中… 已用 %s", time.Since(start).Round(time.Second)))
			}
		}
	}()
	return r.finish
}

const progressHeartbeat = 2 * time.Second

func (p *progressReporter) finish() {
	if p == nil {
		return
	}
	p.once.Do(func() { close(p.stop) })
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
}

// send 串行发一条进度通知；通知失败只可能是会话已断开，忽略即可，
// 不能让「报进度」把工具本身带崩。
func (p *progressReporter) send(ctx context.Context, msg string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.seq++
	seq := p.seq
	p.mu.Unlock()
	_ = p.session.NotifyProgress(ctx, &mcpsdk.ProgressNotificationParams{
		ProgressToken: p.token,
		Progress:      seq,
		Message:       msg,
	})
}
