package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"TNexus/data"
	"TNexus/netproxy"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"gopkg.in/yaml.v3"
)

const (
	updateConfigFile = "update.yaml"
	// GitHub Releases API 响应上限，避免异常大包拖垮检查流程
	updateReleaseMaxBytes = 4 << 20
	updateRequestTimeout  = 30 * time.Second
	// 自动检查的最小间隔：避免每次启动都打请求
	updateAutoCheckInterval = 24 * time.Hour
	updateProgressEmitGap   = 200 * time.Millisecond

	githubOwner = "1607lucky"
	githubRepo  = "T-Nexus"
)

// githubReleasesLatestAPIURL 最新正式版 API；公开仓库无需 Token。
func githubReleasesLatestAPIURL() string {
	return "https://api.github.com/repos/" + githubOwner + "/" + githubRepo + "/releases/latest"
}

// activeGitHubReleasesAPIURL 当前生效的 Releases API；仅测试注入本地服务用。
var activeGitHubReleasesAPIURL = githubReleasesLatestAPIURL()

// UpdateSettings 升级偏好（存 ~/.t-nexus/update.yaml）。
type UpdateSettings struct {
	// AutoCheck 启动后自动检查一次（仍受 24 小时节流）
	AutoCheck bool `yaml:"autoCheck" json:"autoCheck"`
	// LastCheckedAt 上次成功检查时间，仅用于展示与节流
	LastCheckedAt string `yaml:"lastCheckedAt,omitempty" json:"lastCheckedAt,omitempty"`
	// SkippedVersion 用户选择「跳过此版本」后不再提示
	SkippedVersion string `yaml:"skippedVersion,omitempty" json:"skippedVersion,omitempty"`
	// PreferredDownloadSource 首选下载源标签（GitHub / ghfast.top / 自定义 …）
	PreferredDownloadSource string `yaml:"preferredDownloadSource,omitempty" json:"preferredDownloadSource,omitempty"`
	// CustomProxyBase 自定义下载代理前缀（如 https://mirror.example.com），会拼在资源 URL 前
	CustomProxyBase string `yaml:"customProxyBase,omitempty" json:"customProxyBase,omitempty"`
}

// UpdateAsset 某个平台的安装包信息
type UpdateAsset struct {
	Name   string `json:"name,omitempty" yaml:"name,omitempty"`
	URL    string `json:"url" yaml:"url"`
	Size   int64  `json:"size,omitempty" yaml:"size,omitempty"`
	SHA256 string `json:"sha256,omitempty" yaml:"sha256,omitempty"`
	// TeamID 预期的 macOS 签名 Team ID；配置后下载完成会挂载安装包并校验
	// codesign 的 TeamIdentifier，不一致则删除安装包并报错。
	// ad-hoc 签名没有 Team ID，留空表示跳过校验。
	TeamID string `json:"teamId,omitempty" yaml:"teamId,omitempty"`
}

// UpdateDownloadSourceInfo 前端可选的下载源（仅标签；真实 URL 由后端按源拼装）
type UpdateDownloadSourceInfo struct {
	Label string `json:"label"`
}

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	Body        string        `json:"body"`
	HTMLURL     string        `json:"html_url"`
	Prerelease  bool          `json:"prerelease"`
	Draft       bool          `json:"draft"`
	PublishedAt string        `json:"published_at"`
	Assets      []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// UpdateCheckResult 检查结果；失败时 OK=false 且 Error 有值（前端静默展示，不弹错）
type UpdateCheckResult struct {
	OK             bool   `json:"ok"`
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion,omitempty"`
	HasUpdate      bool   `json:"hasUpdate"`
	// Mandatory / MinSupported / Forced 保留字段以兼容旧前端；GitHub Releases 不再提供强制升级清单
	Mandatory    bool   `json:"mandatory,omitempty"`
	MinSupported string `json:"minSupported,omitempty"`
	Forced       bool   `json:"forced,omitempty"`
	Notes        string `json:"notes,omitempty"`
	PubDate      string `json:"pubDate,omitempty"`
	Skipped      bool   `json:"skipped,omitempty"`
	Platform     string `json:"platform"`
	// ManifestURL 兼容旧前端字段名；现为 Releases API 地址
	ManifestURL     string                     `json:"manifestUrl"`
	ReleaseURL      string                     `json:"releaseUrl,omitempty"`
	Asset           UpdateAsset                `json:"asset,omitempty"`
	DownloadSources []UpdateDownloadSourceInfo `json:"downloadSources,omitempty"`
	CheckedAt       string                     `json:"checkedAt,omitempty"`
	Error           string                     `json:"error,omitempty"`
}

// UpdateProgress 下载/校验进度，通过 update:progress 事件推给前端
type UpdateProgress struct {
	Stage    string `json:"stage"` // download / verify / ready / error / cancelled
	Received int64  `json:"received"`
	Total    int64  `json:"total"`
	Percent  int    `json:"percent"`
	Message  string `json:"message,omitempty"`
	FilePath string `json:"filePath,omitempty"`
}

type updateDownloadState struct {
	mu       sync.Mutex
	running  bool
	cancel   context.CancelFunc
	version  string
	filePath string
	progress UpdateProgress
}

var updateDownloads = &updateDownloadState{}

// ---------- 设置读写 ----------

func updateConfigPath() (string, error) {
	root, err := data.ConfigHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, updateConfigFile), nil
}

