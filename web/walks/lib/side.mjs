// Runs the walks of one file side by side, at most `at` at once, each
// started in the order given. Every walk opens a browser context of its
// own, and the mock keeps a state for every context, see mockApi in
// web/mock/plugin.ts, so no walk finds what another left and they need
// not wait for each other, #96. A walk file took as long as its walks
// one after another, and the longest bounded `make walks`.
//
// Node's test runner already runs the walk files side by side, one
// process each, as many as the machine has cores but one, see the
// Makefile. Most of a walk's time is spent waiting on Chromium, not
// working, so a few walks of each file at once fill the time in between.
// WALKS_AT_ONCE=1 runs them one after another, to measure or to find a
// walk that leans on another.
export const AT_ONCE = Number(process.env.WALKS_AT_ONCE) || 4

export async function sideBySide(walks, fn, at = AT_ONCE) {
  let next = 0
  const lane = async () => {
    while (next < walks.length) {
      const i = next++
      await fn(walks[i], i)
    }
  }
  await Promise.all(Array.from({ length: Math.min(at, walks.length) }, lane))
}
