/** Tiny decorative line chart. `min` keeps flat low values near the bottom. */
export function Sparkline({
  values,
  color = 'var(--accent)',
  height = 18,
  min = 1,
}: {
  values: number[]
  color?: string
  height?: number
  min?: number
}) {
  if (values.length < 2) return <div style={{ height }} aria-hidden="true" />
  const max = Math.max(min, ...values)
  const w = 120
  const points = values
    .map((v, i) => `${(i / (values.length - 1)) * w},${height - 1 - (v / max) * (height - 2)}`)
    .join(' ')
  return (
    <svg viewBox={`0 0 ${w} ${height}`} width="100%" height={height} preserveAspectRatio="none" aria-hidden="true">
      <polyline fill="none" stroke={color} strokeWidth="1.5" vectorEffect="non-scaling-stroke" points={points} />
    </svg>
  )
}
