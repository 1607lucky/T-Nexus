package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.1.0", "0.1.0", 0},
		{"v0.2.0", "0.1.9", 1},
		{"0.1.0", "0.10.0", -1},
		{"1.0", "1.0.0", 0},
		{"1.0.1", "1.0", 1},
		{"1.0.0-beta.1", "1.0.0", -1},
		{"1.0.0", "1.0.0-rc.1", 1},
		{"1.0.0-alpha", "1.0.0-beta", -1},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Fatalf("compareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestPickReleaseAsset(t *testing.T) {
	want := expectedReleaseAssetName("v1.2.3")
	if want == "" {
		t.Skip("当前平台无期望安装包名")
	}
	assets := []githubAsset{
		{Name: "other.zip", BrowserDownloadURL: "https://github.com/x/y/releases/download/v1.2.3/other.zip"},
		{Name: want, BrowserDownloadURL: "https://github.com/x/y/releases/download/v1.2.3/" + want, Size: 10},
	}
	got := pickReleaseAsset(assets, "v1.2.3")
	if got == nil || got.Name != want {
		t.Fatalf("未精确命中: %+v want=%s", got, want)
	}
	if pickReleaseAsset(nil, "v1.2.3") != nil {
		t.Fatal("空资产列表不应命中")
	}
}

func TestBuildDownloadSources(t *testing.T) {
	raw := "https://github.com/1607lucky/T-Nexus/releases/download/v1.0.0/T-Nexus-1.0.0-MacOS-Arm64.dmg"
	sources := buildDownloadSources(raw, "https://mirror.example.com")
	if len(sources) < 3 {
		t.Fatalf("源太少: %+v", sources)
	}
	if sources[0].Label != "GitHub" || sources[0].URL != raw || !sources[0].Direct {
		t.Fatalf("首个源应为 GitHub 直连: %+v", sources[0])
	}
	foundCustom := false
	for _, s := range sources {
		if s.Label == "自定义" {
			foundCustom = true
			if !strings.HasPrefix(s.URL, "https://mirror.example.com/") {
				t.Fatalf("自定义源 URL 不对: %s", s.URL)
			}
		}
	}
	if !foundCustom {
		t.Fatal("应包含自定义源")
	}
	src, ok := pickDownloadSource(sources, "ghfast.top")
	if !ok || !strings.Contains(src.URL, "ghfast.top/") {
		t.Fatalf("ghfast 源不对: ok=%v %+v", ok, src)
	}
}

func TestFetchGitHubLatestRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(githubRelease{
			TagName: "v0.2.0",
			Body:    "修个东西",
			Assets:  []githubAsset{{Name: "a.dmg", BrowserDownloadURL: "https://github.com/x/a.dmg", Size: 1}},
		})
	}))
	defer srv.Close()
	rel, err := fetchGitHubLatestRelease(srv.URL + "/releases/latest")
	if err != nil {
		t.Fatalf("拉取 Release 失败: %v", err)
	}
	if rel.TagName != "v0.2.0" || rel.Body != "修个东西" {
		t.Fatalf("Release 解析结果不对: %+v", rel)
	}
}

func TestFetchGitHubLatestReleaseNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
	}))
	defer srv.Close()
	if _, err := fetchGitHubLatestRelease(srv.URL + "/releases/latest"); err == nil {
		t.Fatal("404 应返回错误")
	}
}

func TestValidateUpdateURL(t *testing.T) {
	okURLs := []string{"https://oss.example.com/a.json", "http://127.0.0.1:8080/a.json"}
	for _, u := range okURLs {
		if err := validateUpdateURL(u); err != nil {
			t.Fatalf("%q 应允许: %v", u, err)
		}
	}
	badURLs := []string{"ftp://x/a.json", "http://example.com/a.json", "not-a-url"}
	for _, u := range badURLs {
		if err := validateUpdateURL(u); err == nil {
			t.Fatalf("%q 应拒绝", u)
		}
	}
}

func TestDownloadUpdateAssetWithChecksum(t *testing.T) {
	payload := []byte("fake dmg payload for update test")
	sum := sha256.Sum256(payload)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "T-Nexus.dmg", time.Unix(0, 0), bytes.NewReader(payload))
	}))
	defer srv.Close()

	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	asset := UpdateAsset{URL: srv.URL + "/T-Nexus.dmg", Size: int64(len(payload)), SHA256: hex.EncodeToString(sum[:])}
	path, err := downloadUpdateAsset(context.Background(), "9.9.9", asset, nil)
	if err != nil {
		t.Fatalf("下载失败: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取下载文件失败: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("下载内容不一致: %q", string(got))
	}
	if filepath.Base(path) != "T-Nexus.dmg" {
		t.Fatalf("文件名不对: %s", path)
	}
	// 重复下载应命中已存在且校验通过的文件，不重新请求
	if again, err := downloadUpdateAsset(context.Background(), "9.9.9", asset, nil); err != nil || again != path {
		t.Fatalf("复用已下载文件失败: %v / %s", err, again)
	}
}

