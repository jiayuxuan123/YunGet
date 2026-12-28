package collection

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type OrganizeMode string

const (
	OrganizeKeepOriginal OrganizeMode = "keep_original"
	OrganizeByType       OrganizeMode = "by_type"
	OrganizeByDate       OrganizeMode = "by_date"
	OrganizeBySource     OrganizeMode = "by_source"
)

type OrganizeRule struct {
	Mode            OrganizeMode `json:"mode"`
	Prefix          string       `json:"prefix,omitempty"`
	Suffix          string       `json:"suffix,omitempty"`
	NumberingPrefix bool         `json:"numberingPrefix,omitempty"`
}

type OrganizeMove struct {
	ItemID   string `json:"itemId"`
	FromPath string `json:"fromPath"`
	ToPath   string `json:"toPath"`
	Conflict string `json:"conflict,omitempty"`
}

type OrganizePreview struct {
	Moves     []OrganizeMove `json:"moves"`
	Conflicts []string       `json:"conflicts"`
}

type OrganizeUndoJournal struct {
	CreatedAt int64          `json:"createdAt"`
	Completed []OrganizeMove `json:"completed"`
}

// PlanOrganize computes a preview of target paths & checks for collisions BEFORE moving any file.
func PlanOrganize(targetRoot string, items []CollectionItem, rule OrganizeRule) *OrganizePreview {
	preview := &OrganizePreview{}
	seenDest := map[string]string{}
	dateFolder := time.Now().Format("2006-01")

	for idx, it := range items {
		if it.LocalPath == "" {
			continue
		}
		if _, err := os.Stat(it.LocalPath); err != nil {
			continue
		}
		subDir := ""
		switch rule.Mode {
		case OrganizeByType:
			subDir = categoryFolder(it.FileName)
		case OrganizeByDate:
			subDir = dateFolder
		case OrganizeBySource:
			subDir = sanitizeDirName(it.ProviderID)
			if subDir == "" {
				subDir = "直链"
			}
		default:
			subDir = it.RelativeDir
		}

		ext := filepath.Ext(it.FileName)
		stem := strings.TrimSuffix(it.FileName, ext)
		name := stem
		if rule.Prefix != "" {
			name = rule.Prefix + name
		}
		if rule.NumberingPrefix {
			name = fmt.Sprintf("%02d_%s", idx+1, name)
		}
		if rule.Suffix != "" {
			name = name + rule.Suffix
		}
		finalName := name + ext
		dst := filepath.Clean(filepath.Join(targetRoot, subDir, finalName))
		src := filepath.Clean(it.LocalPath)
		if strings.EqualFold(src, dst) {
			continue
		}
		move := OrganizeMove{ItemID: it.ID, FromPath: src, ToPath: dst}
		lowDst := strings.ToLower(dst)
		if prevID, dup := seenDest[lowDst]; dup {
			move.Conflict = fmt.Sprintf("与 %s 目标路径冲突", prevID)
			preview.Conflicts = append(preview.Conflicts, fmt.Sprintf("%s -> %s: %s", src, dst, move.Conflict))
		} else if _, err := os.Stat(dst); err == nil {
			move.Conflict = "目标路径已存在同名文件"
			preview.Conflicts = append(preview.Conflicts, fmt.Sprintf("%s -> %s: %s", src, dst, move.Conflict))
		} else {
			seenDest[lowDst] = it.ID
		}
		preview.Moves = append(preview.Moves, move)
	}
	return preview
}

// ExecuteOrganize executes a conflict-free OrganizePreview and returns an undo journal.
func ExecuteOrganize(preview *OrganizePreview) (*OrganizeUndoJournal, error) {
	if preview == nil {
		return nil, errors.New("organize: nil preview")
	}
	if len(preview.Conflicts) > 0 {
		return nil, fmt.Errorf("organize: cannot execute with %d unresolved conflicts", len(preview.Conflicts))
	}
	journal := &OrganizeUndoJournal{CreatedAt: time.Now().Unix()}
	for _, m := range preview.Moves {
		if err := os.MkdirAll(filepath.Dir(m.ToPath), 0o755); err != nil {
			_ = UndoOrganize(journal)
			return nil, err
		}
		if err := os.Rename(m.FromPath, m.ToPath); err != nil {
			_ = UndoOrganize(journal)
			return nil, err
		}
		journal.Completed = append(journal.Completed, m)
	}
	return journal, nil
}

// UndoOrganize safely reverses all moves recorded in journal in reverse order.
func UndoOrganize(journal *OrganizeUndoJournal) error {
	if journal == nil {
		return nil
	}
	var firstErr error
	for i := len(journal.Completed) - 1; i >= 0; i-- {
		m := journal.Completed[i]
		_ = os.MkdirAll(filepath.Dir(m.FromPath), 0o755)
		if err := os.Rename(m.ToPath, m.FromPath); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func categoryFolder(fileName string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(fileName)), ".")
	switch ext {
	case "mp4", "mkv", "mov", "avi", "webm", "flv":
		return "视频"
	case "mp3", "flac", "wav", "aac", "m4a", "ogg":
		return "音频"
	case "zip", "rar", "7z", "tar", "gz", "xz", "zst":
		return "压缩包"
	case "pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "md", "epub":
		return "文档"
	case "apk", "exe", "msi", "dmg", "deb", "rpm":
		return "安装包"
	case "jpg", "jpeg", "png", "webp", "gif", "heic":
		return "图片"
	default:
		return "其他"
	}
}

func sanitizeDirName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "..", "")
	s = strings.ReplaceAll(s, "/", "_")
	s = strings.ReplaceAll(s, "\\", "_")
	return s
}
