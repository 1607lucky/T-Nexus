package builtinai

// Session 内置对话会话
type Session struct {
	ID               string    `json:"id"`
	Title            string    `json:"title"`
	CreatedAt        string    `json:"createdAt"`
	UpdatedAt        string    `json:"updatedAt"`
	Messages         []ChatMsg `json:"messages"`
	Running          bool      `json:"running"`
	Pinned           bool      `json:"pinned,omitempty"`
	Truncated        bool      `json:"truncated,omitempty"`
	LastError        string    `json:"lastError,omitempty"`
	Preview          string    `json:"preview,omitempty"`
	MsgCount         int       `json:"msgCount,omitempty"`
	PromptTokens     int       `json:"promptTokens,omitempty"`
	CompletionTokens int       `json:"completionTokens,omitempty"`
	TotalTokens      int       `json:"totalTokens,omitempty"`
}

// ChatMsg 会话消息（给前端）
type ChatMsg struct {
	ID            string `json:"id"`
	Role          string `json:"role"`
	Content       string `json:"content"`
	Reasoning     string `json:"reasoning,omitempty"`
	Tool          string `json:"tool,omitempty"`
	ToolCallID    string `json:"toolCallId,omitempty"`
	ToolArgs      string `json:"toolArgs,omitempty"`
	ApprovalID    string `json:"approvalId,omitempty"`
	Interrupted   bool   `json:"interrupted,omitempty"`
	ToolCallsJSON string `json:"toolCallsJson,omitempty"`
	At            string `json:"at"`
}

// ChatEvent 流式事件
type ChatEvent struct {
	SessionID  string `json:"sessionId"`
	Type       string `json:"type"`
	Content    string `json:"content,omitempty"`
	Reasoning  string `json:"reasoning,omitempty"`
	Tool       string `json:"tool,omitempty"`
	ToolArgs   string `json:"toolArgs,omitempty"`
	ToolCallID string `json:"toolCallId,omitempty"`
	ApprovalID string `json:"approvalId,omitempty"`
	MessageID  string `json:"messageId,omitempty"`
	Error      string `json:"error,omitempty"`
	Gen        uint64 `json:"gen,omitempty"`
}

const (
	MaxSessions = 40
	MaxMsgs     = 200
	SessionsEnc = "builtin_ai_sessions.enc"
	SessionsLeg = "builtin_ai_sessions.json"
	UsageKey    = "builtin-ai"
)
