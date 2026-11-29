// The same worker glyph as the dashboard's mark (apps/server/internal/dashboard/index.html):
// a hard hat with a ridge, over a face.
export function TukangMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" aria-hidden="true" className={className}>
      <rect x="0.5" y="0.5" width="31" height="31" rx="7.5" fill="#161718" stroke="#2a2c31" />
      <path d="M9.99 17.2H22.01A6.4 6.4 0 1 1 9.99 17.2ZM9 13.4A7 7 0 0 1 13.7 6.79V13.4ZM14.9 13.4V6.49A7 7 0 0 1 17.1 6.49V13.4ZM18.3 13.4V6.79A7 7 0 0 1 23 13.4ZM7 12.6H25A1.4 1.4 0 0 1 25 15.4H7A1.4 1.4 0 0 1 7 12.6Z" fill="#e8b04a" />
    </svg>
  )
}
