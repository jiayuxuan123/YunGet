package collection

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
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
	ItemID       string `json:"itemId"`
	FromPath     string `json:"fromPath"`
	ToPath       string `json:"toPath"`
	SHA256       string `json:"sha256,omitempty"`
	Overwrite    bool   `json:"overwrite,omitempty"`
	Irreversible bool   `json:"irreversible,omitempty"`
	RiskNote     string `json:"riskNote,omitempty"`
	Conflict     string `json:"conflict,omitempty"`
}

type OrganizePreview struct {
	TargetRoot      string         `json:"targetRoot,omitempty"`
	AuthorizedRoots []string       `json:"authorizedRoots,omitempty"`
	Moves           []OrganizeMove `json:"moves"`
	Conflicts       []string       `json:"conflicts"`
}

type OrganizeUndoJournal struct {
	CreatedAt int64          `json:"createdAt"`
	Completed []OrganizeMove `json:"completed"`
}

func isWithinDirectory(root, candidate string) bool {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(candidate) == "" {
		return false
	}
	absRoot, err1 := filepath.Abs(filepath.Clean(root))
	absCand, err2 := filepath.Abs(filepath.Clean(candidate))
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, absCand)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func isWithinAnyDirectory(roots []string, candidate string) bool {
	for _, r := range roots {
		if isWithinDirectory(r, candidate) {
			return true
		}
	}
	return false
}

// PlanOrganize computes a preview of target paths & checks for collisions and directory boundaries BEFORE moving any file.
func PlanOrganize(targetRoot string, items []CollectionItem, rule OrganizeRule) *OrganizePreview {
	return PlanOrganizeAuthorized(targetRoot, nil, items, rule)
}

// PlanOrganizeAuthorized computes an organize preview enforcing that every destination stays strictly
// inside targetRoot and every source file stays inside authorizedRoots (when provided).
func PlanOrganizeAuthorized(targetRoot string, authorizedRoots []string, items []CollectionItem, rule OrganizeRule) *OrganizePreview {
	cleanRoot := filepath.Clean(strings.TrimSpace(targetRoot))
	if cleanRoot == "." {
		cleanRoot = ""
	}
	roots := make([]string, 0, len(authorizedRoots)+1)
	if cleanRoot != "" {
		roots = append(roots, cleanRoot)
	}
	for _, r := range authorizedRoots {
		if t := strings.TrimSpace(r); t != "" {
			roots = append(roots, filepath.Clean(t))
		}
	}
	preview := &OrganizePreview{TargetRoot: cleanRoot, AuthorizedRoots: roots}
	if cleanRoot == "" {
		preview.Conflicts = append(preview.Conflicts, "未设置有效的整理目标目录")
		return preview
	}
	seenDest := map[string]string{}
	dateFolder := time.Now().Format("2006-01")

	for idx, it := range items {
		if it.LocalPath == "" {
			continue
		}
		src := filepath.Clean(it.LocalPath)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		if len(authorizedRoots) > 0 && !isWithinAnyDirectory(roots, src) {
			preview.Conflicts = append(preview.Conflicts, fmt.Sprintf("%s: 源文件不在已授权目录内，已拒绝移动", src))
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
			subDir = sanitizeManifestRelDir(it.RelativeDir)
		}

		safeBase := sanitizeManifestFileName(it.FileName)
		if safeBase == "" {
			safeBase = filepath.Base(src)
		}
		ext := filepath.Ext(safeBase)
		stem := strings.TrimSuffix(safeBase, ext)
		name := stem
		if rule.Prefix != "" {
			name = sanitizeDirName(rule.Prefix) + name
		}
		if rule.NumberingPrefix {
			name = fmt.Sprintf("%02d_%s", idx+1, name)
		}
		if rule.Suffix != "" {
			name = name + sanitizeDirName(rule.Suffix)
		}
		finalName := sanitizeManifestFileName(name + ext)
		dst := filepath.Clean(filepath.Join(cleanRoot, subDir, finalName))
		if !isWithinDirectory(cleanRoot, dst) {
			preview.Conflicts = append(preview.Conflicts, fmt.Sprintf("%s -> %s: 目标路径越界，已拒绝", src, dst))
			continue
		}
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
			move.Overwrite = true
			move.Irreversible = true
			move.RiskNote = "覆盖目标文件不可无损撤销，请先处理同名冲突"
			preview.Conflicts = append(preview.Conflicts, fmt.Sprintf("%s -> %s: %s（覆盖不可撤销）", src, dst, move.Conflict))
		} else {
			seenDest[lowDst] = it.ID
		}
		preview.Moves = append(preview.Moves, move)
	}
	return preview
}

// ExecuteOrganize executes a conflict-free OrganizePreview with strict boundary re-verification and returns an undo journal.
func ExecuteOrganize(preview *OrganizePreview) (*OrganizeUndoJournal, error) {
	if preview == nil {
		return nil, errors.New("organize: nil preview")
	}
	if len(preview.Conflicts) > 0 {
		return nil, fmt.Errorf("organize: cannot execute with %d unresolved conflicts", len(preview.Conflicts))
	}
	journal := &OrganizeUndoJournal{CreatedAt: time.Now().Unix()}
	for _, m := range preview.Moves {
		if preview.TargetRoot != "" && !isWithinDirectory(preview.TargetRoot, m.ToPath) {
			_ = UndoOrganize(journal)
			return nil, fmt.Errorf("organize: destination %q escapes target root %q", m.ToPath, preview.TargetRoot)
		}
		if len(preview.AuthorizedRoots) > 0 && !isWithinAnyDirectory(preview.AuthorizedRoots, m.FromPath) {
			_ = UndoOrganize(journal)
			return nil, fmt.Errorf("organize: source %q is outside authorized roots", m.FromPath)
		}
		if err := os.MkdirAll(filepath.Dir(m.ToPath), 0o755); err != nil {
			_ = UndoOrganize(journal)
			return nil, err
		}
		if sum, herr := fileSHA256Hex(m.FromPath); herr == nil {
			m.SHA256 = sum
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
// Before reverting any file, it verifies the target file's SHA-256 matches the transaction log
// and aborts cleanly with a conflict error if the file was externally modified or missing.
func UndoOrganize(journal *OrganizeUndoJournal) error {
	if journal == nil {
		return nil
	}
	var firstErr error
	for i := len(journal.Completed) - 1; i >= 0; i-- {
		m := journal.Completed[i]
		if m.SHA256 != "" {
			actual, err := fileSHA256Hex(m.ToPath)
			if err != nil {
				cErr := fmt.Errorf("undo_conflict_missing: 撤销冲突，目标文件不存在或不可读 %s: %w", m.ToPath, err)
				if firstErr == nil {
					firstErr = cErr
				}
				continue
			}
			if !strings.EqualFold(actual, m.SHA256) {
				cErr := fmt.Errorf("undo_conflict_sha256: 撤销冲突，目标文件已被外部修改（SHA-256 不匹配）：%s", m.ToPath)
				if firstErr == nil {
					firstErr = cErr
				}
				continue
			}
		}
		if _, err := os.Stat(m.FromPath); err == nil {
			cErr := fmt.Errorf("undo_conflict_exists: 撤销冲突，原路径已存在文件，拒绝覆盖：%s", m.FromPath)
			if firstErr == nil {
				firstErr = cErr
			}
			continue
		}
		_ = os.MkdirAll(filepath.Dir(m.FromPath), 0o755)
		if err := os.Rename(m.ToPath, m.FromPath); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func fileSHA256Hex(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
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
