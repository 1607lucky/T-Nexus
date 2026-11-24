package knowledge

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"TNexus/mcp/storekit"
)

// MarketItem 技能市场条目：可内嵌正文，也可指向可校验的 URL
type MarketItem struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Triggers    []string `json:"triggers"`
	Category    string   `json:"category"`
	Body        string   `json:"-"`
	URL         string   `json:"url,omitempty"`
	SHA256      string   `json:"sha256,omitempty"`
	Prompt      string   `json:"prompt,omitempty"`
	Installed   bool     `json:"installed"`
}

// MarketInstallResult 安装结果
type MarketInstallResult struct {
	Name      string `json:"name"`
	Overwrote bool   `json:"overwrote"`
	Source    string `json:"source"`
	SHA256    string `json:"sha256,omitempty"`
	Bytes     int    `json:"bytes"`
}

// MarketCatalog 随应用分发的策展目录（内嵌正文，开箱可装）
func MarketCatalog() []MarketItem {
	return []MarketItem{
		{
			ID: "pack-release-checklist", Name: "release-checklist", Title: "发布检查清单",
			Description: "发布前核对流水线预检、最近失败与回滚要点（只读建议）",
			Triggers:    []string{"发布", "上线", "checklist", "预检", "回滚"},
			Category:    "release", Prompt: "release-preflight",
			Body: SkillDocBody("release-checklist", "发布前核对流水线预检、最近失败与回滚要点",
				[]string{"发布", "上线", "checklist", "预检", "回滚"},
				"# 发布检查清单\n\n1. get_pipeline / preflight_pipeline：变量、目标服务器、S3、凭据占位符\n2. list_pipeline_runs（limit=5）：最近失败原因是否已消除\n3. 有人工卡点（approve）的阶段：确认值班人在场\n4. 回滚：准备好上一版产物路径 / 配置快照\n5. 不要在未确认前 run_pipeline\n\n输出：可以发布 / 阻塞项列表 + 值班确认项。\n"),
		},
		{
			ID: "pack-mysql-index-triage", Name: "mysql-index-triage", Title: "MySQL 索引排查",
			Description: "用 db_slow_queries + db_index_advice + db_explain 做只读索引排查",
			Triggers:    []string{"mysql", "索引", "慢查询", "全表扫描"},
			Category:    "db", Prompt: "slow-query-investigate",
			Body: SkillDocBody("mysql-index-triage", "MySQL 只读索引与慢查询排查",
				[]string{"mysql", "索引", "慢查询", "全表扫描"},
				"# MySQL 索引排查\n\n1. db_ping → db_slow_queries（min_ms 可调）\n2. 挑 avg_ms / rows_examined 高的语句：db_explain\n3. 嫌疑表：db_describe → db_index_advice\n4. 输出 DDL 草稿（CREATE INDEX），标注「需人工执行」\n5. 禁止 db_exec / ALTER TABLE\n"),
		},
		{
			ID: "pack-incident-first-15", Name: "incident-first-15", Title: "故障前 15 分钟",
			Description: "线上故障首轮只读排查：系统/磁盘/服务/日志/端口",
			Triggers:    []string{"故障", "告警", "宕机", "502", "超时", "incident"},
			Category:    "ops", Prompt: "service-outage-triage",
			Body: SkillDocBody("incident-first-15", "故障前 15 分钟只读排查",
				[]string{"故障", "告警", "宕机", "502", "超时", "incident"},
				"# 故障前 15 分钟\n\n1. list_servers → system_info / disk_usage / port_check / service_status\n2. tail_log 看最近错误（控制行数）\n3. 需要命令时再 ssh_exec，必填 intent，先只读\n4. 涉及改配置/重启：走审批，写清回滚\n5. 禁止 rm -rf、mkfs、关机类命令\n"),
		},
		{
			ID: "pack-safe-secret-write", Name: "safe-secret-write", Title: "安全写凭据到远端",
			Description: "配置文件写入密码时必须走 vault 占位，禁止拼进命令",
			Triggers:    []string{"写密码", "配置文件", "vault", "sftp_write", "凭据"},
			Category:    "security",
			Body: SkillDocBody("safe-secret-write", "安全写凭据到远端配置",
				[]string{"写密码", "配置文件", "vault", "sftp_write", "凭据"},
				"# 安全写凭据\n\n1. 人先在凭据库登记，或 install_with_secret / save_credential\n2. sftp_write / write_from_vault 使用 {{vault:id}} / {{vault:id.field}}\n3. 禁止在 ssh_exec 里 echo 密码或 openssl rand 回显\n4. 敏感路径（.ssh、*.pem、.env）会被拦截\n"),
		},
	}
}

// ListMarket 市场目录（附带是否已安装；正文不回传）
func (k *Knowledge) ListMarket() []MarketItem {
	if k == nil {
		return nil
	}
	cat := MarketCatalog()
	out := make([]MarketItem, 0, len(cat))
	for _, it := range cat {
		it.Installed = k.UserSkillExists(it.Name) || k.IsBuiltinSkill(it.Name)
		it.Body = ""
		out = append(out, it)
	}
	return out
}