// GetUpdateSettings 读取升级偏好
func (u *UpdateAPI) GetUpdateSettings() UpdateSettings {
	s := UpdateSettings{AutoCheck: true, PreferredDownloadSource: "GitHub"}
	path, err := updateConfigPath()
	if err != nil {
		return s
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	if yaml.Unmarshal(b, &s) != nil {
		return UpdateSettings{AutoCheck: true, PreferredDownloadSource: "GitHub"}
	}
	if strings.TrimSpace(s.PreferredDownloadSource) == "" {
		s.PreferredDownloadSource = "GitHub"
	}
	return s
}

// SetUpdateAutoCheck 设置启动时是否自动检查更新
func (u *UpdateAPI) SetUpdateAutoCheck(enabled bool) error {
	s := u.app.GetUpdateSettings()
	s.AutoCheck = enabled
	return writeUpdateSettings(s)
}

// SetUpdateDownloadPrefs 保存首选下载源与自定义代理前缀
func (u *UpdateAPI) SetUpdateDownloadPrefs(sourceLabel, customProxyBase string) error {
	s := u.app.GetUpdateSettings()
	s.PreferredDownloadSource = strings.TrimSpace(sourceLabel)
	if s.PreferredDownloadSource == "" {
		s.PreferredDownloadSource = "GitHub"
	}
	s.CustomProxyBase = strings.TrimRight(strings.TrimSpace(customProxyBase), "/")
	if s.CustomProxyBase != "" {
		if err := validateUpdateURL(s.CustomProxyBase); err != nil {
			return fmt.Errorf("自定义代理地址不合法: %w", err)
		}
	}
	return writeUpdateSettings(s)
}

// writeUpdateSettings 落盘升级偏好；失败只在日志留痕，不影响调用方
func writeUpdateSettings(s UpdateSettings) error {
	path, err := updateConfigPath()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// ---------- 检查更新 ----------

// CheckAppUpdate 查询 GitHub Releases 最新正式版并判断是否需要升级。
// 失败一律返回 OK=false 而不是 error：检查更新不该在任何网络异常时打断用户。
// force 目前只是前端语义：每次检查都会重新拉，不做结果缓存。
func (u *UpdateAPI) CheckAppUpdate(force bool) UpdateCheckResult {
	_ = force
	settings := u.app.GetUpdateSettings()
	res := UpdateCheckResult{
		CurrentVersion: Version,
		Platform:       updatePlatformKey(),
		ManifestURL:    activeGitHubReleasesAPIURL,
	}
	rel, err := fetchGitHubLatestRelease(activeGitHubReleasesAPIURL)
	if err != nil {
		appendUpdateLog("check failed: %s", err.Error())
		res.Error = err.Error()
		return res
	}
	if strings.TrimSpace(rel.TagName) == "" {
		res.Error = "Release 缺少 tag_name"
		return res
	}
	res.OK = true
	res.LatestVersion = strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	res.Notes = strings.TrimSpace(rel.Body)
	res.PubDate = strings.TrimSpace(rel.PublishedAt)
	res.ReleaseURL = strings.TrimSpace(rel.HTMLURL)
	res.CheckedAt = time.Now().Format(time.RFC3339)
	res.HasUpdate = compareVersions(res.LatestVersion, Version) > 0
	res.Skipped = res.HasUpdate && settings.SkippedVersion != "" &&
		compareVersions(res.LatestVersion, settings.SkippedVersion) == 0
	if asset := pickReleaseAsset(rel.Assets, rel.TagName); asset != nil {
		res.Asset = UpdateAsset{
			Name: asset.Name,
			URL:  asset.BrowserDownloadURL,
			Size: asset.Size,
		}
		res.DownloadSources = listDownloadSourceInfos(asset.BrowserDownloadURL, settings.CustomProxyBase)
	} else if res.HasUpdate {
		res.Error = fmt.Sprintf("未找到当前平台安装包（%s）", res.Platform)
	}
	settings.LastCheckedAt = res.CheckedAt
	_ = writeUpdateSettings(settings)
	return res
}

// fetchGitHubLatestRelease 拉取并解析最新正式版；禁止缓存
func fetchGitHubLatestRelease(rawURL string) (githubRelease, error) {
	var out githubRelease
	if err := validateUpdateURL(rawURL); err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), updateRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return out, fmt.Errorf("Release 地址不合法: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", ProductName+"-UpdateCheck")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Pragma", "no-cache")
	if token := resolveGitHubToken(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := netproxy.HTTPClient(updateRequestTimeout)
	resp, err := client.Do(req)
	if err != nil {
		return out, fmt.Errorf("无法访问发布接口: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, updateReleaseMaxBytes))
	if err != nil {
		return out, fmt.Errorf("读取 Release 失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(body))
		if msg == "" {
			msg = resp.Status
		}
		if resp.StatusCode == http.StatusNotFound {
			return out, errors.New("未找到正式版 Release（HTTP 404），请确认已打 tag 并发布")
		}
		return out, fmt.Errorf("发布接口返回 HTTP %d: %s", resp.StatusCode, truncateUpdateMsg(msg, 240))
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return out, errors.New("Release 响应不是合法 JSON")
	}
	if out.Draft || out.Prerelease {
		return out, errors.New("最新 Release 为草稿或预发布，已忽略")
	}
	return out, nil
}

// pickReleaseAsset 按当前平台期望文件名匹配安装包；精确失败时宽松匹配前缀与平台关键字
func pickReleaseAsset(assets []githubAsset, tagOrVersion string) *githubAsset {
	want := expectedReleaseAssetName(tagOrVersion)
	if want != "" {
		for i := range assets {
			if strings.EqualFold(assets[i].Name, want) {
				return &assets[i]
			}
		}
	}
	osKey, archKey, ext := platformAssetHints()
	var fallback *githubAsset
	for i := range assets {
		name := assets[i].Name
		lower := strings.ToLower(name)
		if !strings.HasPrefix(lower, strings.ToLower(ProductName)+"-") {
			continue
		}
		if osKey != "" && !strings.Contains(lower, strings.ToLower(osKey)) {
			continue
		}
		if archKey != "" && !strings.Contains(lower, strings.ToLower(archKey)) {
			continue
		}
		if ext != "" && !strings.HasSuffix(lower, strings.ToLower(ext)) {
			continue
		}
		fallback = &assets[i]
		break
	}
	return fallback
}

func expectedReleaseAssetName(tagOrVersion string) string {
	version := strings.TrimPrefix(strings.TrimSpace(tagOrVersion), "v")
	version = strings.TrimPrefix(version, "V")
	if version == "" {
		return ""
	}
	osName, archName, ext := platformAssetHints()
	if osName == "" || archName == "" || ext == "" {
		return ""
	}
	return fmt.Sprintf("%s-%s-%s-%s%s", ProductName, version, osName, archName, ext)
}

func platformAssetHints() (osName, archName, ext string) {
	switch goruntime.GOOS {
	case "windows":
		osName = "Windows"
		ext = ".exe"
	case "darwin":
		osName = "MacOS"
		ext = ".dmg"
	case "linux":
		osName = "Linux"
		ext = ".tar.gz"
	default:
		return "", "", ""
	}
	switch goruntime.GOARCH {
	case "amd64":
		archName = "Amd64"
	case "arm64":
		archName = "Arm64"
	default:
		return "", "", ""
	}
	return osName, archName, ext
}

// updatePlatformKey 平台标识，用于检查结果展示
func updatePlatformKey() string {
	return goruntime.GOOS + "-" + goruntime.GOARCH
}

type updateDownloadSource struct {
	Label  string
	URL    string
	Direct bool
}

func buildDownloadSources(rawURL, customProxyBase string) []updateDownloadSource {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil
	}
	sources := []updateDownloadSource{
		{Label: "GitHub", URL: rawURL, Direct: true},
	}
	if !isGitHubAssetURL(rawURL) {
		return sources
	}
	sources = append(sources,
		updateDownloadSource{Label: "ghfast.top", URL: withGitHubProxyPrefix("https://ghfast.top", rawURL)},
		updateDownloadSource{Label: "ghproxy.net", URL: withGitHubProxyPrefix("https://ghproxy.net", rawURL)},
		updateDownloadSource{Label: "gitclone.com", URL: withGitCloneMirror(rawURL)},
		updateDownloadSource{Label: "githubproxy.cc", URL: withGitHubProxyPrefix("https://githubproxy.cc", rawURL)},
		updateDownloadSource{Label: "github.abskoop.workers.dev", URL: withGitHubProxyPrefix("https://github.abskoop.workers.dev", rawURL)},
	)
	custom := strings.TrimRight(strings.TrimSpace(customProxyBase), "/")
	if custom != "" {
		sources = append(sources, updateDownloadSource{
			Label: "自定义",
			URL:   withGitHubProxyPrefix(custom, rawURL),
		})
	}
	return sources
}

func listDownloadSourceInfos(rawURL, customProxyBase string) []UpdateDownloadSourceInfo {
	sources := buildDownloadSources(rawURL, customProxyBase)
	if len(sources) == 0 {
		return nil
	}
	out := make([]UpdateDownloadSourceInfo, 0, len(sources))
	for _, s := range sources {
		out = append(out, UpdateDownloadSourceInfo{Label: s.Label})
	}
	return out
}

func pickDownloadSource(sources []updateDownloadSource, label string) (updateDownloadSource, bool) {
	if len(sources) == 0 {
		return updateDownloadSource{}, false
	}
	label = strings.TrimSpace(label)
	if label == "" {
		return sources[0], true
	}
	for _, s := range sources {
		if strings.EqualFold(s.Label, label) {
			return s, true
		}
	}
	return updateDownloadSource{}, false
}

func isGitHubAssetURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "https://github.com/") || strings.HasPrefix(lower, "http://github.com/")
}

func withGitHubProxyPrefix(proxyBase, raw string) string {
	proxyBase = strings.TrimRight(strings.TrimSpace(proxyBase), "/")
	raw = strings.TrimSpace(raw)
	if proxyBase == "" || raw == "" {
		return raw
	}
	prefix := proxyBase + "/"
	if strings.HasPrefix(raw, prefix) {
		return raw
	}
	return prefix + raw
}

func withGitCloneMirror(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return raw
	}
	trimmed := strings.TrimPrefix(raw, "https://")
	trimmed = strings.TrimPrefix(trimmed, "http://")
	if !strings.HasPrefix(strings.ToLower(trimmed), "github.com/") {
		return raw
	}
	return "https://gitclone.com/" + trimmed
}

func truncateUpdateMsg(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

// validateUpdateURL 只允许 http(s)；非本机地址必须是 https，避免明文分发安装包
func validateUpdateURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return errors.New("地址格式不正确")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		host := u.Hostname()
		if host == "127.0.0.1" || host == "localhost" || host == "::1" {
			return nil
		}
		return errors.New("远程地址必须使用 https")
	default:
		return errors.New("地址必须以 http:// 或 https:// 开头")
	}
}

