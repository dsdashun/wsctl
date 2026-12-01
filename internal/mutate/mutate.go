package mutate

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	digitsOnlyRe = regexp.MustCompile(`^\d{1,5}$`)
	issShortRe   = regexp.MustCompile(`^ISS-(\d{1,5})$`)
	issFileRe    = regexp.MustCompile(`^ISS-(\d{5})\.md$`)
)

func NormalizeIssueID(raw string) (string, bool) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if digitsOnlyRe.MatchString(s) {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			return "", false
		}
		return fmt.Sprintf("ISS-%05d", n), true
	}
	if m := issShortRe.FindStringSubmatch(s); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil || n <= 0 {
			return "", false
		}
		return fmt.Sprintf("ISS-%05d", n), true
	}
	return "", false
}

func NextIssueID(root string) (string, error) {
	folder := filepath.Join(root, "issues")
	maxNum := 0
	entries, err := os.ReadDir(folder)
	if err == nil {
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			if m := issFileRe.FindStringSubmatch(ent.Name()); m != nil {
				if n, err := strconv.Atoi(m[1]); err == nil && n > maxNum {
					maxNum = n
				}
			}
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	return fmt.Sprintf("ISS-%05d", maxNum+1), nil
}

func PrependIssueLog(body string, logDate time.Time, entry string) string {
	norm := strings.ReplaceAll(body, "\r\n", "\n")
	dateHdr := "### " + logDate.Format("2006-01-02")
	bullet := "- " + strings.TrimSpace(entry)

	lines := strings.Split(norm, "\n")
	headingIdx := -1
	for idx, ln := range lines {
		if strings.TrimRight(ln, " \t") == "## 进展日志" {
			headingIdx = idx
			break
		}
	}
	if headingIdx < 0 {
		trimmed := strings.TrimRight(norm, "\n \t")
		return trimmed + "\n\n## 进展日志\n\n" + dateHdr + "\n\n" + bullet + "\n"
	}

	nextH2Idx := len(lines)
	for idx := headingIdx + 1; idx < len(lines); idx++ {
		if strings.HasPrefix(lines[idx], "## ") {
			nextH2Idx = idx
			break
		}
	}

	before := strings.Join(lines[:headingIdx+1], "\n")
	logSec := strings.Join(lines[headingIdx+1:nextH2Idx], "\n")
	rest := ""
	if nextH2Idx < len(lines) {
		rest = strings.Join(lines[nextH2Idx:], "\n")
	}

	secStripped := strings.TrimLeft(logSec, "\n")
	var newSec string
	if strings.HasPrefix(secStripped, dateHdr+"\n") || secStripped == dateHdr {
		secLines := strings.Split(secStripped, "\n")
		outLines := []string{secLines[0], "", bullet}
		tail := secLines[1:]
		for len(tail) > 0 && strings.TrimSpace(tail[0]) == "" {
			tail = tail[1:]
		}
		outLines = append(outLines, tail...)
		newSec = "\n\n" + strings.TrimRight(strings.Join(outLines, "\n"), "\n \t") + "\n"
	} else if strings.TrimSpace(secStripped) != "" {
		newSec = fmt.Sprintf("\n\n%s\n\n%s\n\n%s\n", dateHdr, bullet, strings.TrimSpace(secStripped))
	} else {
		newSec = fmt.Sprintf("\n\n%s\n\n%s\n", dateHdr, bullet)
	}

	if rest != "" {
		return before + newSec + "\n" + strings.TrimLeft(rest, "\n")
	}
	return before + newSec
}

func atomicWriteFile(targetPath string, content []byte) error {
	if fi, err := os.Stat(targetPath); err == nil {
		// Reject writing if file lacks owner write bit (e.g. chmod 0444)
		if fi.Mode().Perm()&0o200 == 0 {
			return fmt.Errorf("目标文件只读，拒绝覆写：%s", targetPath)
		}
	}
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".wsctl-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(content); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, targetPath); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
