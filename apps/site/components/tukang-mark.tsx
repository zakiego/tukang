// The same T glyph as the dashboard's mark (apps/server/internal/dashboard/index.html).
export function TukangMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" aria-hidden="true" className={className}>
      <rect x="0.5" y="0.5" width="31" height="31" rx="7.5" fill="#161718" stroke="#2a2c31" />
      <path d="M9 11h14M16 11v12" stroke="#e8b04a" strokeWidth="3.2" strokeLinecap="round" fill="none" />
    </svg>
  )
}
