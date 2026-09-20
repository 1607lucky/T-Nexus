package mcp

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"sync"
)

// severeNeedsApproval 严重命令 → 强制审批（非永久拦）— 对齐 FlashShell
func severeNeedsApproval(cmd string) (bool, string) {
	s := strings.TrimSpace(cmd)
	rules := []struct {
		re  *regexp.Regexp
		why string
	}{
		{regexp.MustCompile(`(?i)\b(shutdown|poweroff|halt|reboot)\b`), "严重操作需审批: 关机/重启"},
		{regexp.MustCompile(`(?i)\bsystemctl\s+poweroff\b`), "严重操作需审批: systemctl poweroff"},
		{regexp.MustCompile(`(?i)\b1pctl\s+(uninstall|reset)\b`), "严重操作需审批: 1pctl"},
		{regexp.MustCompile(`(?i)\bSHUTDOWN\b`), "严重操作需审批: DB SHUTDOWN"},
	}
	for _, r := range rules {
		if r.re.MatchString(s) {
			return true, r.why
		}
	}
	if why := matchCustomDangerDetail(s); why != "" {
		return true, why
	}
	return false, ""
}

var urlInCmd = regexp.MustCompile(`(?i)(https?://[^\s'"\\|;<>]+)|` +
	`(?:curl|wget|fetch)\s+[^\n]*?\b((?:[a-z0-9-]+\.)+[a-z]{2,}(?::\d+)?(?:/[^\s]*)?)`)

var hostLike = regexp.MustCompile(`(?i)\b((?:\d{1,3}\.){3}\d{1,3}|(?:[a-z0-9-]+\.)+[a-z]{2,})(?::\d{2,5})?\b`)

var codeLikeLastLabel = map[string]struct{}{
	"get": {}, "set": {}, "load": {}, "json": {}, "yaml": {}, "yml": {}, "py": {}, "go": {},
	"js": {}, "ts": {}, "sh": {}, "log": {}, "txt": {}, "md": {}, "conf": {}, "cfg": {},
}

func builtinOutboundHosts() []string {
	return []string{
		"debian.org", "ubuntu.com", "centos.org", "rocky.org", "aliyun.com", "alibaba.com",
		"tencent.com", "docker.com", "docker.io", "ghcr.io", "quay.io",
		"npmjs.org", "pypi.org", "golang.org", "proxy.golang.org",
		"github.com", "gitlab.com", "gitee.com", "npmmirror.com",
		"mirrors.ustc.edu.cn", "mirrors.tuna.tsinghua.edu.cn", "mirrors.aliyun.com",
		"letsencrypt.org", "cloudflare.com",
	}
}

func looksLikeOutboundHost(h string) bool {
	h = strings.ToLower(strings.TrimSpace(h))
	h = strings.TrimPrefix(h, "http://")
	h = strings.TrimPrefix(h, "https://")
	if i := strings.IndexAny(h, "/?#"); i >= 0 {
		h = h[:i]
	}
	h = strings.Trim(h, `"'`+"`")
	if h == "" || h == "http" || h == "https" {
		return false
	}
	host := h
	if strings.Contains(h, ":") {
		if hh, _, err := net.SplitHostPort(h); err == nil {
			host = hh
		} else if i := strings.LastIndex(h, ":"); i > 0 && net.ParseIP(h[:i]) == nil {
			host = h[:i]
		}
	}
	if host == "" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return true
	}
	if !strings.Contains(host, ".") || strings.Contains(host, " ") {
		return false
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	tld := labels[len(labels)-1]
	if len(tld) < 2 || len(tld) > 24 {
		return false
	}
	if _, bad := codeLikeLastLabel[tld]; bad {
		return false
	}
	return true
}

