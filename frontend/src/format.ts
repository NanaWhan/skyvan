export function humanBytes(n: number): string {
  if (n < 1024) return `${n} B`
  const u = ['KiB', 'MiB', 'GiB', 'TiB', 'PiB']
  let v = n, i = -1
  do { v /= 1024; i++ } while (v >= 1024 && i < u.length - 1)
  return `${v.toFixed(1)} ${u[i]}`
}

export function etaText(bytes: number, size: number, bps: number): string {
  if (bps <= 0 || bytes >= size) return ''
  const secs = Math.max(1, Math.round((size - bytes) / bps))
  if (secs < 60) return `about ${secs}s left`
  const m = Math.round(secs / 60)
  return `about ${m}m left`
}