func TestDownloadUpdateAssetChecksumMismatch(t *testing.T) {
	payload := []byte("tampered payload")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "T-Nexus.dmg", time.Unix(0, 0), bytes.NewReader(payload))
	}))
	defer srv.Close()

	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	asset := UpdateAsset{URL: srv.URL + "/T-Nexus.dmg", SHA256: hex.EncodeToString(make([]byte, 32))}
	if _, err := downloadUpdateAsset(context.Background(), "9.9.9", asset, nil); err == nil {
		t.Fatal("校验不通过时应报错")
	}
}

func TestCheckAppUpdateAndDownloadFlow(t *testing.T) {
	wantName := expectedReleaseAssetName("v99.0.0")
	if wantName == "" {
		t.Skip("当前平台无期望安装包名")
	}
	payload := []byte("end-to-end update payload")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, wantName) {
			http.ServeContent(w, r, wantName, time.Unix(0, 0), bytes.NewReader(payload))
			return
		}
		assetURL := "http://" + r.Host + "/files/" + wantName
		_ = json.NewEncoder(w).Encode(githubRelease{
			TagName: "v99.0.0",
			Body:    "e2e",
			Assets: []githubAsset{{
				Name:               wantName,
				BrowserDownloadURL: assetURL,
				Size:               int64(len(payload)),
			}},
		})
	}))
	defer srv.Close()

	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	withGitHubReleasesAPI(t, srv.URL+"/releases/latest")
	withAppVersion(t, "1.0.0")

	a := NewApp()
	if err := a.SetUpdateAutoCheck(true); err != nil {
		t.Fatalf("保存升级设置失败: %v", err)
	}
	res := a.CheckAppUpdate(true)
	if !res.OK || !res.HasUpdate {
		t.Fatalf("应检出更新: %+v", res)
	}
	if res.LatestVersion != "99.0.0" {
		t.Fatalf("版本号未去掉 v 前缀: %q", res.LatestVersion)
	}
	if res.Asset.URL == "" || len(res.DownloadSources) == 0 {
		t.Fatalf("未取到安装包或下载源: %+v", res)
	}
	if err := a.StartUpdateDownload("GitHub"); err != nil {
		t.Fatalf("启动下载失败: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		st := a.GetUpdateDownloadState()
		if st.Stage == "ready" {
			if _, err := os.Stat(st.FilePath); err != nil {
				t.Fatalf("下载文件不存在: %v", err)
			}
			break
		}
		if st.Stage == "error" {
			t.Fatalf("下载失败: %s", st.Message)
		}
		if time.Now().After(deadline) {
			t.Fatalf("下载超时，最后状态: %+v", st)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := a.SkipUpdateVersion("99.0.0"); err != nil {
		t.Fatalf("跳过版本失败: %v", err)
	}
	if got := a.GetUpdateSettings().SkippedVersion; got != "99.0.0" {
		t.Fatalf("跳过版本未保存: %q", got)
	}
}

// resetUpdateDownloadState 清掉全局下载状态，避免用例之间互相污染
func resetUpdateDownloadState(t *testing.T) {
	t.Helper()
	updateDownloads.mu.Lock()
	updateDownloads.running = false
	updateDownloads.cancel = nil
	updateDownloads.version = ""
	updateDownloads.filePath = ""
	updateDownloads.progress = UpdateProgress{}
	updateDownloads.mu.Unlock()
}

// withGitHubReleasesAPI 把 Releases API 指向测试服务，并在结束后恢复
func withGitHubReleasesAPI(t *testing.T, url string) {
	t.Helper()
	origin := activeGitHubReleasesAPIURL
	activeGitHubReleasesAPIURL = url
	t.Cleanup(func() { activeGitHubReleasesAPIURL = origin })
}

// withAppVersion 临时修改当前版本号
func withAppVersion(t *testing.T, version string) {
	t.Helper()
	origin := Version
	Version = version
	t.Cleanup(func() { Version = origin })
}

func TestSetUpdateDownloadPrefs(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	a := NewApp()
	if err := a.SetUpdateDownloadPrefs("ghfast.top", "https://mirror.example.com"); err != nil {
		t.Fatalf("保存下载偏好失败: %v", err)
	}
	s := a.GetUpdateSettings()
	if s.PreferredDownloadSource != "ghfast.top" || s.CustomProxyBase != "https://mirror.example.com" {
		t.Fatalf("下载偏好未保存: %+v", s)
	}
	if err := a.SetUpdateDownloadPrefs("GitHub", "ftp://bad"); err == nil {
		t.Fatal("非法自定义代理应拒绝")
	}
}

func TestPruneUpdateDownloadsKeepsNewest(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	base, err := updateDownloadsDir()
	if err != nil {
		t.Fatalf("取下载目录失败: %v", err)
	}
	for _, v := range []string{"1.0.0", "1.2.0", "0.9.9"} {
		dir := filepath.Join(base, v)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("建目录失败: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "pkg"+updateDefaultExt()), []byte("x"), 0o600); err != nil {
			t.Fatalf("写文件失败: %v", err)
		}
	}
	if removed := pruneUpdateDownloads(""); removed != 2 {
		t.Fatalf("应删除 2 个旧目录，实际 %d", removed)
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatalf("读目录失败: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "1.2.0" {
		t.Fatalf("应只保留 1.2.0，实际 %+v", entries)
	}
}

func TestGetUpdateDownloadStateRestoresFromDisk(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	resetUpdateDownloadState(t)
	withAppVersion(t, "1.0.0")

	base, err := updateDownloadsDir()
	if err != nil {
		t.Fatalf("取下载目录失败: %v", err)
	}
	dir := filepath.Join(base, "1.4.0")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	pkg := filepath.Join(dir, "T-Nexus"+updateDefaultExt())
	if err := os.WriteFile(pkg, []byte("payload"), 0o600); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}
	// 未完成的 .part 不应被当成已就绪
	if err := os.WriteFile(pkg+".part", []byte("half"), 0o600); err != nil {
		t.Fatalf("写 part 失败: %v", err)
	}

	st := (NewApp()).GetUpdateDownloadState()
	if st.Stage != "ready" || st.FilePath != pkg {
		t.Fatalf("未恢复已下载状态: %+v", st)
	}
	// 旧版本目录不应被恢复
	if _, _, ok := findDownloadedUpdate(); !ok {
		t.Fatal("应能找到已下载安装包")
	}
	resetUpdateDownloadState(t)
	withAppVersion(t, "1.9.0")
	if _, _, ok := findDownloadedUpdate(); ok {
		t.Fatal("低于当前版本的安装包不应恢复")
	}
}

func TestParseCodesignTeamID(t *testing.T) {
	out := "Executable=/tmp/T-Nexus.app/Contents/MacOS/T-Nexus\nIdentifier=com.example.tnexus\nTeamIdentifier=ABCDE12345\nSealed Resources=yes\n"
	if got := parseCodesignTeamID(out); got != "ABCDE12345" {
		t.Fatalf("解析 Team ID 失败: %q", got)
	}
	adhoc := "Identifier=com.example.tnexus\nTeamIdentifier=not set\n"
	if got := parseCodesignTeamID(adhoc); got != "" {
		t.Fatalf("ad-hoc 签名不应有 Team ID: %q", got)
	}
	if got := parseCodesignTeamID("garbage"); got != "" {
		t.Fatalf("无关输出应返回空: %q", got)
	}
}

func TestExtAllowed(t *testing.T) {
	allowed := []string{".exe", ".msi"}
	for _, ext := range []string{".exe", ".EXE", ".msi"} {
		if !extAllowed(allowed, ext) {
			t.Fatalf("%q 应被允许", ext)
		}
	}
	if extAllowed(allowed, ".dmg") {
		t.Fatal(".dmg 不在 Windows 白名单内")
	}
	if !extAllowed([]string{updateDefaultExt()}, updateDefaultExt()) {
		t.Fatal("当前平台默认扩展名应被允许")
	}
}

func TestUpdateAssetLooksLikeInstaller(t *testing.T) {
	cases := []struct {
		path string
		ext  string
		want bool
	}{
		{"/tmp/T-Nexus-amd64-installer.exe", ".exe", true},
		{"/tmp/T-Nexus-setup.exe", ".exe", true},
		{"/tmp/T-Nexus.msi", ".msi", true},
		{"/tmp/T-Nexus.exe", ".exe", false},
		{"/tmp/MyApp-Setup.exe", ".exe", true},
	}
	for _, c := range cases {
		if got := updateAssetLooksLikeInstaller(c.path, c.ext); got != c.want {
			t.Errorf("updateAssetLooksLikeInstaller(%q, %q) = %v, 期望 %v", c.path, c.ext, got, c.want)
		}
	}
}

func TestVerifyUpdateSignatureSkippedWithoutTeamID(t *testing.T) {
	// 清单没给 teamId（ad-hoc 发布）时必须直接放行，否则现有发布全会失败
	if err := verifyUpdateSignature("/nonexistent/never.dmg", "  "); err != nil {
		t.Fatalf("未配置 teamId 时不应校验: %v", err)
	}
}

func TestVerifyUpdateSignatureRejectsAdhocBundle(t *testing.T) {
	if goruntime.GOOS != "darwin" {
		t.Skip("只有 macOS 走挂载校验")
	}
	dmg := filepath.Join("..", "dist", "release", "T-Nexus.dmg")
	if _, err := os.Stat(dmg); err != nil {
		t.Skip("本机没有已打包的 DMG，跳过挂载校验")
	}
	// 当前发布是 ad-hoc 签名，没有 Team ID，配了期望值就必须拦住
	err := verifyUpdateSignature(dmg, "ABCDE12345")
	if err == nil {
		t.Fatal("ad-hoc 安装包不应通过 Team ID 校验")
	}
	// 受限环境（沙箱、无 hdiutil 权限）挂不上盘，跳过而不是误报失败
	if strings.Contains(err.Error(), "挂载安装包失败") {
		t.Skipf("当前环境无法挂载 DMG: %v", err)
	}
	if !strings.Contains(err.Error(), "签名") {
		t.Fatalf("错误信息应说明签名问题: %v", err)
	}
}