// ---------- 版本比较 ----------

// compareVersions 比较版本号，返回 -1 / 0 / 1。
// 按数字段比较（0.10.0 > 0.9.0），预发布后缀小于同号正式版。
func compareVersions(a, b string) int {
	an, apre, aok := parseVersion(a)
	bn, bpre, bok := parseVersion(b)
	if !aok && !bok {
		return 0
	}
	if !aok {
		return -1
	}
	if !bok {
		return 1
	}
	for i := 0; i < 3; i++ {
		if an[i] != bn[i] {
			if an[i] < bn[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case apre == "" && bpre == "":
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	case apre == bpre:
		return 0
	case apre < bpre:
		return -1
	default:
		return 1
	}
}

// parseVersion 解析 1.2.3 / v1.2 / 1.2.3-beta.1 这类版本号
func parseVersion(v string) ([3]int, string, bool) {
	var nums [3]int
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if v == "" {
		return nums, "", false
	}
	pre := ""
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		pre = strings.ToLower(strings.TrimSpace(v[i+1:]))
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	seen := false
	for i := 0; i < len(parts) && i < 3; i++ {
		seg := strings.TrimSpace(parts[i])
		if seg == "" {
			continue
		}
		// 只取数字前缀，容忍 1.2.3a 这类写法
		num := 0
		digits := 0
		for _, r := range seg {
			if r < '0' || r > '9' {
				break
			}
			num = num*10 + int(r-'0')
			digits++
			seen = true
		}
		if digits == 0 {
			continue
		}
		nums[i] = num
	}
	if !seen {
		return nums, "", false
	}
	return nums, pre, true
}

// ---------- 下载 ----------

// StartUpdateDownload 按指定下载源下载最新安装包（异步，进度走 update:progress 事件）。
// sourceLabel 为空时使用设置里的首选源；下载本身与平台无关，安装由 InstallDownloadedUpdate 判断。
func (u *UpdateAPI) StartUpdateDownload(sourceLabel string) error {
	updateDownloads.mu.Lock()
	if updateDownloads.running {
		updateDownloads.mu.Unlock()
		return errors.New("已有下载任务在进行")
	}
	updateDownloads.mu.Unlock()

	settings := u.app.GetUpdateSettings()
	if strings.TrimSpace(sourceLabel) == "" {
		sourceLabel = settings.PreferredDownloadSource
	}
	rel, err := fetchGitHubLatestRelease(activeGitHubReleasesAPIURL)
	if err != nil {
		return err
	}
	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if compareVersions(latest, Version) <= 0 {
		return errors.New("当前已是最新版本")
	}
	ghAsset := pickReleaseAsset(rel.Assets, rel.TagName)
	if ghAsset == nil || strings.TrimSpace(ghAsset.BrowserDownloadURL) == "" {
		return fmt.Errorf("未找到当前平台（%s）的安装包", updatePlatformKey())
	}
	sources := buildDownloadSources(ghAsset.BrowserDownloadURL, settings.CustomProxyBase)
	src, ok := pickDownloadSource(sources, sourceLabel)
	if !ok {
		return fmt.Errorf("未知下载源：%s", strings.TrimSpace(sourceLabel))
	}
	if err := validateUpdateURL(src.URL); err != nil {
		return fmt.Errorf("安装包地址不合法: %w", err)
	}
	asset := UpdateAsset{
		Name: ghAsset.Name,
		URL:  src.URL,
		Size: ghAsset.Size,
	}
	ctx, cancel := context.WithCancel(context.Background())
	updateDownloads.mu.Lock()
	updateDownloads.running = true
	updateDownloads.cancel = cancel
	updateDownloads.version = latest
	updateDownloads.filePath = ""
	updateDownloads.progress = UpdateProgress{Stage: "download", Total: asset.Size}
	updateDownloads.mu.Unlock()

	go u.app.runUpdateDownload(ctx, latest, asset)
	return nil
}

// runUpdateDownload 下载 → 校验 → 通知前端；失败只广播事件，不弹窗
func (u *UpdateAPI) runUpdateDownload(ctx context.Context, version string, asset UpdateAsset) {
	defer func() {
		updateDownloads.mu.Lock()
		updateDownloads.running = false
		updateDownloads.cancel = nil
		updateDownloads.mu.Unlock()
	}()
	path, err := downloadUpdateAsset(ctx, version, asset, u.app.emitUpdateProgress)
	if err != nil {
		stage := "error"
		if errors.Is(err, context.Canceled) {
			stage = "cancelled"
		}
		appendUpdateLog("download %s failed: %s", version, err.Error())
		u.app.emitUpdateProgress(UpdateProgress{Stage: stage, Message: err.Error()})
		return
	}
	appendUpdateLog("download %s ready: %s", version, path)
	updateDownloads.mu.Lock()
	updateDownloads.filePath = path
	updateDownloads.mu.Unlock()
	u.app.emitUpdateProgress(UpdateProgress{Stage: "ready", Percent: 100, FilePath: path, Message: "安装包已下载完成"})
}

// emitUpdateProgress 记录并广播进度
func (u *UpdateAPI) emitUpdateProgress(p UpdateProgress) {
	if p.Percent < 0 {
		p.Percent = 0
	}
	if p.Percent > 100 {
		p.Percent = 100
	}
	updateDownloads.mu.Lock()
	updateDownloads.progress = p
	updateDownloads.mu.Unlock()
	if u.app == nil || u.app.ctx == nil {
		return
	}
	wailsRuntime.EventsEmit(u.app.ctx, "update:progress", p)
}

// GetUpdateDownloadState 取当前下载状态；进程重启后没有内存状态时，
// 会扫描下载缓存恢复「已下载完成」，避免用户重复下载同一版本。
func (u *UpdateAPI) GetUpdateDownloadState() UpdateProgress {
	updateDownloads.mu.Lock()
	p := updateDownloads.progress
	running := updateDownloads.running
	knownPath := updateDownloads.filePath
	if running {
		p.Stage = "download"
	}
	updateDownloads.mu.Unlock()
	if running || p.Stage == "ready" || knownPath != "" {
		return p
	}
	// 磁盘上已有校验通过的安装包：直接给出 ready，由用户决定何时安装
	if version, path, ok := findDownloadedUpdate(); ok {
		updateDownloads.mu.Lock()
		updateDownloads.version = version
		updateDownloads.filePath = path
		updateDownloads.progress = UpdateProgress{Stage: "ready", Percent: 100, FilePath: path, Message: "安装包已下载完成"}
		restored := updateDownloads.progress
		updateDownloads.mu.Unlock()
		appendUpdateLog("restored downloaded update %s: %s", version, path)
		return restored
	}
	return p
}

// CancelUpdateDownload 取消下载
func (u *UpdateAPI) CancelUpdateDownload() {
	updateDownloads.mu.Lock()
	cancel := updateDownloads.cancel
	updateDownloads.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// updateDefaultExt 当前平台的安装包默认后缀
func updateDefaultExt() string {
	switch goruntime.GOOS {
	case "windows":
		return ".exe"
	default:
		return ".dmg"
	}
}

// updateAllowedExts 当前平台认可的安装包扩展名；Windows 同时支持 .exe 与 .msi
func updateAllowedExts() []string {
	if goruntime.GOOS == "windows" {
		return []string{".exe", ".msi"}
	}
	return []string{updateDefaultExt()}
}

// extAllowed 判断扩展名是否在白名单内（忽略大小写）
func extAllowed(allowed []string, ext string) bool {
	for _, a := range allowed {
		if strings.EqualFold(a, ext) {
			return true
		}
	}
	return false
}

// updateAssetLooksLikeInstaller 区分安装器和绿色包：
// .msi 一定是安装器；Wails/NSIS 的默认产物名带 installer / setup。
func updateAssetLooksLikeInstaller(path, ext string) bool {
	if strings.EqualFold(ext, ".msi") {
		return true
	}
	name := strings.ToLower(filepath.Base(path))
	return strings.Contains(name, "installer") || strings.Contains(name, "setup")
}

// updatePlatformName 平台可读名，用于提示文案
func updatePlatformName() string {
	switch goruntime.GOOS {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	default:
		return goruntime.GOOS
	}
}

// downloadUpdateAsset 下载到 updates/downloads/<version>/ 并做大小与 SHA-256 校验。
// 支持断点续传：已存在 .part 时用 Range 续传，服务端不支持则从头开始。
func downloadUpdateAsset(ctx context.Context, version string, asset UpdateAsset, onProgress func(UpdateProgress)) (string, error) {
	root, err := data.ConfigHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "updates", "downloads", sanitizePathSegment(version))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建下载目录失败: %w", err)
	}
	name := sanitizePathSegment(asset.Name)
	if name == "" {
		name = sanitizePathSegment(fileNameFromURL(asset.URL))
	}
	if name == "" {
		name = ProductName + updateDefaultExt()
	}
	// 保留清单给出的扩展名（不同平台安装包不同），仅当缺失时按当前平台补默认后缀
	if filepath.Ext(name) == "" {
		name += updateDefaultExt()
	}
	finalPath := filepath.Join(dir, name)
	partPath := finalPath + ".part"

	// 已下载且校验通过（例如上次已完成但没安装），直接复用
	if ok, _ := verifyUpdateFile(finalPath, asset); ok {
		if onProgress != nil {
			onProgress(UpdateProgress{Stage: "ready", Percent: 100, Total: asset.Size, Received: asset.Size, FilePath: finalPath})
		}
		return finalPath, nil
	}
	_ = os.Remove(finalPath)

	offset := int64(0)
	if fi, serr := os.Stat(partPath); serr == nil {
		offset = fi.Size()
	}
	if asset.Size > 0 && offset > asset.Size {
		offset = 0
		_ = os.Remove(partPath)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", ProductName+"-Updater/"+formatVersionDisplay(Version))
	req.Header.Set("Accept", "application/octet-stream")
	req.Header.Set("Cache-Control", "no-cache")
	// 直连 github.com 时可附带 Token（私有仓 / 提高速率限制）
	if isGitHubAssetURL(asset.URL) {
		if token := resolveGitHubToken(); token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	// Timeout=0：大文件下载不设总超时，由 ctx 取消控制
	client := &http.Client{Timeout: 0, Transport: netproxy.HTTPTransport()}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("下载安装包失败: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		// 服务端不支持续传，从头写
		offset = 0
	case http.StatusPartialContent:
	case http.StatusNotFound:
		return "", errors.New("安装包不存在（HTTP 404），请确认 Release 资产已发布")
	default:
		return "", fmt.Errorf("下载安装包返回 HTTP %d", resp.StatusCode)
	}

	flags := os.O_CREATE | os.O_WRONLY
	if offset == 0 {
		flags |= os.O_TRUNC
	} else {
		flags |= os.O_APPEND
	}
	f, err := os.OpenFile(partPath, flags, 0o644)
	if err != nil {
		return "", fmt.Errorf("写入安装包失败: %w", err)
	}
	defer f.Close()

	total := asset.Size
	if total <= 0 {
		if resp.ContentLength > 0 {
			total = offset + resp.ContentLength
		}
	}
	received := offset
	lastEmit := time.Time{}
	report := func(force bool) {
		if onProgress == nil {
			return
		}
		if !force && time.Since(lastEmit) < updateProgressEmitGap {
			return
		}
		lastEmit = time.Now()
		p := UpdateProgress{Stage: "download", Received: received, Total: total}
		if total > 0 {
			p.Percent = int(received * 100 / total)
		}
		onProgress(p)
	}
	report(true)
	buf := make([]byte, 256*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return "", fmt.Errorf("写入安装包失败: %w", werr)
			}
			received += int64(n)
			report(false)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "", fmt.Errorf("下载中断: %w", rerr)
		}
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("保存安装包失败: %w", err)
	}
	report(true)

	if onProgress != nil {
		onProgress(UpdateProgress{Stage: "verify", Percent: 100, Total: total, Received: received, Message: "正在校验安装包"})
	}
	if err := os.Rename(partPath, finalPath); err != nil {
		return "", fmt.Errorf("保存安装包失败: %w", err)
	}
	ok, verr := verifyUpdateFile(finalPath, asset)
	if !ok {
		_ = os.Remove(finalPath)
		if verr != nil {
			return "", verr
		}
		return "", errors.New("安装包校验失败，已删除，请重试")
	}
	// 哈希只能证明「和清单一致」，清单本身在同一个桶里；配了 teamId 才能防住整桶被替换
	if serr := verifyUpdateSignature(finalPath, asset.TeamID); serr != nil {
		_ = os.Remove(finalPath)
		appendUpdateLog("signature check failed: %s", serr.Error())
		return "", serr
	}
	return finalPath, nil
}

// verifyUpdateFile 校验大小与 SHA-256；清单未给出对应字段时跳过该项
func verifyUpdateFile(path string, asset UpdateAsset) (bool, error) {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() || fi.Size() == 0 {
		return false, nil
	}
	if asset.Size > 0 && fi.Size() != asset.Size {
		return false, nil
	}
	if strings.TrimSpace(asset.SHA256) == "" {
		return true, nil
	}
	got, err := fileSHA256Hex(path)
	if err != nil {
		return false, err
	}
	if !strings.EqualFold(got, strings.TrimSpace(asset.SHA256)) {
		return false, errors.New("安装包 SHA-256 与发布清单不一致")
	}
	return true, nil
}

// fileSHA256Hex 计算文件 SHA-256 十六进制串
func fileSHA256Hex(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ---------- 签名校验 ----------

// codesignTeamIDRe 匹配 codesign -dv 输出里的 TeamIdentifier
var codesignTeamIDRe = regexp.MustCompile(`(?m)^TeamIdentifier=(.+)$`)

// verifyUpdateSignature 校验 macOS 安装包内 .app 的签名 Team ID。
// 清单未给出 teamId（例如本地 ad-hoc 签名）时跳过，只写日志——adhoc 包没有 Team ID，
// 强行校验会让现有发布全部失败。配置了 teamId 后即可拦截被替换/重签的安装包。
func verifyUpdateSignature(installerPath, teamID string) error {
	teamID = strings.TrimSpace(teamID)
	if goruntime.GOOS != "darwin" || teamID == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	mountDir, err := os.MkdirTemp("", "tnexus-verify-")
	if err != nil {
		return fmt.Errorf("创建校验目录失败: %w", err)
	}
	defer os.RemoveAll(mountDir)
	if out, aerr := exec.CommandContext(ctx, "/usr/bin/hdiutil", "attach", installerPath,
		"-nobrowse", "-readonly", "-quiet", "-mountpoint", mountDir).CombinedOutput(); aerr != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = aerr.Error()
		}
		return fmt.Errorf("挂载安装包失败: %s", msg)
	}
	defer func() {
		_ = exec.Command("/usr/bin/hdiutil", "detach", mountDir, "-quiet").Run()
	}()
	appPath, err := findAppBundle(mountDir)
	if err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, "/usr/bin/codesign", "-dv", "--verbose=4", appPath).CombinedOutput()
	// codesign -dv 的详情输出在 stderr，CombinedOutput 已合并
	if err != nil && !codesignTeamIDRe.Match(out) {
		return fmt.Errorf("读取安装包签名失败: %s", strings.TrimSpace(string(out)))
	}
	got := parseCodesignTeamID(string(out))
	if got == "" {
		return errors.New("安装包缺少开发者签名（TeamIdentifier 为空）")
	}
	if !strings.EqualFold(got, teamID) {
		return fmt.Errorf("安装包签名不匹配（期望 Team ID %s，实际 %s）", teamID, got)
	}
	appendUpdateLog("signature verified: teamId=%s", got)
	return nil
}

