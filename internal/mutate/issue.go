package mutate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/frontmatter"
	"github.com/dsdashun/wsctl/internal/loader"
	"github.com/dsdashun/wsctl/internal/model"
	"github.com/dsdashun/wsctl/internal/renderer"
)

type NewIssueOpts struct {
	Title        string
	Scope        string
	Owner        string
	Participants []string
	DoneWhen     string
	Priority     string
	Status       string
	Project      string
	WaitingOn    string
	DueRaw       string
	HasDue       bool
	NextCheckRaw string
	HasNextCheck bool
	Related      []string
	Bg           string
	Log          string
}

type LogIssueOpts struct {
	IssueID            string
	Message            string
	HasStatus          bool
	Status             string
	HasPriority        bool
	Priority           string
	HasScope           bool
	Scope              string
	HasOwner           bool
	Owner              string
	AddParticipants    []string
	RemoveParticipants []string
	HasProject         bool
	Project            string
	HasWaitingOn       bool
	WaitingOn          string
	HasDue             bool
	DueRaw             string
	HasNextCheck       bool
	NextCheckRaw       string
	HasDoneWhen        bool
	DoneWhen           string
	AddRelated         []string
}

type MutateResult struct {
	ID               string
	RelPath          string
	AssigneesSummary string
	StatusLabel      string
	NextCheckText    string
}

func isClearValue(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	return s == "" || s == "none" || s == "null" || s == "-"
}

func parseOptionalCLIDate(raw string, fieldName string) (bool, *time.Time, error) {
	if isClearValue(raw) {
		return true, nil, nil
	}
	t, err := time.Parse("2006-01-02", strings.TrimSpace(raw))
	if err != nil {
		return false, nil, fmt.Errorf("%s 日期格式应为 YYYY-MM-DD（或 none）：%q", fieldName, raw)
	}
	return true, &t, nil
}

func expandMemberArgs(items []string) []string {
	var out []string
	for _, item := range items {
		norm := strings.ReplaceAll(item, "，", ",")
		for _, part := range strings.Split(norm, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				out = append(out, trimmed)
			}
		}
	}
	return out
}

func resolveMember(cfg *config.Config, ws *model.Workspace, raw, roleName string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("%s 不能为空", roleName)
	}
	if cfg.Modules.Team {
		id, ok := renderer.ResolvePersonID(s, ws.People)
		if !ok {
			return "", fmt.Errorf("%s 不在人员清单中：%s", roleName, raw)
		}
		return id, nil
	}
	return s, nil
}

func validateRelatedPaths(root string, related []string) ([]string, error) {
	var cleaned []string
	seen := map[string]bool{}
	for _, raw := range related {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		resolved := filepath.Clean(filepath.Join(root, filepath.FromSlash(p)))
		relToRoot, err := filepath.Rel(root, resolved)
		if err != nil || relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) || filepath.IsAbs(relToRoot) {
			return nil, fmt.Errorf("related 跳出仓库边界：%s", p)
		}
		if _, err := os.Stat(resolved); err != nil {
			return nil, fmt.Errorf("related 指向的文件不存在：%s", p)
		}
		rSlash := filepath.ToSlash(relToRoot)
		if strings.HasPrefix(rSlash, "archive/") {
			return nil, fmt.Errorf("related 不得指向归档页：%s", p)
		}
		if !seen[rSlash] {
			seen[rSlash] = true
			cleaned = append(cleaned, rSlash)
		}
	}
	return cleaned, nil
}

