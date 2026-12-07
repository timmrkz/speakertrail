// Dates and labels. Every date is shown in Europe/Berlin time.

const TZ = 'Europe/Berlin'

// en-US parts give "Sep" rather than the British "Sept". The order is ours.
const dayFmt = new Intl.DateTimeFormat('en-US', { timeZone: TZ, weekday: 'short', day: 'numeric', month: 'short' })
const timeFmt = new Intl.DateTimeFormat('en-GB', { timeZone: TZ, hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
const keyFmt = new Intl.DateTimeFormat('en-CA', { timeZone: TZ, year: 'numeric', month: '2-digit', day: '2-digit' })
const shortDayFmt = new Intl.DateTimeFormat('en-US', { timeZone: 'UTC', day: 'numeric', month: 'short' })
const untilFmt = new Intl.DateTimeFormat('en-US', { timeZone: TZ, day: 'numeric', month: 'short', year: 'numeric' })
const rel = new Intl.RelativeTimeFormat('en', { numeric: 'auto' })

function toDate(v: string | Date): Date {
  return typeof v === 'string' ? new Date(v) : v
}

// "Mon 28 Sep"
export function fmtDay(v: string | Date): string {
  const p = partsOf(dayFmt, toDate(v))
  return `${p.weekday} ${p.day} ${p.month}`
}

function partsOf(fmt: Intl.DateTimeFormat, d: Date): Record<string, string> {
  return Object.fromEntries(fmt.formatToParts(d).map((x) => [x.type, x.value]))
}

// "May 2027", when someone snoozed comes back, short enough for the row
// of buttons on a person. With day, "29 May 2027".
export function fmtUntil(v: string | Date, day = false): string {
  const p = partsOf(untilFmt, toDate(v))
  return day ? `${p.day} ${p.month} ${p.year}` : `${p.month} ${p.year}`
}

// "Mon 28 Sep, 18:00"
export function fmtDateTime(v: string | Date): string {
  return `${fmtDay(v)}, ${timeFmt.format(toDate(v))}`
}

// "2026-09-28", the calendar day in Berlin.
export function dayKey(v: string | Date): string {
  return keyFmt.format(toDate(v))
}

// "28 Sep" for a "YYYY-MM-DD" key.
export function fmtShortDayKey(key: string): string {
  const p = partsOf(shortDayFmt, new Date(`${key}T12:00:00Z`))
  return `${p.day} ${p.month}`
}

// "3 hours ago", "in 2 days", "yesterday".
export function fmtAgo(v: string | Date | null | undefined, now = new Date()): string {
  if (!v) return 'never'
  const diff = (toDate(v).getTime() - now.getTime()) / 1000
  const abs = Math.abs(diff)
  if (abs < 60) return 'just now'
  if (abs < 3600) return rel.format(Math.round(diff / 60), 'minute')
  if (abs < 86400) return rel.format(Math.round(diff / 3600), 'hour')
  if (abs < 86400 * 30) return rel.format(Math.round(diff / 86400), 'day')
  return fmtDay(v)
}

const numFmt = new Intl.NumberFormat('en-GB')
export function plural(n: number, one: string, many = `${one}s`): string {
  return `${numFmt.format(n)} ${n === 1 ? one : many}`
}

export const PLATFORM_SHORT: Record<string, string> = {
  linkedin: 'in',
  instagram: 'ig',
  youtube: 'yt',
  tiktok: 'tt',
  x: 'x',
  website: 'web',
  luma: 'luma',
  meetup: 'mu',
  podcast: 'pod',
  other: 'link',
}

export const PLATFORM_LABEL: Record<string, string> = {
  linkedin: 'LinkedIn',
  instagram: 'Instagram',
  youtube: 'YouTube',
  tiktok: 'TikTok',
  x: 'X',
  website: 'Website',
  luma: 'Luma',
  meetup: 'Meetup',
  podcast: 'Podcast',
  other: 'Link',
}

// How long work has run, like "42 s" or "3 min 5 s".
export function fmtElapsed(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000))
  if (s < 60) return `${s} s`
  if (s < 3600) return `${Math.floor(s / 60)} min ${s % 60} s`
  return `${Math.floor(s / 3600)} h ${Math.floor((s % 3600) / 60)} min`
}

// About how long something takes, in steps of five seconds so it does
// not flicker, and in whole minutes from a minute on, rounded up.
export function fmtAbout(seconds: number): string {
  const s = Math.max(5, Math.ceil(seconds / 5) * 5)
  if (s < 60) return `about ${s} s`
  if (s < 3600) return `about ${Math.ceil(s / 60)} min`
  return `about ${Math.floor(s / 3600)} h ${Math.ceil((s % 3600) / 60)} min`
}

// About how long is left, the same way.
export function fmtLeft(seconds: number): string {
  return `${fmtAbout(seconds)} left`
}

// What a run brought, in one line: the new people. failed says which
// searches and reads failed, empty when nothing did.
export function runBrought(r: { people_new: number; errors: number; reads_failed: number }): { brought: string; failed: string } {
  const failed = [
    r.errors ? plural(r.errors, 'search', 'searches') : '',
    r.reads_failed ? plural(r.reads_failed, 'read') : '',
  ].filter(Boolean)
  return { brought: plural(r.people_new, 'new person', 'new people'), failed: failed.length ? `${failed.join(' and ')} failed` : '' }
}

// A size in bytes the way a download is always quoted: metric, a thousand
// bytes to the kilobyte, and never more than one decimal. Under a megabyte
// it is kilobytes, for a file as small as a log. As in FrameFairy.
export function size(bytes: number): string {
  if (!isFinite(bytes) || bytes <= 0) return ''
  if (bytes < 999_500) return `${Math.max(1, Math.round(bytes / 1e3))} KB`
  if (bytes >= 1e9) return `${(bytes / 1e9).toFixed(1)} GB`
  return `${Math.round(bytes / 1e6)} MB`
}