// InstallMarketItem 从策展目录安装
func (k *Knowledge) InstallMarketItem(id string, overwrite bool) (MarketInstallResult, error) {
	if k == nil {
		return MarketInstallResult{}, fmt.Errorf("技能库未初始化")
	}
	id = strings.TrimSpace(id)
	var item *MarketItem
	for _, it := range MarketCatalog() {
		if it.ID == id || it.Name == id {
			cp := it
			item = &cp
			break
		}
	}
	if item == nil {
		return MarketInstallResult{}, storekit.WrapErr("[notfound]", "市场条目不存在: "+id)
	}
	if item.Body == "" && item.URL == "" {
		return MarketInstallResult{}, storekit.WrapErr("[denied]", "该条目没有可安装内容")
	}
	if item.Body != "" {
		return k.InstallSkillBody(item.Name, item.Body, overwrite, "market:"+item.ID)
	}
	return k.InstallSkillFromURL(item.URL, item.SHA256, overwrite)
}

// InstallSkillFromURL 从 URL 下载技能包并安装
func (k *Knowledge) InstallSkillFromURL(rawURL, expectedSHA256 string, overwrite bool) (MarketInstallResult, error) {
	if k == nil {
		return MarketInstallResult{}, fmt.Errorf("技能库未初始化")
	}
	rawURL = strings.TrimSpace(rawURL)
	expectedSHA256 = strings.ToLower(strings.TrimSpace(expectedSHA256))
	if rawURL == "" {
		return MarketInstallResult{}, storekit.WrapErr("[denied]", "URL 不能为空")
	}
	if !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://127.0.0.1") && !strings.HasPrefix(rawURL, "http://localhost") {
		return MarketInstallResult{}, storekit.WrapErr("[denied]", "仅允许 https://（本机调试可用 http://127.0.0.1）")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(rawURL)
	if err != nil {
		return MarketInstallResult{}, storekit.WrapErr("[denied]", "下载失败: "+err.Error())
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return MarketInstallResult{}, storekit.WrapErr("[denied]", fmt.Sprintf("下载失败：HTTP %d", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20+1))
	if err != nil {
		return MarketInstallResult{}, storekit.WrapErr("[denied]", "读取下载内容失败")
	}
	if len(body) > 2<<20 {
		return MarketInstallResult{}, storekit.WrapErr("[denied]", "技能包超过 2 MiB 上限")
	}
	sum := sha256.Sum256(body)
	got := hex.EncodeToString(sum[:])
	if expectedSHA256 != "" && got != expectedSHA256 {
		return MarketInstallResult{}, storekit.WrapErr("[denied]", "内容校验失败：SHA256 与期望不一致（期望 "+expectedSHA256+"，实际 "+got+"）")
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	nameHint := strings.TrimSuffix(BaseNameFromURL(rawURL), ".md")
	if strings.Contains(ct, "zip") || strings.HasSuffix(strings.ToLower(rawURL), ".zip") {
		res, err := k.ImportSkillsFromBytes(body, nameHint+".zip", overwrite)
		if err != nil {
			return MarketInstallResult{}, err
		}
		name := FirstOr(res.Imported, FirstOr(res.Overwritten, nameHint))
		return MarketInstallResult{
			Name:      name,
			Overwrote: len(res.Overwritten) > 0,
			Source:    rawURL,
			SHA256:    got,
			Bytes:     len(body),
		}, nil
	}
	text := string(body)
	name, normalized, nerr := NormalizeImportedSkill(nameHint, text)
	if nerr != nil {
		return MarketInstallResult{}, storekit.WrapErr("[denied]", nerr.Error())
	}
	res, err := k.InstallSkillBody(name, normalized, overwrite, rawURL+"#"+got)
	if err != nil {
		return MarketInstallResult{}, err
	}
	res.SHA256 = got
	res.Bytes = len(body)
	return res, nil
}

// InstallSkillBody 写入用户技能正文
func (k *Knowledge) InstallSkillBody(name, body string, overwrite bool, source string) (MarketInstallResult, error) {
	if k.IsBuiltinSkill(name) {
		return MarketInstallResult{}, storekit.WrapErr("[denied]", "与内置技能同名，不能覆盖: "+name)
	}
	exists := k.UserSkillExists(name)
	if exists && !overwrite {
		return MarketInstallResult{}, storekit.WrapErr("[denied]", "用户技能已存在，请勾选覆盖: "+name)
	}
	if err := k.SaveUserSkill(name, body); err != nil {
		return MarketInstallResult{}, err
	}
	sum := sha256.Sum256([]byte(body))
	return MarketInstallResult{
		Name:      name,
		Overwrote: exists,
		Source:    source,
		SHA256:    hex.EncodeToString(sum[:]),
		Bytes:     len(body),
	}, nil
}

// BaseNameFromURL URL 路径末段
func BaseNameFromURL(u string) string {
	u = strings.TrimSpace(u)
	if i := strings.IndexByte(u, '?'); i >= 0 {
		u = u[:i]
	}
	if i := strings.LastIndexByte(u, '/'); i >= 0 {
		u = u[i+1:]
	}
	if u == "" {
		return "skill"
	}
	return u
}

// FirstOr 取列表首个非空，否则 fallback
func FirstOr(list []string, fallback string) string {
	if len(list) > 0 && strings.TrimSpace(list[0]) != "" {
		return list[0]
	}
	return fallback
}
