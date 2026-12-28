package collection

import "strings"

// UpstreamSnapshot represents a remote listing from GitHub Releases or a cloud provider folder.
// When Complete == false (e.g. pagination aborted mid-way), DiffUpstream strictly preserves existing
// items and NEVER reports false deletions.
type UpstreamSnapshot struct {
	Complete bool
	Items    []CollectionItem
}

type UpstreamDiff struct {
	Added       []CollectionItem
	Updated     []CollectionItem
	RemovedIDs  []string // Always empty when UpstreamSnapshot.Complete == false!
	PartialSafe bool
}

// DiffUpstream compares a collection against an upstream snapshot safely.
func DiffUpstream(c *Collection, snap UpstreamSnapshot) UpstreamDiff {
	diff := UpstreamDiff{PartialSafe: !snap.Complete}
	if c == nil {
		return diff
	}
	existing := map[string]CollectionItem{}
	for _, it := range c.Items {
		existing[itemStableKey(it)] = it
	}
	seenUpstream := map[string]bool{}
	for _, up := range snap.Items {
		key := itemStableKey(up)
		seenUpstream[key] = true
		cur, ok := existing[key]
		if !ok {
			diff.Added = append(diff.Added, up)
			continue
		}
		if (up.RemoteVersion != "" && cur.RemoteVersion != "" && up.RemoteVersion != cur.RemoteVersion) ||
			(up.ExpectedSHA256 != "" && cur.ExpectedSHA256 != "" && !strings.EqualFold(up.ExpectedSHA256, cur.ExpectedSHA256)) {
			diff.Updated = append(diff.Updated, up)
		}
	}
	if snap.Complete {
		for key, cur := range existing {
			if !seenUpstream[key] {
				diff.RemovedIDs = append(diff.RemovedIDs, cur.ID)
			}
		}
	}
	return diff
}

// CheckAndCompletePlan is the unified output of "检查并补齐", grouping items into 3 crisp buckets:
// Reusable (saved/moved locally), ToDownload (missing/new upstream), NeedsConfirmation (inaccessible/updated/removed).
type CheckAndCompletePlan struct {
	Reusable          []CollectionItem
	ToDownload        []CollectionItem
	NeedsConfirmation []ConfirmationItem
}

type ConfirmationItem struct {
	Item   CollectionItem
	Reason string
}

// PlanCheckAndComplete combines local index reconciliation + optional upstream diff into a single
// actionable "检查并补齐" plan.
func PlanCheckAndComplete(c *Collection, idx *LocalIndex, upstream *UpstreamSnapshot) *CheckAndCompletePlan {
	plan := &CheckAndCompletePlan{}
	if c == nil {
		return plan
	}
	if idx != nil {
		ReconcileLocalStates(c, idx)
	}
	var diff *UpstreamDiff
	if upstream != nil {
		d := DiffUpstream(c, *upstream)
		diff = &d
	}

	updatedKeys := map[string]CollectionItem{}
	removedIDs := map[string]bool{}
	if diff != nil {
		for _, u := range diff.Updated {
			updatedKeys[itemStableKey(u)] = u
		}
		for _, rid := range diff.RemovedIDs {
			removedIDs[rid] = true
		}
	}

	for _, it := range c.Items {
		if removedIDs[it.ID] {
			plan.NeedsConfirmation = append(plan.NeedsConfirmation, ConfirmationItem{
				Item:   it,
				Reason: "源端已移除该文件（本地保留，需确认是否移出清单）",
			})
			continue
		}
		if up, changed := updatedKeys[itemStableKey(it)]; changed {
			plan.NeedsConfirmation = append(plan.NeedsConfirmation, ConfirmationItem{
				Item:   up,
				Reason: "源端有新版本，确认是否更新下载",
			})
			continue
		}
		switch it.LocalState {
		case StateSaved, StateMoved:
			plan.Reusable = append(plan.Reusable, it)
		case StateInaccessible:
			plan.NeedsConfirmation = append(plan.NeedsConfirmation, ConfirmationItem{
				Item:   it,
				Reason: "所在目录暂不可访问（离线盘或权限变更），请确认挂载后再试",
			})
		default:
			plan.ToDownload = append(plan.ToDownload, it)
		}
	}

	if diff != nil {
		for _, added := range diff.Added {
			plan.ToDownload = append(plan.ToDownload, added)
		}
	}
	return plan
}

// WatchRuntimeEnv represents current device conditions for evaluating conditional follow-up checks.
type WatchRuntimeEnv struct {
	OnWifi         bool
	Charging       bool
	BatteryPercent int
	CurrentHour    int // 0..23
	FreeDiskBytes  int64
}

// ShouldRunWatchNow evaluates whether a scheduled follow-up check may execute right now.
func ShouldRunWatchNow(policy WatchSchedulePolicy, env WatchRuntimeEnv) (allowed bool, deferReason string) {
	if !policy.Enabled {
		return false, "未开启定期追更"
	}
	if policy.WifiOnly && !env.OnWifi {
		return false, "等待 Wi-Fi 网络"
	}
	if policy.ChargingOnly && !env.Charging {
		return false, "等待充电状态"
	}
	if policy.MinBatteryPercent > 0 && env.BatteryPercent < policy.MinBatteryPercent {
		return false, "电量低于设定阈值"
	}
	if policy.MinFreeDiskBytes > 0 && env.FreeDiskBytes >= 0 && env.FreeDiskBytes < policy.MinFreeDiskBytes {
		return false, "剩余磁盘空间低于预算"
	}
	if policy.AllowedStartHour != policy.AllowedEndHour {
		inWindow := false
		if policy.AllowedStartHour < policy.AllowedEndHour {
			inWindow = env.CurrentHour >= policy.AllowedStartHour && env.CurrentHour < policy.AllowedEndHour
		} else {
			inWindow = env.CurrentHour >= policy.AllowedStartHour || env.CurrentHour < policy.AllowedEndHour
		}
		if !inWindow {
			return false, "当前不在允许追更时段内"
		}
	}
	return true, ""
}