// findAppBundle 在挂载点根目录找 .app
func findAppBundle(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("读取挂载目录失败: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasSuffix(e.Name(), ".app") {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", errors.New("安装包里没有找到 .app")
}

// parseCodesignTeamID 从 codesign -dv 输出里取 TeamIdentifier
func parseCodesignTeamID(output string) string {
	m := codesignTeamIDRe.FindStringSubmatch(output)
	if len(m) < 2 {
		return ""
	}
	id := strings.TrimSpace(m[1])
	if strings.EqualFold(id, "not set") {
		return ""
	}
	return id
}

// ---------- 下载缓存 ----------

// updateDownloadsDir 下载缓存根目录（每版本一个子目录）
func updateDownloadsDir() (string, error) {
	root, err := data.ConfigHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "updates", "downloads"), nil
}

// pruneUpdateDownloads 只保留一个版本的下载目录：keep 为空时保留版本号最大的那个。
// 每个安装包都在 10MB 量级，不清理会随着发版无限堆积。返回删除的目录数。
func pruneUpdateDownloads(keep string) int {
	base, err := updateDownloadsDir()
	if err != nil {
		return 0
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return 0
	}
	if keep == "" {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if keep == "" || compareVersions(e.Name(), keep) > 0 {
				keep = e.Name()
			}
		}
	}
	removed := 0
	for _, e := range entries {
		if e.IsDir() && e.Name() == keep {
			continue
		}
		if err := os.RemoveAll(filepath.Join(base, e.Name())); err == nil {
			removed++
		}
	}
	if removed > 0 {
		appendUpdateLog("pruned %d stale download dirs (kept %q)", removed, keep)
	}
	return removed
}

