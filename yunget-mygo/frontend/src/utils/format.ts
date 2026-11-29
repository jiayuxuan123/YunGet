export function formatBytes(bytes?: number | null): string {
  if (!bytes || bytes <= 0 || !Number.isFinite(bytes)) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let idx = 0;
  let value = bytes;
  while (value >= 1024 && idx < units.length - 1) {
    value /= 1024;
    idx += 1;
  }
  return `${value >= 100 || idx === 0 ? value.toFixed(0) : value.toFixed(1)} ${units[idx]}`;
}

export function formatSpeed(bytesPerSec?: number | null): string {
  if (!bytesPerSec || bytesPerSec <= 0 || !Number.isFinite(bytesPerSec)) return '0 B/s';
  return `${formatBytes(bytesPerSec)}/s`;
}

export function formatEta(downloaded: number, total: number, speed: number): string {
  if (!total || total <= 0 || !speed || speed <= 0) return '—';
  const rem = Math.max(0, total - downloaded);
  if (rem === 0) return '已完成';
  const secs = Math.ceil(rem / speed);
  if (secs < 60) return `${secs} 秒`;
  const mins = Math.floor(secs / 60);
  const s = secs % 60;
  if (mins < 60) return `${mins} 分 ${s} 秒`;
  const hrs = Math.floor(mins / 60);
  return `${hrs} 小时 ${mins % 60} 分`;
}

export function formatTimestamp(ts?: number | null): string {
  if (!ts || ts <= 0) return '—';
  const d = new Date(ts > 1e12 ? ts : ts * 1000);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function taskStateBadgeVariant(state: number): 'info' | 'success' | 'warning' | 'error' | 'neutral' {
  switch (state) {
    case 0: // queued
    case 1: // probing
    case 2: // transferring
    case 5: // verifying
      return 'info';
    case 6: // completed
      return 'success';
    case 3: // pausing
    case 4: // paused
      return 'warning';
    case 7: // failed
      return 'error';
    default:
      return 'neutral';
  }
}

export function taskProgressVariant(state: number): 'accent' | 'success' | 'warning' | 'error' | 'neutral' {
  switch (state) {
    case 6:
      return 'success';
    case 7:
      return 'error';
    case 3:
    case 4:
      return 'warning';
    case 8:
      return 'neutral';
    default:
      return 'accent';
  }
}

export function isTaskActive(state: number): boolean {
  return state === 0 || state === 1 || state === 2 || state === 5;
}

export function isTaskIssue(state: number): boolean {
  return state === 3 || state === 4 || state === 7 || state === 8;
}