func serializeIssueFrontmatter(it model.Issue) (string, error) {
	fields := []frontmatter.OrderedField{
		{Key: "id", Kind: frontmatter.FieldString, StrVal: it.ID},
		{Key: "title", Kind: frontmatter.FieldString, StrVal: it.Title},
		{Key: "issue_status", Kind: frontmatter.FieldString, StrVal: it.IssueStatus},
		{Key: "priority", Kind: frontmatter.FieldString, StrVal: it.Priority},
		{Key: "scope", Kind: frontmatter.FieldString, StrVal: it.Scope},
	}
	if it.Project != "" {
		fields = append(fields, frontmatter.OrderedField{Key: "project", Kind: frontmatter.FieldString, StrVal: it.Project})
	}
	fields = append(fields, frontmatter.OrderedField{Key: "owner", Kind: frontmatter.FieldString, StrVal: it.Owner})
	if len(it.Participants) > 0 {
		fields = append(fields, frontmatter.OrderedField{Key: "participants", Kind: frontmatter.FieldStringList, ListVal: it.Participants})
	}
	if it.WaitingOn != "" {
		fields = append(fields, frontmatter.OrderedField{Key: "waiting_on", Kind: frontmatter.FieldString, StrVal: it.WaitingOn})
	}
	c := it.Created
	u := it.Updated
	fields = append(fields,
		frontmatter.OrderedField{Key: "created", Kind: frontmatter.FieldDate, DateVal: &c},
		frontmatter.OrderedField{Key: "updated", Kind: frontmatter.FieldDate, DateVal: &u},
	)
	if it.Due != nil {
		fields = append(fields, frontmatter.OrderedField{Key: "due", Kind: frontmatter.FieldDate, DateVal: it.Due})
	} else {
		fields = append(fields, frontmatter.OrderedField{Key: "due", Kind: frontmatter.FieldNullDate})
	}
	if it.NextCheck != nil {
		fields = append(fields, frontmatter.OrderedField{Key: "next_check", Kind: frontmatter.FieldDate, DateVal: it.NextCheck})
	} else {
		fields = append(fields, frontmatter.OrderedField{Key: "next_check", Kind: frontmatter.FieldNullDate})
	}
	fields = append(fields, frontmatter.OrderedField{Key: "done_when", Kind: frontmatter.FieldString, StrVal: it.DoneWhen})
	if len(it.Related) > 0 {
		fields = append(fields, frontmatter.OrderedField{Key: "related", Kind: frontmatter.FieldStringList, ListVal: it.Related})
	}
	return frontmatter.MarshalOrderedFrontmatter(fields)
}

func preWriteSelfCheck(rel, content string, it model.Issue) error {
	doc, hasFM, err := frontmatter.Split(content)
	if err != nil || !hasFM {
		return fmt.Errorf("内部校验失败（frontmatter）：%v", err)
	}
	for _, dateKey := range []string{"created", "updated", "due", "next_check"} {
		n, ok := doc.Node(dateKey)
		if !ok {
			return fmt.Errorf("内部校验失败：缺少日期字段 %s", dateKey)
		}
		allowNull := dateKey == "due" || dateKey == "next_check"
		if _, _, kind := frontmatter.ParseBareDate(n, allowNull); kind != frontmatter.DateOK {
			return fmt.Errorf("内部校验失败：日期字段 %s 非裸 ISO 格式", dateKey)
		}
	}
	col := diag.NewCollector()
	logs := loader.ParseIssueLogs(doc.Body, rel, doc.BodyStartLine, col)
	if col.HasErrors() {
		return fmt.Errorf("内部校验失败：%v", col.Errors())
	}
	if len(logs) > 0 && logs[0].Date.After(it.Updated) {
		return fmt.Errorf("内部校验失败：日志最新日期晚于 updated")
	}
	return nil
}

func formatAssigneesText(ws *model.Workspace, owner string, parts []string) string {
	nameMap := map[string]string{}
	for _, p := range ws.People {
		nameMap[p.ID] = p.Name
	}
	lbl := func(id string) string {
		if n := nameMap[id]; n != "" {
			return n
		}
		return id
	}
	if len(parts) == 0 {
		return lbl(owner)
	}
	pNames := make([]string, 0, len(parts))
	for _, pid := range parts {
		pNames = append(pNames, lbl(pid))
	}
	return fmt.Sprintf("%s（+%s）", lbl(owner), strings.Join(pNames, "，"))
}

