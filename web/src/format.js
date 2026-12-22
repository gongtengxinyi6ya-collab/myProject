// 资源类型/状态/文件大小 展示辅助
export const TYPE_META = {
  courseware: { label: '课件', icon: 'Reading', color: 'linear-gradient(135deg,#3b82f6,#6366f1)' },
  video: { label: '视频', icon: 'VideoPlay', color: 'linear-gradient(135deg,#f97316,#ef4444)' },
  audio: { label: '音频', icon: 'Headset', color: 'linear-gradient(135deg,#10b981,#14b8a6)' },
  document: { label: '文档', icon: 'Document', color: 'linear-gradient(135deg,#8b5cf6,#a855f7)' },
  other: { label: '其他', icon: 'Files', color: 'linear-gradient(135deg,#64748b,#94a3b8)' },
}

export const STATUS_META = {
  pending: { label: '待审核', type: 'warning' },
  approved: { label: '已通过', type: 'success' },
  rejected: { label: '已驳回', type: 'danger' },
  offline: { label: '已下架', type: 'info' },
}

export function typeMeta(t) {
  return TYPE_META[t] || TYPE_META.other
}

export function formatSize(n) {
  if (!n) return '0 B'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

export function formatTime(s) {
  if (!s) return ''
  const d = new Date(s)
  if (isNaN(d)) return s
  const p = (x) => String(x).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}
