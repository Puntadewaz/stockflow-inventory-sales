const idr = new Intl.NumberFormat('id-ID', {
  style: 'currency',
  currency: 'IDR',
  maximumFractionDigits: 0,
});

/** "Rp 1.234.567". Amounts are whole rupiah (integers) from the API. */
export function formatIDR(amount: number): string {
  return idr.format(amount);
}

const UNITS: Array<[string, number]> = [
  ['y', 365 * 24 * 3600],
  ['mo', 30 * 24 * 3600],
  ['d', 24 * 3600],
  ['h', 3600],
  ['m', 60],
];

/**
 * Compact labels such as "2h ago" (spec wording). Pure: pass `now` in tests.
 * A null input gives the "Never" label. Future timestamps (clock skew) show as "just now".
 */
export function formatRelative(iso: string | null, now: Date = new Date()): string {
  if (iso === null) return 'Never';
  const seconds = Math.round((now.getTime() - new Date(iso).getTime()) / 1000);
  if (Number.isNaN(seconds) || seconds < 60) return 'just now';
  for (const [abbr, size] of UNITS) {
    if (seconds >= size) {
      return `${Math.floor(seconds / size)}${abbr} ago`;
    }
  }
  return 'just now';
}

export function formatDateTime(iso: string): string {
  return new Intl.DateTimeFormat('en-GB', {
    dateStyle: 'medium',
    timeStyle: 'short',
  }).format(new Date(iso));
}
