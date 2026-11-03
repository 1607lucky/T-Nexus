package mcp

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"sort"
	"strings"
	"time"

	"TNexus/data"
)

// DiagnosticsResult 诊断包导出结果
type DiagnosticsResult struct {
	Path  string   `json:"path"`
	Bytes int64    `json:"bytes"`
	Files []string `json:"files"`
}

// diagSettings 诊断包里只保留非敏感设置摘要（不含代理密码、令牌、连接串）
type diagSettings struct {
	Enabled               bool   `json:"enabled"`
	AutoStart             bool   `json:"autoStart"`
	HTTPPort              int    `json:"httpPort"`
	BindLAN               bool   `json:"bindLan"`
	AIMode                string `json:"aiMode"`
	EmergencyStop         bool   `json:"emergencyStop"`
	AuditRetentionDays    int    `json:"auditRetentionDays"`
	ApprovalTimeoutSecs   int    `json:"approvalTimeoutSecs"`
	RateLimitPerMin       int    `json:"rateLimitPerMin"`
	DailyCallQuota        int    `json:"dailyCallQuota"`
	PipelineMaxConcurrent int    `json:"pipelineMaxConcurrent"`
	ProxyMode             string `json:"proxyMode"`
	ProxyHost             string `json:"proxyHost"`
	ProxyPort             int    `json:"proxyPort"`
	ProxyHasPassword      bool   `json:"proxyHasPassword"`
}

// ExportDiagnostics 生成诊断包 zip：运行环境、设置摘要、应用/崩溃日志尾部、
// goroutine 堆栈、审计统计。不包含任何凭据明文或工具调用参数原文。
func (s *Service) ExportDiagnostics() (DiagnosticsResult, error) {
	cfgRoot, err := data.ConfigHomeDir()
	if err != nil {
		return DiagnosticsResult{}, err
	}
	dir := filepath.Join(cfgRoot, "diagnostics")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return DiagnosticsResult{}, err
	}
	dest := filepath.Join(dir, "t-nexus-diag-"+time.Now().Format("20060102-150405")+".zip")
	f, err := os.Create(dest)
	if err != nil {
		return DiagnosticsResult{}, err
	}
	zw := zip.NewWriter(f)
	var files []string
	add := func(name string, b []byte) {
		w, err := zw.Create(name)
		if err != nil {
			return
		}
		if _, err := w.Write(b); err != nil {
			return
		}
		files = append(files, fmt.Sprintf("%s (%d bytes)", name, len(b)))
	}
	pretty := func(v any) []byte {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return []byte(fmt.Sprintf("%v", v))
		}
		return b
	}

	st := s.GetSettings()
	status := s.GetStatus()
	meta := map[string]any{
		"generatedAt": time.Now().Format(time.RFC3339),
		"goVersion":   runtime.Version(),
		"os":          runtime.GOOS,
		"arch":        runtime.GOARCH,
		"pid":         os.Getpid(),
		"goroutines":  runtime.NumGoroutine(),
		"configHome":  cfgRoot,
		"build":       buildSummary(),
		"status":      status,
	}
	add("meta.json", pretty(meta))
	add("settings.json", pretty(diagSettings{
		Enabled:               st.Enabled,
		AutoStart:             st.AutoStart,
		HTTPPort:              st.HTTPPort,
		BindLAN:               st.BindLAN,
		AIMode:                st.AIMode,
		EmergencyStop:         st.EmergencyStop,
		AuditRetentionDays:    st.AuditRetentionDays,
		ApprovalTimeoutSecs:   st.ApprovalTimeoutSecs,
		RateLimitPerMin:       st.RateLimitPerMin,
		DailyCallQuota:        st.DailyCallQuota,
		PipelineMaxConcurrent: st.PipelineMaxConcurrent,
		ProxyMode:             st.Proxy.Mode,
		ProxyHost:             st.Proxy.Host,
		ProxyPort:             st.Proxy.Port,
		ProxyHasPassword:      st.Proxy.HasPassword,
	}))
	add("audit-stats.json", pretty(s.Stats(7)))

	if b := tailBytes(data.AppLogPath(), 512<<10); len(b) > 0 {
		add("logs/app.log", b)
	}
	if b := tailBytes(data.CrashLogPath(), 256<<10); len(b) > 0 {
		add("logs/crash.log", b)
	}
	if b := tailBytes(data.CrashLogPath()+".1", 256<<10); len(b) > 0 {
		add("logs/crash.log.1", b)
	}

	var gb bytes.Buffer
	if p := pprof.Lookup("goroutine"); p != nil {
		_ = p.WriteTo(&gb, 2)
	}
	add("goroutine.txt", gb.Bytes())

	if err := zw.Close(); err != nil {
		_ = f.Close()
		return DiagnosticsResult{}, err
	}
	if err := f.Close(); err != nil {
		return DiagnosticsResult{}, err
	}
	out := DiagnosticsResult{Path: dest, Files: files}
	if info, err := os.Stat(dest); err == nil {
		out.Bytes = info.Size()
	}
	pruneDiagnostics(dir, 5)
	return out, nil
}

// buildSummary 从构建信息里提取版本与提交号（不依赖 app 包，避免循环依赖）
func buildSummary() map[string]string {
	out := map[string]string{}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return out
	}
	out["module"] = bi.Main.Path
	out["version"] = bi.Main.Version
	for _, kv := range bi.Settings {
		switch kv.Key {
		case "vcs.revision":
			out["revision"] = kv.Value
		case "vcs.time":
			out["vcsTime"] = kv.Value
		}
	}
	return out
}

// tailBytes 读取文件尾部最多 limit 字节；从中间截断时丢掉第一行残片。
func tailBytes(path string, limit int64) []byte {
	if path == "" || limit <= 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return nil
	}
	truncated := st.Size() > limit
	if truncated {
		if _, err := f.Seek(st.Size()-limit, io.SeekStart); err != nil {
			return nil
		}
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return nil
	}
	if truncated {
		if i := bytes.IndexByte(b, '\n'); i >= 0 && i+1 < len(b) {
			b = b[i+1:]
		}
	}
	return b
}

// pruneDiagnostics 只保留最近 keep 个诊断包
func pruneDiagnostics(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		path string
		mod  time.Time
	}
	var list []item
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "t-nexus-diag-") || !strings.HasSuffix(e.Name(), ".zip") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		list = append(list, item{path: filepath.Join(dir, e.Name()), mod: info.ModTime()})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].mod.After(list[j].mod) })
	for i, it := range list {
		if i >= keep {
			_ = os.Remove(it.path)
		}
	}
}
