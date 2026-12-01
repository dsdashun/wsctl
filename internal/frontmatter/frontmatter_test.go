package frontmatter

import (
	"strings"
	"testing"
	"time"
)

func TestSplitAndBareDate(t *testing.T) {
	content := "---\ntitle: 测试文档\nupdated: 2026-12-02\nquoted_date: \"2026-12-02\"\ndue: null\nlist:\n  - a\n  - b\n---\n\n# 正文\n"
	doc, hasFM, err := Split(content)
	if err != nil {
		t.Fatalf("Split failed: %v", err)
	}
	if !hasFM {
		t.Fatal("expected frontmatter")
	}
	if title, ok := doc.String("title"); !ok || title != "测试文档" {
		t.Fatalf("unexpected title: %q %v", title, ok)
	}

	uNode, ok := doc.Node("updated")
	if !ok {
		t.Fatal("missing updated")
	}
	dt, isNull, kind := ParseBareDate(uNode, false)
	if kind != DateOK || isNull || dt.Format("2006-01-02") != "2026-12-02" {
		t.Fatalf("unexpected bare date parse: dt=%v isNull=%v kind=%v", dt, isNull, kind)
	}

	qNode, _ := doc.Node("quoted_date")
	if _, _, kind := ParseBareDate(qNode, false); kind != DateQuoted {
		t.Fatalf("expected DateQuoted, got %v", kind)
	}
	line, _ := doc.FieldPos("quoted_date")
	if line != 4 {
		t.Fatalf("expected line 4 for quoted_date, got %d", line)
	}

	dNode, _ := doc.Node("due")
	if _, isNull, kind := ParseBareDate(dNode, true); kind != DateOK || !isNull {
		t.Fatalf("expected null date ok, got isNull=%v kind=%v", isNull, kind)
	}

	list, exists, isList := doc.StringSlice("list")
	if !exists || !isList || len(list) != 2 || list[0] != "a" || list[1] != "b" {
		t.Fatalf("unexpected list: %v exists=%v isList=%v", list, exists, isList)
	}
	if !strings.Contains(doc.Body, "# 正文") {
		t.Fatalf("unexpected body: %q", doc.Body)
	}
}

func TestMarshalOrderedFrontmatter(t *testing.T) {
	dt := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	out, err := MarshalOrderedFrontmatter([]OrderedField{
		{Key: "id", Kind: FieldString, StrVal: "ISS-00001"},
		{Key: "created", Kind: FieldDate, DateVal: &dt},
		{Key: "due", Kind: FieldNullDate},
		{Key: "participants", Kind: FieldStringList, ListVal: []string{"alice", "bob"}},
	})
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	if strings.Contains(out, `"2026-12-02"`) || strings.Contains(out, `'2026-12-02'`) {
		t.Fatalf("date must not be quoted: %s", out)
	}
	doc, hasFM, err := Split(out + "\n# Body\n")
	if err != nil || !hasFM {
		t.Fatalf("roundtrip Split failed: hasFM=%v err=%v", hasFM, err)
	}
	cNode, _ := doc.Node("created")
	if _, _, kind := ParseBareDate(cNode, false); kind != DateOK {
		t.Fatalf("roundtrip bare date failed: kind=%v", kind)
	}
}
