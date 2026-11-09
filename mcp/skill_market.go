package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// SkillMarketItem 技能市场条目：可内嵌正文，也可指向可校验的 URL
type SkillMarketItem struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Triggers    []string `json:"triggers"`
	// Category 分组：ops / db / security / release
	Category string `json:"category"`
	// Body 非空时直接从内嵌内容安装（不依赖外网）
	Body string `json:"-"`
	// URL + SHA256：从外网安装时必须校验内容哈希
	URL    string `json:"url,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	// Prompt 关联的内置提示词名（仅展示，安装技能不会改 prompts）
	Prompt string `json:"prompt,omitempty"`
	// Installed 当前是否已作为用户技能存在
	Installed bool `json:"installed"`
}

// SkillMarketInstallResult 安装结果
type SkillMarketInstallResult struct {
	Name      string `json:"name"`
	Overwrote bool   `json:"overwrote"`
	Source    string `json:"source"`
	SHA256    string `json:"sha256,omitempty"`
	Bytes     int    `json:"bytes"`
}

// skillMarketCatalog 随应用分发的策展目录（内嵌正文，开箱可装）
func skillMarketCatalog() []SkillMarketItem {
	return []SkillMarketItem{
		{
			ID: "pack-release-checklist", Name: "release-checklist", Title: "发布检查清单",
			Description: "发布前核对流水线预检、最近失败与回滚要点（只读建议）",
			Triggers:    []string{"发布", "上线", "checklist", "预检", "回滚"},
			Category:    "release", Prompt: "release-preflight",
			Body: skillDoc("release-checklist", "发布前核对流水线预检、最近失败与回滚要点",
				[]string{"发布", "上线", "checklist", "预检", "回滚"},
				"# 发布检查清单\n\n1. get_pipeline / preflight_pipeline：变量、目标服务器、S3、凭据占位符\n2. list_pipeline_runs（limit=5）：最近失败原因是否已消除\n3. 有人工卡点（approve）的阶段：确认值班人在场\n4. 回滚：准备好上一版产物路径 / 配置快照\n5. 不要在未确认前 run_pipeline\n\n输出：可以发布 / 阻塞项列表 + 值班确认项。\n").Body,
		},
		{
			ID: "pack-mysql-index-triage", Name: "mysql-index-triage", Title: "MySQL 索引排查",
			Description: "用 db_slow_queries + db_index_advice + db_explain 做只读索引排查",
			Triggers:    []string{"mysql", "索引", "慢查询", "全表扫描"},
			Category:    "db", Prompt: "slow-query-investigate",
			Body: skillDoc("mysql-index-triage", "MySQL 只读索引与慢查询排查",
				[]string{"mysql", "索引", "慢查询", "全表扫描"},
				"# MySQL 索引排查\n\n1. db_ping → db_slow_queries（min_ms 可调）\n2. 挑 avg_ms / rows_examined 高的语句：db_explain\n3. 嫌疑表：db_describe → db_index_advice\n4. 输出 DDL 草稿（CREATE INDEX），标注「需人工执行」\n5. 禁止 db_exec / ALTER TABLE\n").Body,
		},
		{
			ID: "pack-incident-first-15", Name: "incident-first-15", Title: "故障前 15 分钟",
			Description: "线上故障首轮只读排查：系统/磁盘/服务/日志/端口",
			Triggers:    []string{"故障", "告警", "宕机", "502", "超时", "incident"},
			Category:    "ops", Prompt: "service-outage-triage",
			Body: skillDoc("incident-first-15", "故障前 15 分钟只读排查",
				[]string{"故障", "告警", "宕机", "502", "超时", "incident"},
				"# 故障前 15 分钟\n\n1. list_servers → system_info / disk_usage / port_check / service_status\n2. tail_log 看最近错误（控制行数）\n3. 需要命令时再 ssh_exec，必填 intent，先只读\n4. 涉及改配置/重启：走审批，写清回滚\n5. 禁止 rm -rf、mkfs、关机类命令\n").Body,
		},
		{
			ID: "pack-safe-secret-write", Name: "safe-secret-write", Title: "安全写凭据到远端",
			Description: "配置文件写入密码时必须走 vault 占位，禁止拼进命令",
			Triggers:    []string{"写密码", "配置文件", "vault", "sftp_write", "凭据"},
			Category:    "security",
			Body: skillDoc("safe-secret-write", "安全写凭据到远端配置",
				[]string{"写密码", "配置文件", "vault", "sftp_write", "凭据"},
				"# 安全写凭据\n\n1. 人先在凭据库登记，或 install_with_secret / save_credential\n2. sftp_write / write_from_vault 使用 {{vault:id}} / {{vault:id.field}}\n3. 禁止在 ssh_exec 里 echo 密码或 openssl rand 回显\n4. 敏感路径（.ssh、*.pem、.env）会被拦截\n").Body,
		},
	}
}

// ListSkillMarket 市场目录（附带是否已安装）
func (s *Service) ListSkillMarket() []SkillMarketItem {
	if s.knowledge == nil {
		return nil
	}
	cat := skillMarketCatalog()
	out := make([]SkillMarketItem, 0, len(cat))
	for _, it := range cat {
		it.Installed = s.knowledge.UserSkillExists(it.Name) || s.knowledge.IsBuiltinSkill(it.Name)
		it.Body = "" // 不把正文整段回给前端列表
		out = append(out, it)
	}
	return out
}

// InstallSkillMarketItem 从策展目录安装（内嵌正文）
func (s *Service) InstallSkillMarketItem(id string, overwrite bool) (SkillMarketInstallResult, error) {
	if s.knowledge == nil {
		return SkillMarketInstallResult{}, fmt.Errorf("技能库未初始化")
	}
	id = strings.TrimSpace(id)
	var item *SkillMarketItem
	for _, it := range skillMarketCatalog() {
		if it.ID == id || it.Name == id {
			cp := it
			item = &cp
			break
		}
	}
	if item == nil {
		return SkillMarketInstallResult{}, wrapErr("[notfound]", "市场条目不存在: "+id)
	}
	if item.Body == "" && item.URL == "" {
		return SkillMarketInstallResult{}, wrapErr("[denied]", "该条目没有可安装内容")
	}
	if item.Body != "" {
		return s.installSkillBody(item.Name, item.Body, overwrite, "market:"+item.ID)
	}
	return s.InstallSkillFromURL(item.URL, item.SHA256, overwrite)
}

// InstallSkillFromURL 从 URL 下载技能包（.md / .zip）并安装；expectedSHA256 非空时强制校验。
func (s *Service) InstallSkillFromURL(rawURL, expectedSHA256 string, overwrite bool) (SkillMarketInstallResult, error) {
	if s.knowledge == nil {
		return SkillMarketInstallResult{}, fmt.Errorf("技能库未初始化")
	}
	rawURL = strings.TrimSpace(rawURL)
	expectedSHA256 = strings.ToLower(strings.TrimSpace(expectedSHA256))
	if rawURL == "" {
		return SkillMarketInstallResult{}, wrapErr("[denied]", "URL 不能为空")
	}
	if !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://127.0.0.1") && !strings.HasPrefix(rawURL, "http://localhost") {
		return SkillMarketInstallResult{}, wrapErr("[denied]", "仅允许 https://（本机调试可用 http://127.0.0.1）")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(rawURL)
	if err != nil {
		return SkillMarketInstallResult{}, wrapErr("[denied]", "下载失败: "+err.Error())
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return SkillMarketInstallResult{}, wrapErr("[denied]", fmt.Sprintf("下载失败：HTTP %d", resp.StatusCode))
	}
	// 上限 2 MiB，避免误下大文件
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20+1))
	if err != nil {
		return SkillMarketInstallResult{}, wrapErr("[denied]", "读取下载内容失败")
	}
	if len(body) > 2<<20 {
		return SkillMarketInstallResult{}, wrapErr("[denied]", "技能包超过 2 MiB 上限")
	}
	sum := sha256.Sum256(body)
	got := hex.EncodeToString(sum[:])
	if expectedSHA256 != "" && got != expectedSHA256 {
		return SkillMarketInstallResult{}, wrapErr("[denied]", "内容校验失败：SHA256 与期望不一致（期望 "+expectedSHA256+"，实际 "+got+"）")
	}
	if expectedSHA256 == "" {
		// 无期望哈希时仍安装，但在结果里带回实际哈希，方便人补进目录
		_ = got
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	nameHint := strings.TrimSuffix(baseNameFromURL(rawURL), ".md")
	if strings.Contains(ct, "zip") || strings.HasSuffix(strings.ToLower(rawURL), ".zip") {
		res, err := s.knowledge.ImportSkillsFromBytes(body, nameHint+".zip", overwrite)
		if err != nil {
			return SkillMarketInstallResult{}, err
		}
		name := firstOr(res.Imported, firstOr(res.Overwritten, nameHint))
		return SkillMarketInstallResult{
			Name:      name,
			Overwrote: len(res.Overwritten) > 0,
			Source:    rawURL,
			SHA256:    got,
			Bytes:     len(body),
		}, nil
	}
	text := string(body)
	name, normalized, nerr := normalizeImportedSkill(nameHint, text)
	if nerr != nil {
		return SkillMarketInstallResult{}, wrapErr("[denied]", nerr.Error())
	}
	res, err := s.installSkillBody(name, normalized, overwrite, rawURL+"#"+got)
	if err != nil {
		return SkillMarketInstallResult{}, err
	}
	// 对外回传下载内容哈希，方便人对照 URL 策展表
	res.SHA256 = got
	res.Bytes = len(body)
	return res, nil
}

func (s *Service) installSkillBody(name, body string, overwrite bool, source string) (SkillMarketInstallResult, error) {
	if s.knowledge.IsBuiltinSkill(name) {
		return SkillMarketInstallResult{}, wrapErr("[denied]", "与内置技能同名，不能覆盖: "+name)
	}
	exists := s.knowledge.UserSkillExists(name)
	if exists && !overwrite {
		return SkillMarketInstallResult{}, wrapErr("[denied]", "用户技能已存在，请勾选覆盖: "+name)
	}
	if err := s.knowledge.SaveUserSkill(name, body); err != nil {
		return SkillMarketInstallResult{}, err
	}
	sum := sha256.Sum256([]byte(body))
	return SkillMarketInstallResult{
		Name:      name,
		Overwrote: exists,
		Source:    source,
		SHA256:    hex.EncodeToString(sum[:]),
		Bytes:     len(body),
	}, nil
}

func baseNameFromURL(u string) string {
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

func firstOr(list []string, fallback string) string {
	if len(list) > 0 && strings.TrimSpace(list[0]) != "" {
		return list[0]
	}
	return fallback
}