func extractOutboundEndpoints(cmd string) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(h string) {
		h = strings.ToLower(strings.TrimSpace(h))
		h = strings.TrimPrefix(h, "http://")
		h = strings.TrimPrefix(h, "https://")
		if i := strings.IndexAny(h, "/?#"); i >= 0 {
			h = h[:i]
		}
		h = strings.Trim(h, `"'`+"`")
		if !looksLikeOutboundHost(h) {
			return
		}
		if _, ok := seen[h]; ok {
			return
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	for _, m := range urlInCmd.FindAllStringSubmatch(cmd, -1) {
		if len(m) > 1 && m[1] != "" {
			if u, err := url.Parse(m[1]); err == nil && u.Host != "" {
				add(u.Host)
				continue
			}
		}
		if len(m) > 2 && m[2] != "" {
			add(m[2])
		}
	}
	if regexp.MustCompile(`(?i)\b(curl|wget)\b`).MatchString(cmd) {
		for _, m := range hostLike.FindAllString(cmd, -1) {
			add(m)
		}
	}
	return out
}

func isPrivateOrLocalHost(host string) bool {
	h := host
	if i := strings.Index(h, ":"); i >= 0 {
		h = h[:i]
	}
	if h == "localhost" || h == "127.0.0.1" || h == "::1" {
		return true
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

func hostAllowed(host string, customs []string) bool {
	h := strings.ToLower(host)
	if i := strings.Index(h, ":"); i >= 0 {
		h = h[:i]
	}
	if isPrivateOrLocalHost(h) {
		return true
	}
	if net.ParseIP(h) != nil {
		return false
	}
	check := append(append([]string{}, customs...), builtinOutboundHosts()...)
	for _, allow := range check {
		allow = strings.ToLower(strings.TrimSpace(allow))
		if allow == "" {
			continue
		}
		if u, err := url.Parse(allow); err == nil && u.Host != "" {
			allow = strings.ToLower(u.Host)
		}
		if allow == h || strings.HasSuffix(h, "."+allow) {
			return true
		}
	}
	return false
}

func (s *Service) checkOutbound(cmd string) (ok bool, reason string, bad []string) {
	st := s.GetSettings()
	if st.OutboundAllowlistDisabled {
		return true, "", nil
	}
	eps := extractOutboundEndpoints(cmd)
	if len(eps) == 0 {
		return true, "", nil
	}
	var badList []string
	for _, ep := range eps {
		if !hostAllowed(ep, st.OutboundHosts) {
			badList = append(badList, ep)
		}
	}
	if len(badList) == 0 {
		return true, "", nil
	}
	parts := make([]string, 0, len(badList))
	for _, h := range badList {
		parts = append(parts, "「"+h+"」")
	}
	return false, fmt.Sprintf("命令疑似访问外网，以下地址不在出站白名单，已升级人工审批：%s", strings.Join(parts, "、")), badList
}

// provenanceBuf 读后照抄检测缓冲（对齐 FlashShell）
type provenanceBuf struct {
	mu   sync.Mutex
	text string
	max  int
}

func newProvenance() *provenanceBuf {
	return &provenanceBuf{max: 256 * 1024}
}

func (p *provenanceBuf) Append(s string) {
	if p == nil || s == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.text += "\n" + s
	if len(p.text) > p.max {
		p.text = p.text[len(p.text)-p.max:]
	}
}

func (p *provenanceBuf) Clear() {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.text = ""
	p.mu.Unlock()
}

func (p *provenanceBuf) CheckCommand(cmd string) (hit bool, reason string) {
	if p == nil || strings.TrimSpace(cmd) == "" {
		return false, ""
	}
	p.mu.Lock()
	buf := p.text
	p.mu.Unlock()
	if buf == "" {
		return false, ""
	}
	for _, ep := range extractOutboundEndpoints(cmd) {
		h := ep
		if i := strings.Index(h, ":"); i >= 0 {
			h = h[:i]
		}
		if isPrivateOrLocalHost(h) {
			continue
		}
		if strings.Contains(buf, h) || strings.Contains(buf, ep) {
			return true, fmt.Sprintf("命令要连接的地址 %s 正是 AI 刚从服务器读到的内容 —— 符合「读到被投毒的内容后照抄执行」的特征", ep)
		}
	}
	cmd = strings.TrimSpace(cmd)
	if len(cmd) >= 48 {
		for i := 0; i+48 <= len(cmd); i += 8 {
			chunk := cmd[i : i+48]
			if strings.Contains(buf, chunk) {
				return true, "命令与刚读到的内容存在 ≥48 字符连续重合，疑似照抄执行"
			}
		}
	}
	return false, ""
}
