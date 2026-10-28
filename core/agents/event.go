package agents

import (
	"encoding/json"
	"time"
)

type SessionID string
type AgentSessionID string

// Kind is the event kind streamed to clients; values match the agent_events table.
type Kind string

const (
	KindUser             Kind = "user"
	KindAgent            Kind = "agent"
	KindThought          Kind = "thought"
	KindTool             Kind = "tool"
	KindToolUpdate       Kind = "tool_update"
	KindPlan             Kind = "plan"
	KindPermission       Kind = "permission"
	KindPermissionAnswer Kind = "permission_answer"
	KindHold             Kind = "hold"
	KindHoldAnswer       Kind = "hold_answer"
	KindUsage            Kind = "usage"
	KindConfig           Kind = "config"
	KindInfo             Kind = "info"
	KindDivider          Kind = "divider"
	KindTurnEnd          Kind = "turn_end"
	KindUnknown          Kind = "unknown"
)

var allKinds = []Kind{KindUser, KindAgent, KindThought, KindTool, KindToolUpdate, KindPlan, KindPermission,
	KindPermissionAnswer, KindHold, KindHoldAnswer, KindUsage, KindConfig, KindInfo, KindDivider, KindTurnEnd, KindUnknown}

// Event is the envelope; Data holds the kind-specific struct.
type Event struct {
	Session SessionID       `json:"session"`
	Seq     int64           `json:"seq"`
	Kind    Kind            `json:"kind"`
	Time    time.Time       `json:"time"`
	Data    json.RawMessage `json:"data"`
}

type Attachment struct {
	Type     string `json:"type"`
	URI      string `json:"uri"`
	MIMEType string `json:"mimeType,omitempty"`
	Name     string `json:"name,omitempty"`
}

type UserData struct {
	Text        string       `json:"text"`
	Attachments []Attachment `json:"attachments,omitempty"`
	Continued   bool         `json:"continued,omitempty"` // continues the previous row's text
}

type AgentData struct {
	MessageID string `json:"messageId"`
	Text      string `json:"text"`
}

type ThoughtData struct {
	Text      string `json:"text"`
	Continued bool   `json:"continued,omitempty"` // continues the previous row's text
}

type Location struct {
	Path string `json:"path"`
	Line *int   `json:"line,omitempty"`
}

// ToolContent is a text, diff or terminal item, selected by Type.
type ToolContent struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Path     string `json:"path,omitempty"`
	OldText  string `json:"oldText,omitempty"`
	NewText  string `json:"newText,omitempty"`
	Output   string `json:"output,omitempty"`
	ExitCode *int   `json:"exitCode,omitempty"`
}

// ToolData serves both tool and tool_update events.
type ToolData struct {
	ToolCallID string        `json:"toolCallId"`
	Title      string        `json:"title,omitempty"`
	Kind       string        `json:"kind,omitempty"`
	Status     string        `json:"status,omitempty"`
	Locations  []Location    `json:"locations,omitempty"`
	Content    []ToolContent `json:"content,omitempty"`
	Truncated  bool          `json:"truncated,omitempty"`
}

type PlanEntry struct {
	Content  string `json:"content"`
	Priority string `json:"priority"`
	Status   string `json:"status"`
}

type PlanData struct {
	Entries []PlanEntry `json:"entries"`
}

type PermissionOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type PermissionData struct {
	Request    string             `json:"request"`
	ToolCallID string             `json:"toolCallId,omitempty"`
	Title      string             `json:"title,omitempty"`
	Options    []PermissionOption `json:"options"`
}

type PermissionAnswerData struct {
	Request string `json:"request"`
	Option  string `json:"option"`
	By      string `json:"by"`
	GrantID string `json:"grantId,omitempty"`
}

type HoldData struct {
	Hold       string   `json:"hold"`
	Categories []string `json:"categories"`
}

type HoldAnswerData struct {
	Hold     string `json:"hold"`
	Decision string `json:"decision"`
}

type Cost struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

type UsageData struct {
	Used int64 `json:"used"`
	Size int64 `json:"size"`
	Cost *Cost `json:"cost,omitempty"`
}

type ConfigValue struct {
	Value string `json:"value"`
	Name  string `json:"name"`
}

type ConfigOption struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Category     string        `json:"category,omitempty"`
	CurrentValue string        `json:"currentValue"`
	Values       []ConfigValue `json:"values"`
}

type ConfigData struct {
	Options []ConfigOption `json:"options"`
}

type Command struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Hint        string `json:"hint,omitempty"`
}

type InfoData struct {
	Title    string    `json:"title,omitempty"`
	Commands []Command `json:"commands,omitempty"`
}

type DividerData struct {
	Text      string `json:"text"`
	BeforeSeq int64  `json:"beforeSeq,omitempty"` // lowest surviving seq after pruning
}

type TurnEndData struct {
	StopReason string `json:"stopReason"`
	DurationMS int64  `json:"durationMs"`
}

type UnknownData struct {
	Type string `json:"type"`
}

// DataFor returns a pointer to the zero data struct for k (UnknownData for unrecognized kinds).
func DataFor(k Kind) any {
	switch k {
	case KindUser:
		return &UserData{}
	case KindAgent:
		return &AgentData{}
	case KindThought:
		return &ThoughtData{}
	case KindTool, KindToolUpdate:
		return &ToolData{}
	case KindPlan:
		return &PlanData{}
	case KindPermission:
		return &PermissionData{}
	case KindPermissionAnswer:
		return &PermissionAnswerData{}
	case KindHold:
		return &HoldData{}
	case KindHoldAnswer:
		return &HoldAnswerData{}
	case KindUsage:
		return &UsageData{}
	case KindConfig:
		return &ConfigData{}
	case KindInfo:
		return &InfoData{}
	case KindDivider:
		return &DividerData{}
	case KindTurnEnd:
		return &TurnEndData{}
	}
	return &UnknownData{}
}
