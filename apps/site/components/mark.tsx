// The go-whatsapp-call mark: a handset with two sound waves on a light tile.
// The handset and waves are lucide's phone-call icon (ISC). Keep it in step
// with app/icon.svg and lib/og.tsx.
export const MARK_PATHS = [
  "M13 2a9 9 0 0 1 9 9",
  "M13 6a5 5 0 0 1 5 5",
  "M13.832 16.568a1 1 0 0 0 1.213-.303l.355-.465A2 2 0 0 1 17 15h3a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2A18 18 0 0 1 2 4a2 2 0 0 1 2-2h3a2 2 0 0 1 2 2v3a2 2 0 0 1-.8 1.6l-.468.351a1 1 0 0 0-.292 1.233 14 14 0 0 0 6.392 6.384",
]

export function Mark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" aria-hidden="true" className={className}>
      <rect x="1" y="1" width="30" height="30" rx="7" fill="currentColor" />
      <g
        transform="translate(7 7) scale(0.75)"
        fill="none"
        stroke="var(--mark-ink, #08090a)"
        strokeWidth="2.4"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        {MARK_PATHS.map((d) => (
          <path key={d} d={d} />
        ))}
      </g>
    </svg>
  )
}
