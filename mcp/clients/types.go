package clients

// Link 单个 AI 客户端的接入状态
type Link struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Desc         string `json:"desc"`
	Config       string `json:"config"`
	Linked       bool   `json:"linked"`
	ConfigPath   string `json:"configPath"`
	Installed    bool   `json:"installed"`
	GuidanceOK   bool   `json:"guidanceOk"`
	GuidancePath string `json:"guidancePath"`
	// GuidanceMode 规则接入方式：file = 直接写入规则文件，copy = 复制文本由用户粘贴。
	GuidanceMode string `json:"guidanceMode"`
}

// InstallOpts 一键接入参数
type InstallOpts struct {
	TokenName string   `json:"tokenName"`
	Servers   []string `json:"servers"`
	CIDRs     []string `json:"cidrs"`
}
