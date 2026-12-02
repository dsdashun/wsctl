package loader

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/dsdashun/wsctl/internal/config"
	"github.com/dsdashun/wsctl/internal/diag"
	"github.com/dsdashun/wsctl/internal/frontmatter"
	"github.com/dsdashun/wsctl/internal/model"
	"github.com/dsdashun/wsctl/internal/schema"
	"gopkg.in/yaml.v3"
)

func loadBlocks(cfg *config.Config, schemas *schema.Set, today time.Time, people []model.Person, col *diag.Collector) []model.Block {
	var blocks []model.Block
	personIDs := personIDSet(people)

	for _, blockID := range cfg.Portfolio.Blocks {
		rel := fmt.Sprintf("portfolio/%s/status.md", blockID)
		abs := filepath.Join(cfg.Root, filepath.FromSlash(rel))
		if _, err := os.Stat(abs); err != nil {
			col.Errorf("WS-SCHEMA-001", rel, 1, 1, "%s 文件不存在", rel)
			continue
		}
		doc, ok := readFM(abs, rel, col)
		if !ok {
			continue
		}
		schemas.Validate("block-status", doc, rel, col)

		blkVal, _ := doc.String("block")
		if cfg.HasBlock(blkVal) && blkVal != blockID {
			ln, cn := doc.FieldPos("block")
			col.Errorf("WS-SCHEMA-006", rel, ln, cn, "block 应为 %s，实际为 %q", blockID, blkVal)
		}
		owner, _ := doc.String("owner")
		if cfg.Modules.Team && owner != "" && !personIDs[owner] {
			ln, cn := doc.FieldPos("owner")
			col.Errorf("WS-SCHEMA-006", rel, ln, cn, "owner 不在人员清单中：%q", owner)
		}

		lifecycle, _ := doc.String("lifecycle")
		health, _ := doc.String("health")

		updated, _, updatedOK := parseDocDateValue(doc, "updated", false)
		review, _, reviewOK := parseDocDateValue(doc, "next_review", false)
		if updatedOK && reviewOK && review.Before(updated) {
			ln, cn := doc.FieldPos("next_review")
			col.Error("WS-DATE-004", rel, ln, cn, "next_review 早于 updated")
		}
		if reviewOK && review.Before(today) {
			ln, cn := doc.FieldPos("next_review")
			col.Warnf("WS-LIMIT-002", rel, ln, cn, "已过复核期 %s，需要确认或更新", formatDate(review))
		}

		milestones := parseMilestones(cfg, doc, rel, today, col)

		folder := filepath.Join(cfg.Root, "portfolio", blockID)
		if _, err := os.Stat(filepath.Join(folder, "README.md")); err != nil {
			r := fmt.Sprintf("portfolio/%s/README.md", blockID)
			col.Errorf("WS-SCHEMA-001", r, 1, 1, "%s 文件不存在", r)
		}
		if _, err := os.Stat(filepath.Join(folder, "overview.md")); err != nil {
			r := fmt.Sprintf("portfolio/%s/overview.md", blockID)
			col.Errorf("WS-SCHEMA-001", r, 1, 1, "%s 文件不存在", r)
		}

		name, _ := doc.String("name")
		stage, _ := doc.String("stage")
		focus, _ := doc.String("focus")
		changeNote, _ := doc.String("change_note")

		blocks = append(blocks, model.Block{
			Block:         blockID,
			Name:          name,
			Owner:         owner,
			Lifecycle:     lifecycle,
			Stage:         stage,
			Health:        health,
			Focus:         focus,
			Updated:       updated,
			HasUpdated:    updatedOK,
			NextReview:    review,
			HasNextReview: reviewOK,
			ChangeNote:    changeNote,
			Milestones:    milestones,
			Path:          rel,
			Page:          fmt.Sprintf("%s/INDEX.md", blockID),
			Body:          doc.Body,
		})
	}
	return blocks
}

func parseMilestones(cfg *config.Config, doc *frontmatter.Document, rel string, today time.Time, col *diag.Collector) []model.Milestone {
	msNode, ok := doc.Node("milestones")
	if !ok || msNode == nil {
		return nil
	}
	if msNode.Kind == yaml.ScalarNode && msNode.Tag == "!!null" {
		return nil
	}
	if msNode.Kind != yaml.SequenceNode {
		return nil
	}
	var out []model.Milestone
	for idx, item := range msNode.Content {
		i := idx + 1
		if item.Kind != yaml.MappingNode {
			continue
		}
		fields := map[string]*yaml.Node{}
		for j := 0; j+1 < len(item.Content); j += 2 {
			fields[item.Content[j].Value] = item.Content[j+1]
		}
		getStr := func(k string) string {
			n, exists := fields[k]
			if !exists || n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
				return ""
			}
			return n.Value
		}

		mName := getStr("name")
		doneWhen := getStr("done_when")
		st := getStr("status")
		dueNode := fields["due"]
		var due time.Time
		dueOK := false
		if dueNode != nil {
			if dt, _, kind := frontmatter.ParseBareDate(dueNode, false); kind == frontmatter.DateOK {
				due = dt
				dueOK = true
			}
		}
		if dueOK && due.Before(today) && !cfg.IsMilestoneClosed(st) {
			ln, cn := item.Line, item.Column
			if dueNode != nil && dueNode.Line > 0 {
				ln, cn = dueNode.Line, dueNode.Column
			}
			col.Warnf("WS-LIMIT-003", rel, ln, cn, "里程碑 %d 已过截止日期 %s，状态为 %s", i, formatDate(due), st)
		}
		out = append(out, model.Milestone{
			Name:     mName,
			Due:      due,
			HasDue:   dueOK,
			DoneWhen: doneWhen,
			Status:   st,
		})
	}
	return out
}
