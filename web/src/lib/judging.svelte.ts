// The judging under way, as the app says it stands: the language model
// judges one person after another, and the app sends the event judge each
// time it moves on. See internal/judge and docs/api.md, Judging.
import { api, onJudge, PeopleFilter, type JudgeJob, type Judgement, type Judging } from './api'
import { Problem } from './problem.svelte'

class JudgeWatch {
  job = $state<JudgeJob | null>(null)
  agreement = $state<Judging['agreement'] | null>(null)
  // How many people the model's no rejected, which Tim has not taken
  // back, and whether Take back is under way.
  rejected = $state(0)
  takingBack = $state(false)
  // Whether Judge or Stop was just pressed and the app has not answered.
  busy = $state(false)
  // What went wrong when Judge was pressed, said under it.
  problem = new Problem()
  // Counts every judgement that ended, so a list reads again, and
  // lastJudged is whom the last one judged, so their page reads again.
  judged = $state(0)
  lastJudged = $state(0)
  private users = 0
  private off: (() => void) | undefined

  async read() {
    try {
      const j = await api.Judging()
      this.agreement = j.agreement
      this.rejected = j.rejected
      if (j.job) this.put(j.job)
    } catch {
      // Judge says what went wrong when it is pressed.
    }
  }

  // Takes a job the app answered with or told, unless it is older than
  // the one here.
  put(j: JudgeJob) {
    const here = this.job
    if (here && here.seq > j.seq) return
    if (here && j.done > here.done) {
      this.lastJudged = here.person_id ?? 0
      this.judged++
    }
    const ended = here && !ended_(here) && ended_(j)
    this.job = j
    if (ended) void this.read()
  }

  async start(from: 'open' | 'decided', filter?: PeopleFilter) {
    if (this.busy) return
    this.busy = true
    this.problem.clear()
    try {
      this.put(await (from === 'decided' ? api.JudgeDecided() : api.Judge(filter ?? PeopleFilter.FilterNew)))
    } catch (e) {
      this.problem.say(e)
    } finally {
      this.busy = false
    }
  }

  // Opens again everyone the model rejected, and has the lists read
  // again.
  async takeBack() {
    if (this.takingBack) return
    this.takingBack = true
    this.problem.clear()
    try {
      await api.TakeBackJudged()
      this.judged++
      await this.read()
    } catch (e) {
      this.problem.say(e)
    } finally {
      this.takingBack = false
    }
  }

  async stop() {
    if (this.busy) return
    this.busy = true
    try {
      await api.StopJudging()
    } catch {
      // It ended meanwhile, and the event says so.
    } finally {
      this.busy = false
    }
  }

  // Follows the event while a screen that shows judging is open. Returns
  // what stops following.
  watch(): () => void {
    if (this.users++ === 0) this.off = onJudge((j) => this.put(j))
    void this.read()
    return () => {
      if (--this.users === 0) {
        this.off?.()
        this.off = undefined
      }
    }
  }
}

function ended_(j: JudgeJob) {
  return j.state === 'done' || j.state === 'failed' || j.state === 'cancelled'
}

export const judgeWatch = new JudgeWatch()

// Whether judging is under way.
export function judging(j: JudgeJob | null): j is JudgeJob {
  return !!j && !ended_(j)
}

// What a verdict's title says on the row: the model's why, how many
// judgements it comes from, and why the app rejected them, when it did.
export function verdictTitle(j: Judgement, because?: string): string {
  const times = j.times > 1 ? ` Judged ${j.times} times, and the verdict is what they come to together.` : ''
  const cut = because ? ` Rejected automatically: ${because}.` : ''
  return `The language model's verdict: ${j.why}${times}${cut}`
}
