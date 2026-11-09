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

func TestPickUpdateAsset(t *testing.T) {
	m := UpdateManifest{Files: map[string]UpdateAsset{
		"darwin-arm64": {URL: "https://x/T-Nexus-arm64.dmg"},
		"darwin-amd64": {URL: "https://x/T-Nexus-amd64.dmg"},
	}}
	if a, ok := pickUpdateAsset(m, "darwin-arm64"); !ok || a.URL == "" {
		t.Fatalf("未取到 darwin-arm64 安装包: %+v ok=%v", a, ok)
	}
	if _, ok := pickUpdateAsset(m, "windows-amd64"); ok {
		t.Fatal("不存在的平台不应命中")
	}
	flat := UpdateManifest{URL: "https://x/T-Nexus.dmg", SHA256: "abc"}
	if a, ok := pickUpdateAsset(flat, "darwin-arm64"); !ok || a.SHA256 != "abc" {
		t.Fatalf("扁平清单未命中: %+v ok=%v", a, ok)
	}
	if _, ok := pickUpdateAsset(UpdateManifest{}, "darwin-arm64"); ok {
		t.Fatal("空清单不应命中")
	}
}

func TestFetchUpdateManifest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(UpdateManifest{Version: "v0.2.0", Notes: "修个东西"})
	}))
	defer srv.Close()
	m, err := fetchUpdateManifest(srv.URL + "/latest.json")
	if err != nil {
		t.Fatalf("拉取清单失败: %v", err)
	}
	if m.Version != "v0.2.0" || m.Notes != "修个东西" {
		t.Fatalf("清单解析结果不对: %+v", m)
	}
}

func TestFetchUpdateManifestNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("<Error><Code>NoSuchKey</Code></Error>"))
	}))
	defer srv.Close()
	if _, err := fetchUpdateManifest(srv.URL + "/latest.json"); err == nil {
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
	if updatePlatformKey() != "darwin-arm64" && updatePlatformKey() != "darwin-amd64" {
		t.Skip("当前平台不走 DMG 升级")
	}
	payload := []byte("end-to-end update payload")
	sum := sha256.Sum256(payload)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/T-Nexus.dmg" {
			http.ServeContent(w, r, "T-Nexus.dmg", time.Unix(0, 0), bytes.NewReader(payload))
			return
		}
		m := UpdateManifest{
			Version: "v99.0.0",
			Notes:   "e2e",
			Files: map[string]UpdateAsset{
				updatePlatformKey(): {
					URL:    "http://" + r.Host + "/T-Nexus.dmg",
					Size:   int64(len(payload)),
					SHA256: hex.EncodeToString(sum[:]),
				},
			},
		}
		_ = json.NewEncoder(w).Encode(m)
	}))
	defer srv.Close()

	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	// 清单地址产品内固定，测试通过变量注入本地服务
	origin := activeUpdateManifestURL
	activeUpdateManifestURL = srv.URL + "/latest.json"
	t.Cleanup(func() { activeUpdateManifestURL = origin })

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
	if res.Asset.SHA256 == "" {
		t.Fatal("未取到安装包校验值")
	}
	if err := a.StartUpdateDownload(); err != nil {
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
	// 再次检查应识别为已是最新版本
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

// withUpdateManifest 把清单地址指向测试服务，并在结束后恢复
func withUpdateManifest(t *testing.T, url string) {
	t.Helper()
	origin := activeUpdateManifestURL
	activeUpdateManifestURL = url
	t.Cleanup(func() { activeUpdateManifestURL = origin })
}

// withAppVersion 临时修改当前版本号
func withAppVersion(t *testing.T, version string) {
	t.Helper()
	origin := Version
	Version = version
	t.Cleanup(func() { Version = origin })
}

func TestCheckAppUpdateMandatory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(UpdateManifest{
			Version:   "9.0.0",
			Mandatory: true,
			Files:     map[string]UpdateAsset{updatePlatformKey(): {URL: "https://x/T-Nexus.pkg"}},
		})
	}))
	defer srv.Close()
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	withUpdateManifest(t, srv.URL+"/latest.json")
	withAppVersion(t, "1.0.0")

	res := (NewApp()).CheckAppUpdate(false)
	if !res.OK || !res.HasUpdate {
		t.Fatalf("应检出更新: %+v", res)
	}
	if !res.Mandatory || !res.Forced {
		t.Fatalf("mandatory 应同时置 forced: %+v", res)
	}
	if res.Skipped {
		t.Fatal("强制更新不应被标记为已跳过")
	}
}

func TestCheckAppUpdateBelowMinSupported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(UpdateManifest{
			Version:      "2.0.0",
			MinSupported: "1.5.0",
			Files:        map[string]UpdateAsset{updatePlatformKey(): {URL: "https://x/T-Nexus.pkg"}},
		})
	}))
	defer srv.Close()
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	withUpdateManifest(t, srv.URL+"/latest.json")
	withAppVersion(t, "1.0.0")

	res := (NewApp()).CheckAppUpdate(false)
	if !res.Forced {
		t.Fatalf("低于最低版本应强制更新: %+v", res)
	}
	if res.MinSupported != "1.5.0" {
		t.Fatalf("minSupported 未回传: %q", res.MinSupported)
	}

	// 版本达标后不再强制，但仍有更新
	withAppVersion(t, "1.9.0")
	res = (NewApp()).CheckAppUpdate(false)
	if res.Forced {
		t.Fatalf("版本达标不应强制: %+v", res)
	}
	if !res.HasUpdate {
		t.Fatalf("1.9.0 < 2.0.0 应提示更新: %+v", res)
	}
}

func TestSkipUpdateVersionRejectedWhenForced(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(UpdateManifest{Version: "3.0.0", Mandatory: true})
	}))
	defer srv.Close()
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	withUpdateManifest(t, srv.URL+"/latest.json")
	withAppVersion(t, "1.0.0")

	a := NewApp()
	if err := a.SkipUpdateVersion("3.0.0"); err == nil {
		t.Fatal("强制更新不应允许跳过")
	}
	if got := a.GetUpdateSettings().SkippedVersion; got != "" {
		t.Fatalf("跳过失败不应写入配置: %q", got)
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
