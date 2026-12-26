export const STATE_META: Record<string, { label: string; color: string; bg: string; text: string }> = {
  moving: { label: '行驶中', color: '#10b981', bg: '#ecfdf5', text: '#047857' },
  idle: { label: '怠速/点火', color: '#f59e0b', bg: '#fffbeb', text: '#b45309' },
  parked: { label: '停放/熄火', color: '#64748b', bg: '#f1f5f9', text: '#475569' },
  alarm: { label: '告警中', color: '#dc2626', bg: '#fef2f2', text: '#b91c1c' },
}

export const ALERT_CAT_META: Record<string, string> = {
  device_alarm: '终端原生告警',
  overspeed: '超速行驶',
  parking_timeout: '停车超时',
  idle_acc_on: '怠速未熄火',
  signal_reupload: '盲区补传',
  fatigue: '疑似疲劳驾驶',
}

export const SEVERITY_META: Record<string, { label: string; color: string; bg: string }> = {
  critical: { label: '严重', color: '#dc2626', bg: '#fef2f2' },
  warning: { label: '警告', color: '#d97706', bg: '#fffbeb' },
  info: { label: '提示', color: '#2563eb', bg: '#eff6ff' },
}

export const ALERT_STATUS_META: Record<string, { label: string; type: string }> = {
  pending: { label: '待处理', type: 'danger' },
  processing: { label: '处理中', type: 'warning' },
  resolved: { label: '已闭环', type: 'success' },
  ignored: { label: '已忽略', type: 'info' },
}

export const ORDER_STATUS_META: Record<string, { label: string; color: string; bg: string }> = {
  pending: { label: '待派发', color: '#64748b', bg: '#f1f5f9' },
  in_transit: { label: '运输中', color: '#2563eb', bg: '#eff6ff' },
  delivered: { label: '已到达', color: '#059669', bg: '#ecfdf5' },
  exception: { label: '异常预警', color: '#dc2626', bg: '#fef2f2' },
}

export const STATION_TYPE_META: Record<string, { label: string; color: string; cls: string }> = {
  hub: { label: '核心枢纽', color: '#dc2626', cls: 'hub' },
  transfer: { label: '中转分拨', color: '#2563eb', cls: 'transfer' },
  delivery: { label: '配送网点', color: '#0f172a', cls: 'delivery' },
}

export const FILTER_REASON_META: Record<string, { label: string; color: string }> = {
  duplicate: { label: '时间/位置重复', color: '#8b5cf6' },
  coord_invalid: { label: '坐标异常/越界', color: '#dc2626' },
  speed_jump: { label: '漂移/瞬移突变', color: '#f97316' },
  stationary_drift: { label: '静止漂移聚合', color: '#64748b' },
  simplified: { label: '抽稀简化点', color: '#06b6d4' },
  reupload_filtered: { label: '过滤补传点', color: '#eab308' },
}

export function fmtNum(n: number | undefined | null, digits = 0): string {
  if (n == null || Number.isNaN(Number(n))) return '0'
  return Number(n).toLocaleString('zh-CN', {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  })
}

export function fmtDuration(min: number): string {
  if (!min || min <= 0) return '0 分钟'
  if (min < 60) return `${Math.round(min)} 分钟`
  const h = Math.floor(min / 60)
  const m = Math.round(min % 60)
  if (h < 24) return m > 0 ? `${h} 小时 ${m} 分` : `${h} 小时`
  const d = Math.floor(h / 24)
  const rh = h % 24
  return `${d} 天 ${rh} 时`
}

export function shortTime(s: string | undefined): string {
  if (!s) return '-'
  return s.length >= 16 ? s.slice(5, 16) : s
}
