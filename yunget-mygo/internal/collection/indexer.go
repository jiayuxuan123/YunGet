package collection

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// IndexedFile represents one discovered file inside a user-authorized directory.
type IndexedFile struct {
	Path    string
	Name    string
	Size    int64
	ModTime int64
	SHA256  string // computed lazily only for candidate matches
}

// LocalIndex scans ONLY explicitly authorized directories (never arbitrary system paths) and
// verifies collection items without false reuse.
type LocalIndex struct {
	AuthorizedDirs []string
	Files          []IndexedFile
	Inaccessible   map[string]bool
}

// BuildLocalIndex walks authorizedDirs, recording any offline/unreadable root in Inaccessible so
// ReconcileLocalStates never falsely marks offline drive items as missing.
func BuildLocalIndex(authorizedDirs []string) *LocalIndex {
	idx := &LocalIndex{
		AuthorizedDirs: append([]string(nil), authorizedDirs...),
		Inaccessible:   map[string]bool{},
	}
	for _, root := range authorizedDirs {
		if strings.TrimSpace(root) == "" {
			continue
		}
		st, err := os.Stat(root)
		if err != nil || !st.IsDir() {
			idx.Inaccessible[filepath.Clean(root)] = true
			continue
		}
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			idx.Files = append(idx.Files, IndexedFile{
				Path:    filepath.Clean(p),
				Name:    d.Name(),
				Size:    info.Size(),
				ModTime: info.ModTime().Unix(),
			})
			return nil
		})
	}
	return idx
}

// ReconcileLocalStates updates each item's LocalState and LocalPath strictly distinguishing:
//   - StateSaved: verified at expected path
//   - StateMoved: verified at another path inside authorized dirs (never re-downloaded!)
//   - StateInaccessible: expected root is offline / permission revoked
//   - StateMissing: genuinely absent and needs download
//
// Zero false reuse: when ExpectedSHA256 is set, a candidate match MUST pass SHA-256 verification.
func ReconcileLocalStates(c *Collection, idx *LocalIndex) {
	if c == nil || idx == nil {
		return
	}
	now := time.Now().Unix()
	byPath := map[string]*IndexedFile{}
	for i := range idx.Files {
		byPath[strings.ToLower(idx.Files[i].Path)] = &idx.Files[i]
	}

	for i := range c.Items {
		it := &c.Items[i]
		expectedPath := it.LocalPath
		if expectedPath == "" && c.TargetDir != "" {
			expectedPath = filepath.Join(c.TargetDir, it.RelativeDir, it.FileName)
		}

		// 1) Check expected path first
		if expectedPath != "" {
			cleanExp := filepath.Clean(expectedPath)
			if f, ok := byPath[strings.ToLower(cleanExp)]; ok && verifyIdentity(it, f) {
				it.LocalState = StateSaved
				it.LocalPath = f.Path
				it.LastVerifiedAt = now
				continue
			}
			// Check if expected root directory is currently offline / inaccessible
			if isUnderInaccessible(cleanExp, idx.Inaccessible) {
				it.LocalState = StateInaccessible
				it.LastVerifiedAt = now
				continue
			}
		}

		// 2) Search authorized index for moved copy (filename + size candidate -> hash verify)
		var matched *IndexedFile
		for j := range idx.Files {
			cand := &idx.Files[j]
			if !strings.EqualFold(cand.Name, it.FileName) {
				// Also allow size+hash match even if file was renamed inside authorized dir
				if it.ExpectedSHA256 == "" || it.ExpectedSize <= 0 || cand.Size != it.ExpectedSize {
					continue
				}
			}
			if verifyIdentity(it, cand) {
				matched = cand
				break
			}
		}
		if matched != nil {
			it.LocalState = StateMoved
			it.LocalPath = matched.Path
			it.LastVerifiedAt = now
			continue
		}

		// 3) Check if collection's TargetDir itself is inaccessible
		if c.TargetDir != "" && idx.Inaccessible[filepath.Clean(c.TargetDir)] {
			it.LocalState = StateInaccessible
			it.LastVerifiedAt = now
			continue
		}

		it.LocalState = StateMissing
		it.LastVerifiedAt = now
	}
}

// FindDuplicates scans authorized dirs for exact duplicate files (same size + same SHA-256).
func FindDuplicates(idx *LocalIndex) [][]string {
	if idx == nil {
		return nil
	}
	bySize := map[int64][]*IndexedFile{}
	for i := range idx.Files {
		f := &idx.Files[i]
		if f.Size <= 0 {
			continue
		}
		bySize[f.Size] = append(bySize[f.Size], f)
	}
	var groups [][]string
	for _, bucket := range bySize {
		if len(bucket) < 2 {
			continue
		}
		byHash := map[string][]string{}
		for _, f := range bucket {
			h := ensureSHA256(f)
			if h == "" {
				continue
			}
			byHash[h] = append(byHash[h], f.Path)
		}
		for _, paths := range byHash {
			if len(paths) >= 2 {
				groups = append(groups, paths)
			}
		}
	}
	return groups
}

func verifyIdentity(it *CollectionItem, f *IndexedFile) bool {
	if it.ExpectedSize > 0 && f.Size != it.ExpectedSize {
		return false
	}
	if it.ExpectedSHA256 != "" {
		actual := ensureSHA256(f)
		return actual != "" && strings.EqualFold(actual, strings.TrimSpace(it.ExpectedSHA256))
	}
	// Without SHA-256, require exact filename + exact known size (never match unknown-size blindly)
	return it.ExpectedSize > 0 && strings.EqualFold(it.FileName, f.Name)
}

func ensureSHA256(f *IndexedFile) string {
	if f.SHA256 != "" {
		return f.SHA256
	}
	fh, err := os.Open(f.Path)
	if err != nil {
		return ""
	}
	defer fh.Close()
	h := sha256.New()
	if _, err := io.Copy(h, fh); err != nil {
		return ""
	}
	f.SHA256 = hex.EncodeToString(h.Sum(nil))
	return f.SHA256
}

func isUnderInaccessible(target string, inaccessible map[string]bool) bool {
	lowTarget := strings.ToLower(filepath.Clean(target))
	for root := range inaccessible {
		lowRoot := strings.ToLower(filepath.Clean(root))
		if lowTarget == lowRoot || strings.HasPrefix(lowTarget, lowRoot+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
