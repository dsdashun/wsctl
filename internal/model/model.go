package model

import "time"

var (
	DocStatusLabels = map[string]string{
		"active": "有效",
		"draft":  "草稿",
	}
	ArchiveStatusLabels = map[string]string{
		"superseded": "被取代",
		"archived":   "已归档",
	}
	LifecycleLabels = map[string]string{
		"active":  "进行中",
		"paused":  "暂停",
		"retired": "退休",
		"draft":   "筹备",
	}
	DecisionStatusLabels = map[string]string{
		"proposed":   "提议",
		"accepted":   "接受",
		"superseded": "被取代",
		"rejected":   "否决",
	}
	IssueStatusLabels = map[string]string{
		"open":        "待开始",
		"in_progress": "推进中",
		"waiting":     "等待反馈",
		"blocked":     "阻塞",
		"done":        "已完成",
		"dropped":     "已放弃",
	}
	IssueClosed = map[string]bool{
		"done":    true,
		"dropped": true,
	}
	IssuePriorityRank = map[string]int{
		"P0": 0,
		"P1": 1,
		"P2": 2,
	}
	PeopleStatusOrder  = []string{"active", "transitioning", "inactive"}
	PeopleStatusLabels = map[string]string{
		"active":        "在职",
		"transitioning": "交接中",
		"inactive":      "已离开",
	}
)

type Person struct {
	ID           string
	Name         string
	Role         string
	Also         []string
	Scope        string
	Blocks       []string
	FormerBlocks []string
	Tags         []string
	Duties       []string
	Status       string
	Updated      time.Time
	HasUpdated   bool
	Note         string
	Profile      string
	Path         string
}

type Milestone struct {
	Name     string
	Due      time.Time
	HasDue   bool
	DoneWhen string
	Status   string
}

type Block struct {
	Block         string
	Name          string
	Owner         string
	Lifecycle     string
	Stage         string
	Health        string
	Focus         string
	Updated       time.Time
	HasUpdated    bool
	NextReview    time.Time
	HasNextReview bool
	ChangeNote    string
	Milestones    []Milestone
	Path          string
	Page          string
	Body          string
}

type DocPage struct {
	Path          string
	Rel           string
	Block         string
	Kind          string
	Title         string
	Summary       string
	DocStatus     string
	Updated       time.Time
	HasUpdated    bool
	NextReview    time.Time
	HasNextReview bool
	ChangeNote    string
	Name          string
	Body          string

	// Project fields when Kind == "客户项目"
	Project       string
	Direction     string
	Type          string
	ProjectStatus string
	Owners        []string
	Due           *time.Time
	DueNote       string
}

type Decision struct {
	ID             string
	Title          string
	Summary        string
	DecisionStatus string
	Date           time.Time
	HasDate        bool
	Scope          string
	Supersedes     []string
	SupersededBy   string
	Path           string
	AbsPath        string
}

type ArchivePage struct {
	Path         string
	Dir          string
	Title        string
	DocStatus    string
	ArchivedOn   time.Time
	HasArchived  bool
	Reason       string
	SupersededBy string
}

type Reference struct {
	Path         string
	Scope        string
	Title        string
	Summary      string
	SourceType   string
	SourceDate   time.Time
	HasSource    bool
	SourceOrigin string
	CapturedOn   time.Time
	HasCaptured  bool
	Project      string
}

type Diagram struct {
	Path    string
	Block   string
	Name    string
	Ext     string
	Desc    string
	Updated string
	SizeKB  int64
}

type IssueLogEntry struct {
	Date    time.Time
	Bullets []string
}

type Issue struct {
	ID           string
	Title        string
	IssueStatus  string
	Priority     string
	Scope        string
	Project      string
	Owner        string
	Participants []string
	WaitingOn    string
	Created      time.Time
	HasCreated   bool
	Updated      time.Time
	HasUpdated   bool
	Due          *time.Time
	NextCheck    *time.Time
	DoneWhen     string
	Related      []string
	Path         string
	AbsPath      string
	Body         string
	Logs         []IssueLogEntry
}

type SummaryCounts struct {
	Layers       map[string]int `json:"layers,omitempty"`
	PlansActive  int            `json:"plans_active,omitempty"`
	People       int            `json:"people"`
	Blocks       int            `json:"blocks"`
	Milestones   int            `json:"milestones"`
	Projects     int            `json:"projects"`
	Decisions    int            `json:"decisions"`
	IssuesActive int            `json:"issues_active"`
	IssuesTotal  int            `json:"issues_total"`
	Diagrams     int            `json:"diagrams"`
	References   int            `json:"references"`
	Archive      int            `json:"archive"`
	Errors       int            `json:"errors"`
	Warnings     int            `json:"warnings"`
}

type Workspace struct {
	LayerDocs     []LayerDoc
	Drifts        []DriftNotice
	Today         time.Time
	People        []Person
	Blocks        []Block
	GovPages      []DocPage
	DocPages      []DocPage
	Decisions     []Decision
	Archive       []ArchivePage
	References    []Reference
	Diagrams      []Diagram
	Issues        []Issue
	ValidProjects map[string]bool
	AllMarkdown   []string
	UpdatedMap    map[string]time.Time
	Summary       SummaryCounts
}