func IssueNew(cfg *config.Config, ws *model.Workspace, today time.Time, opts NewIssueOpts) (*MutateResult, error) {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return nil, fmt.Errorf("title 不能为空")
	}
	doneWhen := strings.TrimSpace(opts.DoneWhen)
	if doneWhen == "" {
		return nil, fmt.Errorf("done-when 不能为空")
	}
	if !cfg.ValidScopes()[opts.Scope] {
		return nil, fmt.Errorf("未知 scope：%s", opts.Scope)
	}
	prio := opts.Priority
	if prio == "" {
		prio = "P1"
	}
	if _, ok := model.IssuePriorityRank[prio]; !ok {
		return nil, fmt.Errorf("未知 priority：%s", prio)
	}
	st := opts.Status
	if st == "" {
		st = "open"
	}
	if _, ok := model.IssueStatusLabels[st]; !ok {
		return nil, fmt.Errorf("未知 status：%s", st)
	}

	ownerID, err := resolveMember(cfg, ws, opts.Owner, "owner")
	if err != nil {
		return nil, err
	}
	var partIDs []string
	seenPart := map[string]bool{}
	for _, rawP := range expandMemberArgs(opts.Participants) {
		pid, err := resolveMember(cfg, ws, rawP, "participants")
		if err != nil {
			return nil, err
		}
		if pid == ownerID || seenPart[pid] {
			continue
		}
		seenPart[pid] = true
		partIDs = append(partIDs, pid)
	}

	if opts.Project != "" && cfg.Modules.Projects && !ws.ValidProjects[opts.Project] {
		return nil, fmt.Errorf("project 不存在：%s", opts.Project)
	}

	var duePtr *time.Time
	if opts.HasDue {
		_, d, err := parseOptionalCLIDate(opts.DueRaw, "due")
		if err != nil {
			return nil, err
		}
		duePtr = d
	}

	var ncPtr *time.Time
	if opts.HasNextCheck {
		_, nc, err := parseOptionalCLIDate(opts.NextCheckRaw, "next_check")
		if err != nil {
			return nil, err
		}
		ncPtr = nc
	} else if !model.IssueClosed[st] {
		d := today.AddDate(0, 0, 7)
		ncPtr = &d
	}
	if !model.IssueClosed[st] && ncPtr == nil {
		return nil, fmt.Errorf("活跃事项的 next_check 不能为空")
	}

	related, err := validateRelatedPaths(cfg.Root, opts.Related)
	if err != nil {
		return nil, err
	}

	iid, err := NextIssueID(cfg.Root)
	if err != nil {
		return nil, err
	}
	rel := "issues/" + iid + ".md"
	abs := filepath.Join(cfg.Root, "issues", iid+".md")

	bg := strings.TrimSpace(opts.Bg)
	if bg == "" {
		bg = "待补充背景与约束。"
	}
	logMsg := strings.TrimSpace(opts.Log)
	if logMsg == "" {
		logMsg = "创建事项，开始跟踪。"
	}

	it := model.Issue{
		ID:           iid,
		Title:        title,
		IssueStatus:  st,
		Priority:     prio,
		Scope:        opts.Scope,
		Project:      strings.TrimSpace(opts.Project),
		Owner:        ownerID,
		Participants: partIDs,
		WaitingOn:    strings.TrimSpace(opts.WaitingOn),
		Created:      today,
		Updated:      today,
		Due:          duePtr,
		NextCheck:    ncPtr,
		DoneWhen:     doneWhen,
		Related:      related,
	}

	fm, err := serializeIssueFrontmatter(it)
	if err != nil {
		return nil, err
	}
	content := fm +
		fmt.Sprintf("\n# %s %s\n\n", iid, title) +
		fmt.Sprintf("## 背景与目标\n\n%s\n\n", bg) +
		fmt.Sprintf("## 进展日志\n\n### %s\n\n- %s\n", today.Format("2006-01-02"), logMsg)

	if err := preWriteSelfCheck(rel, content, it); err != nil {
		return nil, err
	}
	if err := atomicWriteFile(abs, []byte(content)); err != nil {
		return nil, err
	}

	ncText := "无"
	if ncPtr != nil {
		ncText = ncPtr.Format("2006-01-02")
	}
	return &MutateResult{
		ID:               iid,
		RelPath:          rel,
		AssigneesSummary: formatAssigneesText(ws, ownerID, partIDs),
		StatusLabel:      model.IssueStatusLabels[st],
		NextCheckText:    ncText,
	}, nil
}