// findDownloadedUpdate 扫描下载缓存，返回已就绪的版本与安装包路径。
// 只认非空且扩展名匹配当前平台的文件；.part 视为未完成，不参与恢复。
func findDownloadedUpdate() (version, path string, ok bool) {
	base, err := updateDownloadsDir()
	if err != nil {
		return "", "", false
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return "", "", false
	}
	allowed := updateAllowedExts()
	for _, e := range entries {
		if !e.IsDir() || compareVersions(e.Name(), Version) <= 0 {
			continue
		}
		files, ferr := os.ReadDir(filepath.Join(base, e.Name()))
		if ferr != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() || !extAllowed(allowed, filepath.Ext(f.Name())) {
				continue
			}
			fi, ierr := f.Info()
			if ierr != nil || fi.Size() == 0 {
				continue
			}
			if version == "" || compareVersions(e.Name(), version) > 0 {
				version = e.Name()
				path = filepath.Join(base, e.Name(), f.Name())
			}
		}
	}
	if path == "" {
		return "", "", false
	}
	return version, path, true
}

// ---------- 安装 ----------

// InstallDownloadedUpdate 安装已下载的安装包并重启。
// macOS 挂载 DMG 替换 .app，Windows 运行安装器或就地替换 exe，其余平台返回明确提示。
func (u *UpdateAPI) InstallDownloadedUpdate() *UpdateInstallResult {
	if u.app == nil || u.app.ctx == nil {
		return &UpdateInstallResult{Success: false, Message: "应用未就绪"}
	}
	updateDownloads.mu.Lock()
	path := updateDownloads.filePath
	running := updateDownloads.running
	updateDownloads.mu.Unlock()
	if running {
		return &UpdateInstallResult{Success: false, Message: "安装包还在下载，请等待完成"}
	}
	path = strings.TrimSpace(path)
	if path == "" {
		// 进程重启后内存状态是空的，先看磁盘上是否已有下载好的安装包
		if _, found, ok := findDownloadedUpdate(); ok {
			path = found
		}
	}
	if path == "" {
		return &UpdateInstallResult{Success: false, Message: "还没有下载安装包"}
	}
	if fi, err := os.Stat(path); err != nil || fi.IsDir() {
		return &UpdateInstallResult{Success: false, Message: "安装包已不存在，请重新下载"}
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch goruntime.GOOS {
	case "darwin":
		return u.app.installMacUpdate(path, ext)
	case "windows":
		return u.app.installWindowsUpdate(path, ext)
	default:
		return &UpdateInstallResult{
			Success: false,
			Message: fmt.Sprintf("%s 暂不支持自动安装，安装包已下载，请手动安装", updatePlatformName()),
		}
	}
}

// installMacUpdate 复用本地升级流程：暂存 → 起替换脚本 → 退出应用
func (u *UpdateAPI) installMacUpdate(path, ext string) *UpdateInstallResult {
	if ext != ".dmg" {
		return &UpdateInstallResult{Success: false, Message: "安装包格式不支持，macOS 需要 .dmg 文件"}
	}
	staged, err := stageLocalDMG(path)
	if err != nil {
		return &UpdateInstallResult{Success: false, Message: "暂存安装包失败: " + err.Error()}
	}
	setCurrentStaged(staged)
	if err := launchMacUpdate(staged); err != nil {
		return &UpdateInstallResult{Success: false, Message: "启动升级失败: " + err.Error(), LogPath: staged.InstallLogPath}
	}
	u.app.quitForUpdate()
	return &UpdateInstallResult{
		Success: true,
		Message: "正在安装并重启…配置目录 ~/.t-nexus 不会被改动",
		LogPath: staged.InstallLogPath,
	}
}

// installWindowsUpdate 先退出自身，再由后台脚本运行安装器并从绿包就地替换，
// 避免安装器去覆盖正在运行的 exe；安装完成后自动拉起新版本。
func (u *UpdateAPI) installWindowsUpdate(path, ext string) *UpdateInstallResult {
	if !extAllowed(updateAllowedExts(), ext) {
		return &UpdateInstallResult{Success: false, Message: "安装包格式不支持，Windows 需要 .exe 或 .msi 文件"}
	}
	exePath, err := os.Executable()
	if err != nil {
		return &UpdateInstallResult{Success: false, Message: "定位当前程序失败: " + err.Error()}
	}
	if updateAssetLooksLikeInstaller(path, ext) {
		if err := scheduleWindowsInstaller(path, ext, exePath); err != nil {
			return &UpdateInstallResult{Success: false, Message: "启动安装程序失败: " + err.Error()}
		}
		appendUpdateLog("windows installer scheduled: %s", path)
		u.app.quitForUpdate()
		return &UpdateInstallResult{Success: true, Message: "正在退出并安装，安装完成后会自动重新打开"}
	}
	// 绿色包：Windows 允许重命名运行中的 exe，改名后覆盖即可就地升级。
	// 先记录回滚点（exe.old），新版本启动 20 秒未确认稳定会自动回退。
	MarkUpdatePending(Version, "", exePath, exePath+".old")
	if err := replaceWindowsExecutable(path, exePath); err != nil {
		AbortUpdatePending()
		return &UpdateInstallResult{Success: false, Message: "替换程序失败: " + err.Error()}
	}
	if err := scheduleWindowsRestart(exePath); err != nil {
		return &UpdateInstallResult{Success: false, Message: "新版本已就位，但自动启动失败，请手动打开: " + err.Error()}
	}
	appendUpdateLog("windows executable replaced: %s", exePath)
	u.app.quitForUpdate()
	return &UpdateInstallResult{Success: true, Message: "正在替换程序并重新启动…"}
}

// quitForUpdate 允许退出并关闭应用，让安装流程接管文件
func (u *UpdateAPI) quitForUpdate() {
	go func() {
		time.Sleep(300 * time.Millisecond)
		if u.app.ctx != nil {
			markAllowQuit()
			wailsRuntime.Quit(u.app.ctx)
		}
	}()
}

// SkipUpdateVersion 跳过某个版本，不再在启动时提示
func (u *UpdateAPI) SkipUpdateVersion(version string) error {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if version == "" {
		return errors.New("版本号为空")
	}
	s := u.app.GetUpdateSettings()
	s.SkippedVersion = version
	return writeUpdateSettings(s)
}

// ClearSkippedUpdateVersion 清除「跳过此版本」，下次仍会提示
func (u *UpdateAPI) ClearSkippedUpdateVersion() error {
	s := u.app.GetUpdateSettings()
	if s.SkippedVersion == "" {
		return nil
	}
	s.SkippedVersion = ""
	return writeUpdateSettings(s)
}

// autoCheckUpdate 启动后延迟检查一次；有更新且未被跳过时广播 update:available
func (u *UpdateAPI) autoCheckUpdate() {
	go func() {
		time.Sleep(4 * time.Second)
		// 清理历史版本安装包：每个约 10MB，只保留最新一份
		pruneUpdateDownloads("")
		settings := u.app.GetUpdateSettings()
		if !settings.AutoCheck {
			appendUpdateLog("auto check skipped: disabled")
			return
		}
		if t, err := time.Parse(time.RFC3339, settings.LastCheckedAt); err == nil && time.Since(t) < updateAutoCheckInterval {
			appendUpdateLog("auto check skipped: checked recently at %s", settings.LastCheckedAt)
			return
		}
		res := u.app.CheckAppUpdate(true)
		if !res.OK {
			return
		}
		appendUpdateLog("auto check ok: current=%s latest=%s hasUpdate=%v", res.CurrentVersion, res.LatestVersion, res.HasUpdate)
		if !res.HasUpdate || res.Skipped || u.app.ctx == nil {
			return
		}
		wailsRuntime.EventsEmit(u.app.ctx, "update:available", res)
	}()
}

// updateLogPath 升级日志路径（~/.t-nexus/update.log），用于排查检查/下载失败
func updateLogPath() string {
	root, err := data.ConfigHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(root, "update.log")
}

// appendUpdateLog 追加一行升级日志；超过 256KB 时截断重来，避免无限增长
func appendUpdateLog(format string, args ...any) {
	path := updateLogPath()
	if path == "" {
		return
	}
	if fi, err := os.Stat(path); err == nil && fi.Size() > 256*1024 {
		_ = os.Remove(path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	line := fmt.Sprintf("[%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
	_, _ = f.WriteString(line)
}

// sanitizePathSegment 只保留安全字符，避免版本号/文件名拼出目录穿越
func sanitizePathSegment(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.' || r == '-' || r == '_' || r == '+':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), ".")
	if len(out) > 120 {
		out = out[:120]
	}
	return out
}

// fileNameFromURL 取 URL 最后一段作为文件名
func fileNameFromURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	base := filepath.Base(u.Path)
	if base == "/" || base == "." {
		return ""
	}
	return base
}
