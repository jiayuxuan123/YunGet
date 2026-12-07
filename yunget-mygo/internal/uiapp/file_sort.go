package uiapp

import (
	"sort"
	"strconv"
	"strings"
	"time"

	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
)

// FileSortOption 网盘与分享文件列表的 6 向排序模式（文件夹始终置顶）。
type FileSortOption int

const (
	SortNameAsc FileSortOption = iota
	SortNameDesc
	SortSizeAsc
	SortSizeDesc
	SortTimeAsc
	SortTimeDesc
)

func parseModTimeUnixMillis(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "null") {
		return 0
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		if n <= 0 {
			return 0
		}
		if n < 100_000_000_000 {
			return n * 1000
		}
		return n
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006/01/02 15:04:05",
		"2006/01/02 15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

// SortedResolvedIndices 返回按 opt 排好序的原始下标切片（文件夹始终排在文件前，不改动原切片）。
func SortedResolvedIndices(items []parser.ResolvedItem, opt FileSortOption) []int {
	n := len(items)
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	if n <= 1 {
		return order
	}
	var times []int64
	if opt == SortTimeAsc || opt == SortTimeDesc {
		times = make([]int64, n)
		for i := range items {
			times[i] = parseModTimeUnixMillis(items[i].ModTime)
		}
	}
	compareNames := func(a, b parser.ResolvedItem) int {
		la := strings.ToLower(a.Name)
		lb := strings.ToLower(b.Name)
		if la < lb {
			return -1
		}
		if la > lb {
			return 1
		}
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	}
	sort.SliceStable(order, func(i, j int) bool {
		ia, ib := order[i], order[j]
		a, b := items[ia], items[ib]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		var cmp int
		switch opt {
		case SortNameAsc:
			cmp = compareNames(a, b)
		case SortNameDesc:
			cmp = compareNames(b, a)
		case SortSizeAsc:
			if a.Size < b.Size {
				cmp = -1
			} else if a.Size > b.Size {
				cmp = 1
			}
		case SortSizeDesc:
			if a.Size > b.Size {
				cmp = -1
			} else if a.Size < b.Size {
				cmp = 1
			}
		case SortTimeAsc:
			if times[ia] < times[ib] {
				cmp = -1
			} else if times[ia] > times[ib] {
				cmp = 1
			}
		case SortTimeDesc:
			if times[ia] > times[ib] {
				cmp = -1
			} else if times[ia] < times[ib] {
				cmp = 1
			}
		}
		if cmp != 0 {
			return cmp < 0
		}
		return compareNames(a, b) < 0
	})
	return order
}

// SortResolvedItems 返回排好序的新切片（文件夹始终置顶）。
func SortResolvedItems(items []parser.ResolvedItem, opt FileSortOption) []parser.ResolvedItem {
	order := SortedResolvedIndices(items, opt)
	out := make([]parser.ResolvedItem, len(order))
	for i, idx := range order {
		out[i] = items[idx]
	}
	return out
}

// renderFileSortChips 渲染 3 个紧凑排序标签（名称/大小/时间），再次点击当前项在正序↑与倒序↓之间切换。
func renderFileSortChips(c *ui.Context, p Palette, keyPrefix string, cur *FileSortOption) {
	nameActive := *cur == SortNameAsc || *cur == SortNameDesc
	sizeActive := *cur == SortSizeAsc || *cur == SortSizeDesc
	timeActive := *cur == SortTimeAsc || *cur == SortTimeDesc

	nameLabel := "名称"
	if *cur == SortNameAsc {
		nameLabel = "名称 ↑"
	} else if *cur == SortNameDesc {
		nameLabel = "名称 ↓"
	}
	sizeLabel := "大小"
	if *cur == SortSizeAsc {
		sizeLabel = "大小 ↑"
	} else if *cur == SortSizeDesc {
		sizeLabel = "大小 ↓"
	}
	timeLabel := "时间"
	if *cur == SortTimeAsc {
		timeLabel = "时间 ↑"
	} else if *cur == SortTimeDesc {
		timeLabel = "时间 ↓"
	}

	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		if FilterChip(c.Key(keyPrefix+"-name"), p, nameLabel, nameActive).Clicked() {
			if *cur == SortNameAsc {
				*cur = SortNameDesc
			} else {
				*cur = SortNameAsc
			}
		}
		if FilterChip(c.Key(keyPrefix+"-size"), p, sizeLabel, sizeActive).Clicked() {
			if *cur == SortSizeDesc {
				*cur = SortSizeAsc
			} else {
				*cur = SortSizeDesc
			}
		}
		if FilterChip(c.Key(keyPrefix+"-time"), p, timeLabel, timeActive).Clicked() {
			if *cur == SortTimeDesc {
				*cur = SortTimeAsc
			} else {
				*cur = SortTimeDesc
			}
		}
	})
}