func IssueLog(cfg *config.Config, ws *model.Workspace, today time.Time, opts LogIssueOpts) (*MutateResult, error) {
	iid, ok := NormalizeIssueID(opts.IssueID)
	if !ok {
		return nil, fmt.Errorf("无效事项编号：%s", opts.IssueID)
	}
	msg := strings.TrimSpace(opts.Message)
	if msg == "" {
		return nil, fmt.Errorf("进展日志内容不能为空")
	}
	var existing *model.Issue
	for i := range ws.Issues {
		if ws.Issues[i].ID == iid {
			existing = &ws.Issues[i]
			break
		}
	}
	if existing == nil {
		return nil, fmt.Errorf("事项不存在：issues/%s.md", iid)
	}

	it := *existing
	it.Participants = append([]string(nil), existing.Participants...)
	it.Related = append([]string(nil), existing.Related...)
	if existing.Due != nil {
		d := *existing.Due
		it.Due = &d
	}
	if existing.NextCheck != nil {
		d := *existing.NextCheck
		it.NextCheck = &d
	}

	oldStatus := it.IssueStatus
	newStatus := oldStatus
	if opts.HasStatus {
		if _, ok := model.IssueStatusLabels[opts.Status]; !ok {
			return nil, fmt.Errorf("未知 status：%s", opts.Status)
		}
		newStatus = opts.Status
	}

	if opts.HasOwner {
		ownerID, err := resolveMember(cfg, ws, opts.Owner, "owner")
		if err != nil {
			return nil, err
		}
		it.Owner = ownerID
		var filtered []string
		for _, p := range it.Participants {
			if p != ownerID {
				filtered = append(filtered, p)
			}
		}
		it.Participants = filtered
	}

	for _, rawP := range expandMemberArgs(opts.AddParticipants) {
		pid, err := resolveMember(cfg, ws, rawP, "add-participants")
		if err != nil {
			return nil, err
		}
		if pid == it.Owner {
			continue
		}
		exists := false
		for _, ep := range it.Participants {
			if ep == pid {
				exists = true
				break
			}
		}
		if !exists {
			it.Participants = append(it.Participants, pid)
		}
	}

	for _, rawP := range expandMemberArgs(opts.RemoveParticipants) {
		pid, err := resolveMember(cfg, ws, rawP, "remove-participants")
		if err != nil {
			return nil, err
		}
		var filtered []string
		for _, ep := range it.Participants {
			if ep != pid {
				filtered = append(filtered, ep)
			}
		}
		it.Participants = filtered
	}

	if opts.HasPriority {
		if _, ok := model.IssuePriorityRank[opts.Priority]; !ok {
			return nil, fmt.Errorf("未知 priority：%s", opts.Priority)
		}
		it.Priority = opts.Priority
	}
	if opts.HasScope {
		if !cfg.ValidScopes()[opts.Scope] {
			return nil, fmt.Errorf("未知 scope：%s", opts.Scope)
		}
		it.Scope = opts.Scope
	}
	if opts.HasProject {
		if isClearValue(opts.Project) {
			it.Project = ""
		} else if cfg.Modules.Projects && !ws.ValidProjects[opts.Project] {
			return nil, fmt.Errorf("project 不存在：%s", opts.Project)
		} else {
			it.Project = strings.TrimSpace(opts.Project)
		}
	}
	if opts.HasWaitingOn {
		if isClearValue(opts.WaitingOn) {
			it.WaitingOn = ""
		} else {
			it.WaitingOn = strings.TrimSpace(opts.WaitingOn)
		}
	}
	if opts.HasDoneWhen {
		dw := strings.TrimSpace(opts.DoneWhen)
		if dw == "" {
			return nil, fmt.Errorf("done-when 不能为空")
		}
		it.DoneWhen = dw
	}

	if opts.HasDue {
		_, d, err := parseOptionalCLIDate(opts.DueRaw, "due")
		if err != nil {
			return nil, err
		}
		it.Due = d
	}

	if opts.HasNextCheck {
		_, nc, err := parseOptionalCLIDate(opts.NextCheckRaw, "next_check")
		if err != nil {
			return nil, err
		}
		it.NextCheck = nc
	} else if model.IssueClosed[newStatus] {
		it.NextCheck = nil
	} else if it.NextCheck == nil {
		d := today.AddDate(0, 0, 7)
		it.NextCheck = &d
	}

	if !model.IssueClosed[newStatus] && it.NextCheck == nil {
		return nil, fmt.Errorf("活跃事项的 next_check 不能为空")
	}

	if len(opts.AddRelated) > 0 {
		added, err := validateRelatedPaths(cfg.Root, opts.AddRelated)
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, r := range it.Related {
			seen[r] = true
		}
		for _, r := range added {
			if !seen[r] {
				seen[r] = true
				it.Related = append(it.Related, r)
			}
		}
	}

	it.IssueStatus = newStatus
	if model.IssueClosed[newStatus] && !opts.HasWaitingOn {
		it.WaitingOn = ""
	}
	if today.After(it.Updated) || !it.HasUpdated {
		it.Updated = today
	} else {
		// Ensure updated >= today when logging for today
		it.Updated = today
	}

	entry := msg
	if opts.HasStatus && opts.Status != oldStatus {
		oldLbl := model.IssueStatusLabels[oldStatus]
		if oldLbl == "" {
			oldLbl = oldStatus
		}
		entry = fmt.Sprintf("[状态：%s → %s] %s", oldLbl, model.IssueStatusLabels[newStatus], msg)
	}

	newBody := PrependIssueLog(it.Body, today, entry)
	fm, err := serializeIssueFrontmatter(it)
	if err != nil {
		return nil, err
	}
	content := fm + newBody
	if err := preWriteSelfCheck(it.Path, content, it); err != nil {
		return nil, err
	}
	if err := atomicWriteFile(it.AbsPath, []byte(content)); err != nil {
		return nil, err
	}

	ncText := "无"
	if it.NextCheck != nil {
		ncText = it.NextCheck.Format("2006-01-02")
	}
	return &MutateResult{
		ID:               it.ID,
		RelPath:          it.Path,
		AssigneesSummary: formatAssigneesText(ws, it.Owner, it.Participants),
		StatusLabel:      model.IssueStatusLabels[newStatus],
		NextCheckText:    ncText,
	}, nil
}
