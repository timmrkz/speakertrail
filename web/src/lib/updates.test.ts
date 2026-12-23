import { afterEach, describe, expect, test, vi } from 'vitest'

import { ChannelTone, UpdateMode, type UpdateState } from './api'
import { builtShare, line, Updates } from './updates.svelte'

// Ported from FrameFairy's updates.test.ts. Where things stand is the
// app's in Speaker Trail, and tested in Go, see updatestanding_test.go.
// What is left here is the hold on looking and how long ago a time was.

const at = (u: Partial<UpdateState>): UpdateState => ({
  version: '0.1.0-pr400.102dc91',
  commit: '102dc91',
  channel: 'pr-400',
  off: '',
  channels: [{ id: 'main' }, { id: 'pr-400' }] as UpdateState['channels'],
  picked: '',
  follows: '',
  gone: '',
  ended: '',
  building: '',
  built: '',
  unbuilt: '',
  phase: 'current',
  mode: UpdateMode.modeGitHub,
  canBuild: false,
  here: false,
  step: '',
  began: '',
  took: 0,
  runningLabel: 'PR #400',
  next: '',
  nextName: '',
  nextCommit: '',
  checked: '',
  written: 0,
  total: 0,
  problem: '',
  detail: '',
  seq: 1,
  following: 'pr-400',
  followingLabel: 'PR #400',
  tone: ChannelTone.toneNone,
  standing: { mark: 'ok', head: 'Up to date', more: 'This is the newest build of PR #400.', dot: '', conflict: false },
  ...u,
})

// A check that finds nothing is over in a tenth of a second, so looking
// is shown for at least 1.4 s, and the answer after it. On the page's
// fake clock, so the test spends none of it.
describe('a check', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  test('is shown looking for 1.4 s, then what it found', () => {
    vi.useFakeTimers()
    const u = new Updates()
    u.heard(at({ phase: 'checking' }))
    vi.advanceTimersByTime(100)
    u.heard(at({ phase: 'current', checked: 'now' }))
    expect(u.shown?.phase).toBe('checking')
    // What the answer brings besides is shown at once.
    expect(u.shown?.checked).toBe('now')
    vi.advanceTimersByTime(1299)
    expect(u.shown?.phase).toBe('checking')
    vi.advanceTimersByTime(1)
    expect(u.shown?.phase).toBe('current')
  })

  test('that took longer than 1.4 s shows what it found at once', () => {
    vi.useFakeTimers()
    const u = new Updates()
    u.heard(at({ phase: 'checking' }))
    vi.advanceTimersByTime(2000)
    u.heard(at({ phase: 'current' }))
    expect(u.shown?.phase).toBe('current')
  })

  test('asked again while it looks keeps the time of the first look', () => {
    vi.useFakeTimers()
    const u = new Updates()
    u.heard(at({ phase: 'checking' }))
    vi.advanceTimersByTime(1000)
    u.heard(at({ phase: 'checking' }))
    vi.advanceTimersByTime(100)
    u.heard(at({ phase: 'current' }))
    expect(u.shown?.phase).toBe('checking')
    vi.advanceTimersByTime(300)
    expect(u.shown?.phase).toBe('current')
  })
})

// The line under the build says the times the app gives as how long ago
// they are, on a clock the test sets.
describe('the line under the build', () => {
  const now = Date.UTC(2026, 10, 13, 9, 30)
  const justNow = new Date(now - 10_000).toISOString()
  const st = { mark: 'ok', head: 'Up to date', more: 'This is the newest build of PR #400.', dot: '', conflict: false } as const

  test('says a check just now', () => {
    expect(line({ ...st, checked: justNow }, { now }).more).toBe('This is the newest build of PR #400. Checked just now.')
  })

  test('says when it last checked, by the hour and minute', () => {
    const earlier = new Date(2026, 10, 13, 7, 5).toISOString()
    expect(line({ ...st, checked: earlier }, { now: Date.parse(earlier) + 3_600_000 }).more).toBe('This is the newest build of PR #400. Checked at 07:05.')
  })

  // Tim read twenty minutes of waiting for a Mac as a build that slow,
  // on 2 December 2026 (#162).
  test('says when a newer commit was built and how long it has waited to be signed', () => {
    const built = new Date(2026, 11, 2, 16, 21).toISOString()
    const at = Date.parse(built) + 15 * 60_000
    const signing = { ...st, mark: 'look', more: '98cd3b0 waits for a Mac on GitHub to sign and publish it.', built, checked: new Date(at).toISOString() } as const
    expect(line(signing, { now: at }).more).toBe('98cd3b0 waits for a Mac on GitHub to sign and publish it. Built at 16:21, 15 min ago. Checked just now.')
  })

  // Left is measured from the build before, and never guessed.
  test('says how long a build on this Mac has run and about how long is left', () => {
    const building = { ...st, mark: 'look', more: '9f8e7d6. Running make.', began: new Date(now - 42_000).toISOString() } as const
    expect(line(building, { now }).more).toBe('9f8e7d6. Running make. 42 s so far, measuring the time left.')
    expect(line({ ...building, took: 90_000 }, { now }).more).toBe('9f8e7d6. Running make. 42 s so far, about 50 s left.')
    expect(line({ ...building, took: 40_000 }, { now }).more).toBe('9f8e7d6. Running make. 42 s so far.')
    expect(builtShare(building, now)).toBe(-1)
    expect(builtShare({ ...building, took: 84_000 }, now)).toBe(0.5)
    expect(builtShare({ ...building, took: 40_000 }, now)).toBe(-1)
    expect(builtShare(undefined, now)).toBe(-1)
  })

  test('says what the app says while a run goes, which Relaunch waits for', () => {
    const ready = { ...st, mark: 'new', more: 'Relaunch to finish updating.', waiting: 'Relaunch once the run is done.' } as const
    expect(line(ready, { working: true, now }).more).toBe('Relaunch once the run is done.')
    expect(line(ready, { now }).more).toBe('Relaunch to finish updating.')
  })

  test('is empty before anything is known', () => {
    expect(line(undefined)).toEqual({ mark: '', head: '', more: '' })
  })
})
