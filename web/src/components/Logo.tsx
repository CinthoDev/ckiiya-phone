// Ckiiya Phone logo, from the Phone brand guide (v0.2). Symbol "Joined":
// the listening C with two coral dots joined by a line. Colors follow the theme.

/** The Phone symbol. */
export function Mark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 100 100" className={className} aria-hidden="true">
      <path d="M65.3 27A30 30 0 1 0 65.3 73" fill="none" stroke="var(--logo-ink)" strokeWidth="14" strokeLinecap="round" />
      <path d="M47 50H77" stroke="var(--logo-dot)" strokeWidth="6" strokeLinecap="round" />
      <circle cx="47" cy="50" r="8.5" fill="var(--logo-dot)" />
      <circle cx="77" cy="50" r="8.5" fill="var(--logo-dot)" />
    </svg>
  )
}

/** The "ckiiya" wordmark, shared by the whole family. */
export function Wordmark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 4 240 102" className={className} role="img" aria-label="Ckiiya">
      <g transform="translate(6 0)" fill="none" stroke="var(--logo-ink)" strokeWidth="11" strokeLinecap="round" strokeLinejoin="round">
        <path d="M39.1 45.9A20 20 0 1 0 39.1 74.1" />
        <path d="M58 14V80M82 40L58 64M67 55L84 80" />
        <path d="M100 42V80M118 42V80" />
        <path d="M134 40L151 79M168 40L142 100" />
        <circle cx="204" cy="60" r="20" />
        <path d="M224 40V80" />
        <circle cx="100" cy="21" r="7" fill="var(--logo-dot)" stroke="none" />
        <circle cx="118" cy="21" r="7" fill="var(--logo-dot)" stroke="none" />
      </g>
    </svg>
  )
}

/** Wordmark plus the PHONE pill: the full product lockup. */
export function Lockup({ size = 22 }: { size?: number }) {
  return (
    <div className="flex items-center gap-2" style={{ height: size }}>
      <Wordmark className="h-full w-auto" />
      <span
        className="font-display font-bold leading-none text-[var(--logo-pill)]"
        style={{ fontSize: size * 0.5, border: '1.5px solid currentColor', borderRadius: '.32em', padding: '.14em .3em .16em', marginTop: size * 0.12 }}
      >
        PHONE
      </span>
    </div>
  )
}
