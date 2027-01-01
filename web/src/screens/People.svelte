<script lang="ts">
  import { fromAction } from 'svelte/attachments'
  import { cubicOut } from 'svelte/easing'
  import { tick, untrack } from 'svelte'
  import { api, PeopleFilter, type JudgeCount, type LinkAct, type LinksFound, type MatchIn, type PeopleList, type Person, type PersonDetail as Detail } from '../lib/api'
  import { fmtAbout, fmtLeft, fmtUntil, plural } from '../lib/format'
  import { pageKey, typing } from '../lib/keys'
  import { sheet } from '../lib/sheet'
  import { Load } from '../lib/load.svelte'
  import { PASTE_HINT, PASTE_LINE, pasting } from '../lib/paste.svelte'
  import { undoHistory } from '../lib/history.svelte'
  import { navigate, router } from '../lib/router.svelte'
  import { runCount, runSays, runShare, runWatch } from '../lib/run.svelte'
  import { judging, judgeWatch, verdictTitle } from '../lib/judging.svelte'
  import Busy from '../lib/components/Busy.svelte'
  import EmptyState from '../lib/components/EmptyState.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import ProblemNote from '../lib/components/ProblemNote.svelte'
  import SearchInput from '../lib/components/SearchInput.svelte'
  import Skeleton from '../lib/components/Skeleton.svelte'
  import PersonDetail from './PersonDetail.svelte'

  let q = $state('')
  let query = $state('')
  // Each list has its own order, the newest first and then the best
  // fit, which the app keeps, so there is no order to pick (Tim, 6
  // December 2026). People opens on New.
  let filter = $state<PeopleFilter>(PeopleFilter.FilterNew)
  let reload = $state(0)

  const people = new Load<Person[]>()
  // How many each filter shows, so an empty filter never hides the rest.
  let counts = $state<PeopleList['counts'] | null>(null)

  $effect(() => {
    document.title = 'People · Speaker Trail'
  })

  // What the search holds when it holds links to LinkedIn profiles, as
  // the app reads them: then the list shows whom they lead to who is here
  // already, and Run turns into Add.
  let links = $state<LinksFound | null>(null)
  // The words links is the answer to, so Enter waits for the answer to
  // its own words.
  let linksFor = $state<string | null>(null)

  // Whom Judge judges on the list shown, as Go decides, see JudgeCount.
  let judgeCount = $state<JudgeCount>({ list: PeopleFilter.FilterNew, total: 0, first: 0 })

  // New words show the first filter, left to right, that has someone,
  // when the one Tim picked has nobody, rather than leaving him on an
  // empty one (Tim, 4 December 2026). The app picks it, see first in
  // docs/api.md. Words after them go back to the one he picked once it
  // has someone again, and so does emptying the search. A filter he
  // picks while searching stays, empty or not, since only new words move
  // him.
  // picks is the filter Tim picked while a search shows another, null
  // while it shows his own. movedFor are the words the filter was last
  // picked for. picked counts his picks, so an answer to words he
  // picked a filter after never moves him.
  let picks = $state<PeopleFilter | null>(null)
  let movedFor = ''
  let pickedFilters = 0
  function pickFilter(f: PeopleFilter) {
    picks = null
    pickedFilters++
    filter = f
  }
  // setQuery sets the words, and an emptied search goes back to the
  // filter Tim picked, with one call for both.
  function setQuery(v: string) {
    if (!v.trim()) {
      movedFor = ''
      if (picks) filter = picks
      picks = null
    }
    // An Enter waits only for the answer to its own words, never for
    // those typed after.
    if (entered !== null && v !== entered) entered = null
    query = v
  }

  // The list as last asked for, so moving to the filter an answer is of
  // does not ask for it again.
  let asked = ''
  const key = (p: { q: string; filter: PeopleFilter }) => JSON.stringify([p.q, p.filter, reload])

  const fetchPeople = (params: { q: string; filter: PeopleFilter }) => async () => {
    const fresh = params.q.trim() !== '' && params.q !== movedFor
    const own = picks ?? params.filter
    const before = pickedFilters
    let r: Awaited<ReturnType<typeof api.People>>
    try {
      r = await api.People(fresh ? { ...params, filter: own, first: true } : params)
    } catch (e) {
      // An Enter whose words the app could not read adds nobody later
      // by itself.
      if (params.q === entered) entered = null
      throw e
    }
    if (fresh && params.q === query && before === pickedFilters && !r.links) {
      movedFor = params.q
      picks = r.filter === own ? null : own
      if (r.filter !== filter) {
        asked = key({ ...params, filter: r.filter })
        filter = r.filter
      }
    }
    counts = r.counts
    judgeCount = r.judge
    // An answer to a search since changed says nothing of this one.
    if (params.q === query) {
      links = r.links
      linksFor = params.q
    }
    return r.people
  }

  $effect(() => {
    const params = { q: query, filter }
    const k = key(params)
    if (k === untrack(() => asked)) return
    asked = k
    people.run(fetchPeople(params))
  })

  // While a run goes, new people come in without a refresh: the list reads
  // again each time the app says the run moved on, and once more when it
  // ends. One read at a time, and one more after it when the run moved
  // meanwhile, so a run that moves faster than the list answers still
  // shows its newest. No clock decides when (#109).
  $effect(() => runWatch.watch())
  let reading = $derived(!!people.data?.some((p) => p.read === 'reading' || p.read === 'waiting'))
  let liveReading = false
  let liveAgain = false
  function live() {
    if (liveReading) {
      liveAgain = true
      return
    }
    liveReading = true
    void people.run(fetchPeople({ q: query, filter }), { quiet: true }).finally(() => {
      liveReading = false
      if (liveAgain) {
        liveAgain = false
        live()
      }
    })
  }
  $effect(() => {
    void runWatch.tick
    void runWatch.ended
    if (!runWatch.run && !runWatch.ended) return
    untrack(live)
  })

  // The language model judges people one after another, Judge here or
  // whom a run found, and each verdict shows as it comes: the list reads
  // again, quietly, and the row it judges now holds the beam.
  $effect(() => judgeWatch.watch())
  let judgeJob = $derived(judging(judgeWatch.job) ? judgeWatch.job : null)
  let judgedAt = judgeWatch.judged
  $effect(() => {
    if (judgeWatch.judged === judgedAt) return
    judgedAt = judgeWatch.judged
    untrack(() => people.run(fetchPeople({ q: query, filter }), { quiet: true }))
  })
  // How far it is shows on the button itself, not only in its title.
  // Tim, 5 December 2026: "The overview for the progress is like really
  // bad. I don't know what's happening."
  let judgeLabel = $derived(judgeJob ? (judgeJob.state === 'loading' ? 'Judging' : `Judging ${judgeJob.done} of ${judgeJob.total}`) : 'Judge')
  let judgeTitle = $derived.by(() => {
    const j = judgeJob
    if (j) {
      const left = j.seconds_left !== null ? `, ${fmtLeft(j.seconds_left)}` : ''
      const where = j.from === 'rejected' ? ' under Rejected' : j.from === 'open' ? ' under New' : ''
      return `${j.state === 'loading' ? 'Loading the language model' : `Judging ${j.done} of ${j.total}${where}${left}`}. Click to stop. Whom it judged keeps the verdict`
    }
    // Judge judges the list Tim is on, Rejected under Rejected and New
    // under any other, as Go decides, so its count is of a list he sees.
    // Tim, 8 December 2026, of 191 with 92 under New: "where does the one
    // hundred ninety one come from?" Under Rejected it judges whom the
    // model or the app turned down and the model has not judged on the
    // brief there is now, so a looser one opens them, and the title says
    // why that is fewer than Rejected holds (Tim: "there are 600 people in
    // rejected. Why are only 99 judged?").
    const n = judgeCount.total
    if (judgeCount.list === 'rejected') {
      const whom = `It judges whom the language model or the app turned down on an earlier brief, and whom the age ruled out for the age it reads, never whom you rejected yourself`
      if (!n) return `Nobody under Rejected waits to be judged. ${whom}, once the brief changes`
      return `Have the language model judge ${plural(n, 'person', 'people')} under Rejected again, on the brief as it is now, from the top down. ${whom}. Whom it no longer turns down moves to New. It reads each profile on this Mac, a few seconds each`
    }
    // Judge works whenever someone is open: one pass down the list, whom
    // it judged already among the rest, and the answers add up (Tim, 5
    // December 2026).
    if (!n) return `Nobody under New has a profile to judge. New people are judged after each run`
    const fresh = judgeCount.first && judgeCount.first < n ? `, ${judgeCount.first} of them for the first time` : ''
    return `Have the language model judge ${plural(n, 'person', 'people')}, from the top of New down, once each${fresh}: worth asking, maybe, or not for the podcast, and why. Each judgement adds to the ones before. Whom it turns down, or finds too old or too weak a fit, moves to Rejected. It reads each profile on this Mac, a few seconds each`
  })
  function judgeAct() {
    // From the top of the list as it shows, so the row it judges is where
    // Tim looks (Tim, 2 December 2026).
    void (judgeJob ? judgeWatch.stop() : judgeWatch.start('open', filter))
  }

  // What adding or a pasted profile changed, or Undo and Redo in the Edit
  // menu took back or did again, shows at once.
  // All are read, so all are followed, and only a change after People
  // opened counts.
  const changedAt = runWatch.changed + pasting.changed + undoHistory.changed
  $effect(() => {
    if (runWatch.changed + pasting.changed + undoHistory.changed === changedAt) return
    untrack(() => people.run(fetchPeople({ q: query, filter }), { quiet: true }))
  })

  // People just added from links are marked connected, so they show
  // under Connected, on top as the last connected, the search emptied
  // for them (Tim, 29 November 2026). They may have been dropped on
  // another page.
  $effect(() => {
    if (!runWatch.added) return
    untrack(() => {
      runWatch.added = null
      q = ''
      setQuery('')
      pickFilter(PeopleFilter.FilterConnected)
      reload++
    })
  })

  // The clock the fill of a profile being read follows, between the
  // answers, only while one is.
  let now = $state(Date.now())
  let answeredAt = $state(Date.now())
  $effect(() => {
    void runWatch.tick
    answeredAt = Date.now()
  })
  $effect(() => {
    if (!reading && !runWatch.run) return
    const t = setInterval(() => (now = Date.now()), 500)
    return () => clearInterval(t)
  })

  // Whom the going run brought in, or the one that just ended, by the
  // run the app says brought them, are marked new.
  let shownRun = $derived((runWatch.run ?? runWatch.ended)?.id ?? 0)
  let isNew = (p: Person) => shownRun !== 0 && p.run_id === shownRun

  // The list in the days New divides it into, the people of one day
  // together, in the order the app gave. Other lists and a search are
  // one list, since the app gives no day there. Each keeps its key
  // when a run adds someone to a day above it, so the rows below are not
  // drawn anew and the row in hand keeps the keyboard. The app gives
  // each day once, and a day given again gets a key of its own.
  let groups = $derived.by(() => {
    const out: { key: string; day: number | null | undefined; people: Person[] }[] = []
    const seen = new Map<number | null | undefined, number>()
    for (const p of people.data ?? []) {
      const last = out.at(-1)
      if (last && last.day === p.day) {
        last.people.push(p)
        continue
      }
      const n = seen.get(p.day) ?? 0
      seen.set(p.day, n + 1)
      out.push({ key: `${p.day ?? 'all'}-${n}`, day: p.day, people: [p] })
    }
    return out
  })

  let openId = $derived.by(() => {
    const m = router.match('/app/people/:id')
    return m ? Number(m.id) : null
  })

  // New counts how far a going run is, 3 of 12, its searches and the
  // profiles it reads, as the fill of Stop does, and whom it holds once
  // the run is done (Tim, 22 November 2026, #43). A run that reads the
  // profiles of people added from links is counted on Connected, where
  // they are and where People turned for them, also a search run they
  // joined.
  let count = $derived(runCount(runWatch.run))
  let counted = $derived<PeopleFilter>(runWatch.run?.kind === 'add' || runWatch.run?.progress?.reads_expected ? PeopleFilter.FilterConnected : PeopleFilter.FilterNew)
  let filters = $derived(
    ([
      { value: PeopleFilter.FilterNew, label: 'New' },
      { value: PeopleFilter.FilterConnected, label: 'Connected' },
      { value: PeopleFilter.FilterRejected, label: 'Rejected' },
      { value: PeopleFilter.FilterSnoozed, label: 'Snoozed' },
    ] as { value: PeopleFilter; label: string }[]).map((f) => ({
      ...f,
      count: f.value === counted && count ? `${count.done} of ${count.of}` : counts?.[f.value],
      title: f.value === counted && count ? `${count.done} of ${count.of} searches and profiles of this run are done`
        : f.value === 'new' ? `Everyone not yet connected, rejected or snoozed, the newest first`
        : f.value === 'connected' ? 'Whom you connected with, the last first'
        : f.value === 'rejected' ? 'Whose profile you, the language model or the app rejected, the last first'
        : f.value === 'snoozed' ? 'People you snoozed until you are ready for them, the last snoozed first. Each comes back to New on its day' : undefined,
    })),
  )

  // The run is started and stopped here, where its people show up. While
  // the search holds links, the same button adds them: Add for profiles
  // new to the app, Open for the one person a link leads to who is here,
  // greyed out for a link that leads to nobody. Enter does the same.
  let going = $derived(runWatch.run)
  let linked = $derived(links && query === q ? links : null)
  let mode = $derived<'run' | LinkAct>(linked ? linked.act : 'run')
  let runLabel = $derived(
    runWatch.busy === 'adding' ? 'Adding' : mode === 'add' ? (linked!.new > 1 ? `Add ${linked!.new}` : 'Add') : mode === 'open' ? 'Open' : mode === 'none' ? 'Add'
      : runWatch.busy === 'starting' ? 'Starting' : runWatch.busy === 'stopping' ? 'Stopping' : going ? 'Stop' : 'Run',
  )
  let runTitle = $derived.by(() => {
    if (mode === 'add') return `Add ${linked!.new > 1 ? `these ${linked!.new} people` : 'this person'}, marked connected, and read ${linked!.new > 1 ? 'their profiles' : 'the profile'} from Exa${going ? ' in this run' : ''}`
    if (mode === 'open') return 'Open this person, marked connected'
    if (mode === 'none') return linked!.here.length ? 'Everyone these links lead to is here already' : "Not a link to a person's LinkedIn profile, like linkedin.com/in/name"
    if (going) return `${runSays(going, now, answeredAt)}. Stop this run: what is running finishes, the rest waits for the next run`
    const took = runWatch.took === null ? '' : `. Takes ${fmtAbout(runWatch.took)}, as the last runs did`
    return `Run the due searches now, and new ones in more cities when few are due${took}`
  })
  function act() {
    if (mode === 'add' || mode === 'open') void runWatch.add(q)
    else if (mode === 'run') void (going ? runWatch.stop() : runWatch.start())
  }
  // Enter in the search does what the button says, once the app has said
  // what the search holds. Words are only a search.
  let entered = $state<string | null>(null)
  function enter(v: string) {
    entered = v
  }
  $effect(() => {
    // Loading alone does not say the answer is in: a list read again
    // quietly meanwhile, after a run or a verdict, is not loading (CI on
    // #189, 6 December 2026).
    if (entered === null || people.loading || query !== entered || linksFor !== entered) return
    const v = entered
    untrack(() => {
      entered = null
      if (links && (links.act === 'add' || links.act === 'open')) void runWatch.add(v)
    })
  })

  // What is pasted on People, not into a field, goes into the search,
  // links above all. A LinkedIn page copied in Chrome never gets here:
  // the window takes it anywhere and opens whose it is, see
  // paste.svelte.ts.
  function paste(e: ClipboardEvent) {
    if (e.defaultPrevented || typing()) return
    const text = e.clipboardData?.getData('text/plain')?.trim() ?? ''
    if (!text) return
    e.preventDefault()
    q = text
    query = text
    document.querySelector<HTMLInputElement>('.list-pane .search input')?.focus()
  }

  // Where a word of the search was found that the row does not show,
  // see docs/api.md. Go never sends a match without where, the
  // generator's type names the empty one all the same.
  const MATCH_IN: Record<MatchIn, string> = { '': '', roles: 'Roles', notes: 'Notes', profile: 'Profile' }
  const MATCH_TITLE: Record<MatchIn, string> = { '': '', roles: 'the roles they hold now', notes: 'your notes', profile: 'the profile' }

  const age = (p: Person) => p.linkedin?.age ?? null
  // A person's second line, the way a search has one: what they do,
  // where, and about how old, each only when known. Someone added from a
  // link says where reading their profile stands until it is read.
  // Why an open person has no verdict, see not_judged (Tim, 4 December
  // 2026: "Why is then there no label").
  const NO_TEXT = 'Not judged: the app has no profile text of them yet. A profile search that finds them again brings it, or open their profile in Chrome, copy all of the page with ⌘A and ⌘C, and paste it on them with ⌘V'
  function line(p: Person) {
    if (p.read === 'reading') return `Reading the profile from Exa · ${p.read_ms ? fmtLeft((p.read_ms - (now - new Date(p.read_since!).getTime())) / 1000) : 'measuring the time left'}`
    if (p.read === 'waiting') return 'Waits its turn in this run'
    if (p.read === 'next') return p.read_error ? `Read on the next run. ${p.read_error}` : 'Read on the next run'
    if (p.read === 'not_indexed') return PASTE_LINE
    if (p.read === 'failed') return p.read_error || 'The profile could not be read'
    const a = age(p)
    return [p.headline || 'No headline yet', p.city, a ? `${p.linkedin?.age_at_least ? 'at least' : 'about'} ${a}` : ''].filter(Boolean).join(' · ')
  }
  // How far the read of a profile is, from how long reads took before,
  // never quite full until it is done, or -1 while that is not known.
  function readFill(p: Person): number {
    if (!p.read_ms || !p.read_since) return -1
    return Math.min(0.95, Math.max(0, (now - new Date(p.read_since).getTime()) / p.read_ms))
  }

  // Wide enough for the list and the person beside it, like Mail. Below
  // that the person stands over the list, in the same place and look.
  // It is one person either way, which only changes place when the
  // window crosses 1000 px: it never closes, opens or animates then, and
  // keeps the caret, what was typed and how far it was scrolled (Tim, 6
  // December 2026). Only opening and closing it moves it in or out.
  // Known from the first frame, so a person opened by its link at full
  // width is never first drawn as a sheet.
  const WIDE = '(min-width: 1000px)'
  let wide = $state(typeof window !== 'undefined' && window.matchMedia(WIDE).matches)
  const reduced = typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
  $effect(() => {
    const mq = window.matchMedia(WIDE)
    wide = mq.matches
    const on = () => (wide = mq.matches)
    mq.addEventListener('change', on)
    return () => mq.removeEventListener('change', on)
  })

  // The arrow keys go up and down the list and Escape puts the person away,
  // the way Mail and Finder do, unless a field has the keyboard.
  function keydown(e: KeyboardEvent) {
    if (!pageKey(e)) return
    const t = e.target as HTMLElement | null
    if (e.key === 'Escape' && !covers && openId !== null) {
      e.preventDefault()
      navigate('/app/people')
      return
    }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    const list = people.data
    if (!list?.length) return
    e.preventDefault()
    const at = list.findIndex((p) => p.id === openId)
    // The person open may have just left the list, connected or
    // rejected. Down goes to whom took their place, up to whom stood
    // above them.
    const left = at < 0 && gone?.id === openId ? gone.at : -1
    const step = e.key === 'ArrowDown' ? 1 : -1
    const next = at >= 0 ? at + step : left >= 0 ? (step > 0 ? left : left - 1) : 0
    const to = Math.max(0, Math.min(list.length - 1, next))
    // The keyboard goes with the person, so a row the pointer clicked
    // does not stay marked as the one in hand.
    show(list[to].id, { replace: at >= 0 || left >= 0, focus: !!t?.closest('.prow') })
  }

  // Opens a person from the list and scrolls their row into view, once
  // it is drawn as chosen.
  function show(id: number, how: { replace: boolean; focus?: boolean }) {
    navigate(`/app/people/${id}`, { replace: how.replace })
    requestAnimationFrame(() => {
      const row = document.getElementById(`person-row-${id}`)
      row?.scrollIntoView({ block: 'nearest' })
      if (how.focus) row?.focus({ preventScroll: true })
    })
  }

  // The person beside the list takes a share of the window that Tim sets
  // by dragging its edge. It snaps to steps of 5 %, so it lands on 40 %
  // or 50 % rather than anywhere near them. Each pane keeps room for its
  // words, so the steps on offer depend on how wide the window is. Closed,
  // the person takes nothing and the list has the whole width.
  const STEP = 0.05
  const SHARE_KEY = 'people.detail-share'
  let width = $state(0)
  let share = $state(readShare())
  let dragging = $state(false)
  function readShare(): number {
    try {
      const v = Number(localStorage.getItem(SHARE_KEY))
      return v > 0 && v < 1 ? v : 0.45
    } catch {
      return 0.45
    }
  }
  // The smallest and largest share that leave the person 360 px and the
  // list 480 px, room for its columns, between a quarter and three
  // quarters of the width.
  let least = $derived(Math.min(0.75, Math.ceil(Math.max(0.25, 360 / (width || 1)) / STEP - 1e-6) * STEP))
  let most = $derived(Math.max(least, Math.floor(Math.min(0.75, 1 - 480 / (width || 1)) / STEP + 1e-6) * STEP))
  let shown = $derived(Math.min(most, Math.max(least, share)))
  let percent = $derived(Math.round(shown * 100))

  function setShare(v: number) {
    share = Math.min(most, Math.max(least, Math.round(v / STEP) * STEP))
    try {
      localStorage.setItem(SHARE_KEY, String(share))
    } catch {
      // A private window keeps the width for this visit only.
    }
  }

  // Beside the list the person grows in from the right edge and shrinks
  // back into it, and the list gives way beside it the whole time, so
  // both move together and nothing jumps at either end. A row has the
  // same lines at any width, so the list only narrows. The person's words
  // keep their final width meanwhile and slide in rather than wrap anew
  // on every frame. Over the list the person slides in from the right
  // and goes at once, as a sheet does. Both play only as the person opens
  // or closes, never as the window crosses 1000 px, see wide.
  function grow(node: HTMLElement) {
    if (!wide) return { duration: reduced ? 0 : 260, easing: cubicOut, css: (t: number) => `transform: translateX(${(1 - t) * 48}px); opacity: ${t}` }
    const w = node.getBoundingClientRect().width
    return { duration: reduced ? 0 : 220, easing: cubicOut, css: (t: number) => `flex-basis: ${t * w}px; overflow: hidden; --pane-w: ${w}px` }
  }
  function shrink(node: HTMLElement) {
    return wide ? grow(node) : { duration: 0 }
  }

  // Covering the whole list the person is a sheet, lib/sheet.ts, which
  // Sheet.svelte shares: it has the keyboard as it opens and as the window
  // narrows under it, Tab stays inside it, Escape closes it, and the page
  // under it neither scrolls nor takes keys. Closed or widened, the
  // keyboard goes back where it was, or else to the person's row.
  let pane = $state<HTMLElement>()

  // The next person is drawn anew, so they start at the top, and over the
  // list with the keyboard in the sheet.
  let first = true
  function fresh(_: HTMLElement) {
    if (first) {
      first = false
      return
    }
    if (covers && pane && !pane.contains(document.activeElement)) pane.focus({ preventScroll: true })
  }

  let peopleEl = $state<HTMLElement>()
  // Below 1000 px the person keeps the width it last had beside the list
  // and stands over the list, until People is no wider than that, see
  // .detail-pane.over. A window that opens narrow gives it the share it
  // would have at 1000 px. Only while it covers the whole list does it
  // hold the keyboard, as a sheet does, since then nothing of the list is
  // there to take a key, see lib/sheet.ts.
  let widePx = $state(0)
  $effect(() => {
    if (wide && width) widePx = Math.round(shown * width)
  })
  let overPx = $derived(Math.min(width, widePx || Math.round(Math.min(0.45, share) * 956)))
  let covers = $derived(!wide && overPx >= width)
  function startDrag(e: PointerEvent) {
    if (e.button !== 0) return
    e.preventDefault()
    const edge = e.currentTarget as HTMLElement
    edge.setPointerCapture(e.pointerId)
    dragging = true
    const move = (ev: PointerEvent) => {
      const r = peopleEl?.getBoundingClientRect()
      if (r) setShare((r.right - ev.clientX) / r.width)
    }
    const end = () => {
      dragging = false
      edge.removeEventListener('pointermove', move)
      edge.removeEventListener('pointerup', end)
      edge.removeEventListener('pointercancel', end)
    }
    edge.addEventListener('pointermove', move)
    edge.addEventListener('pointerup', end)
    edge.addEventListener('pointercancel', end)
  }

  // The edge answers the keyboard too: the arrows move it a step, Home and
  // End to the ends.
  function edgeKey(e: KeyboardEvent) {
    const to = { ArrowLeft: shown + STEP, ArrowRight: shown - STEP, Home: most, End: least }[e.key]
    if (to === undefined) return
    e.preventDefault()
    setShare(to)
  }

  // What an empty list says: why nobody is here, and whom the other
  // filters hold. Under New that may be someone connected or rejected,
  // whom a search by name finds only under Connected or Rejected. show
  // is the filter its button leads to.
  const PRESS_RUN = 'Press Run. Each search asks for LinkedIn profiles and keeps the people in NRW who run their own business.'
  let empty = $derived.by((): { title: string; text: string; show?: PeopleFilter } => {
    if (linked) {
      if (linked.new) return { title: 'Not in the app yet', text: `${linked.new > 1 ? `${linked.new} people` : 'This person'} ${linked.new > 1 ? 'are' : 'is'} new to the app. Press Add or Enter to add them, marked connected.` }
      return { title: "Not a person's profile", text: 'Only a link to a LinkedIn profile, like linkedin.com/in/name, adds someone.' }
    }
    const open = counts?.new ?? 0
    const connected = counts?.connected ?? 0
    const rejected = counts?.rejected ?? 0
    const snoozed = counts?.snoozed ?? 0
    const found = query ? 'match this search' : 'found'
    if (filter === 'connected') {
      return { title: 'Nobody connected yet', text: open ? `${plural(open, 'person', 'people')} ${found}, none of them connected yet.` : query ? 'Nobody matches this search.' : PRESS_RUN }
    }
    if (filter === 'snoozed') {
      return { title: 'Nobody snoozed', text: query ? 'Nobody you snoozed matches this search.' : 'People you snoozed until you are ready for them wait here, each until its day.' }
    }
    if (filter === 'rejected') {
      return { title: 'Nobody rejected', text: query ? 'Nobody whose profile you rejected matches this search.' : 'People whose LinkedIn profile you said is not them show here.' }
    }
    const matches = (n: number) => (n === 1 ? 'matches' : 'match')
    if (snoozed && query && !connected && !rejected) return { title: 'Only under Snoozed', text: `${plural(snoozed, 'person', 'people')} you snoozed ${matches(snoozed)} this search.`, show: PeopleFilter.FilterSnoozed }
    if (snoozed && !query && !open) return { title: 'Nobody left to go through', text: `${plural(snoozed, 'person', 'people')} snoozed until later. Press Run to find more.`, show: PeopleFilter.FilterSnoozed }
    if (connected && rejected && query) return { title: 'Only under Connected and Rejected', text: `${plural(connected, 'person', 'people')} you connected with and ${rejected} whose profile you rejected match this search.`, show: PeopleFilter.FilterConnected }
    if (connected && query) return { title: 'Only under Connected', text: `${plural(connected, 'person', 'people')} you connected with ${matches(connected)} this search.`, show: PeopleFilter.FilterConnected }
    if (rejected && query) return { title: 'Only under Rejected', text: `${plural(rejected, 'person', 'people')} whose profile you rejected ${matches(rejected)} this search.`, show: PeopleFilter.FilterRejected }
    if (connected || rejected) return { title: 'Nobody left to go through', text: 'Everyone found is connected or rejected. Press Run to find more.', show: connected ? PeopleFilter.FilterConnected : PeopleFilter.FilterRejected }
    return { title: query ? 'No match' : 'Nobody found yet', text: query ? 'Nobody matches this search.' : PRESS_RUN }
  })

  // Someone connected is only under Connected, and someone whose profile
  // was rejected only under Rejected, so once the app took it the list
  // reads again: they leave New, or come back when taken
  // back, and the counts follow. Where they stood is kept, so the arrow
  // keys go on from there.
  let gone = $state<{ id: number; at: number; name: string } | null>(null)
  // After a reject the list opens whom it shows next, once it read
  // again, see below, and tells the person whether they left.
  let after = $state<{ id: number; at: number; answers: number; list: string; done: (left: boolean) => void } | null>(null)
  const listKey = () => JSON.stringify([query, filter])
  function moved(next = false): Promise<boolean> {
    const at = people.data?.findIndex((x) => x.id === openId) ?? -1
    if (openId !== null && at >= 0) gone = { id: openId, at, name: people.data![at].name }
    after?.done(false)
    let done: (left: boolean) => void = () => {}
    const left = new Promise<boolean>((d) => (done = d))
    after = next && openId !== null && at >= 0 ? { id: openId, at, answers: people.answers, list: listKey(), done } : null
    if (!after) done(false)
    people.run(fetchPeople({ q: query, filter }), { quiet: true })
    return left
  }

  // Once the list read again after a reject, whoever took the person's
  // place opens, or the one above when they were last, the neighbour the
  // arrow keys pick, chosen and scrolled to, so Tim goes on without a
  // click (Tim, 2 December 2026, #155). With nobody left the person
  // closes. A rejected person still in the list, as under Connected,
  // stays open, and so does another person Tim opened meanwhile. Any
  // answer to the same list counts, since an older call's is never
  // shown once the list asked again. Another search, order or filter
  // meanwhile is another list, where the place says nothing. A list the
  // app could not read keeps the person open.
  //
  // The next person is read before they open and handed over, so they
  // open drawn, with no skeleton between the two, which flickered (Tim,
  // 4 December 2026). Should that read fail, they open and read again.
  let handed = $state<Detail | null>(null)
  $effect(() => {
    const n = people.answers
    const failed = people.error
    if (!after || (n === after.answers && !failed)) return
    untrack(() => {
      const { id, at, answers, list: was, done } = after!
      after = null
      const list = people.data ?? []
      if (n === answers || listKey() !== was || openId !== id || list.some((x) => x.id === id)) return done(false)
      if (!list.length) {
        navigate('/app/people', { replace: true })
        return done(true)
      }
      const to = list[Math.min(at, list.length - 1)].id
      api.Person(to).then((p) => p, () => null).then((p) => {
        // Tim opened someone else while the next person was read.
        if (openId !== id) return done(false)
        handed = p
        show(to, { replace: true })
        done(true)
        // Handed over once, when they open. Kept, it would come back
        // stale were the person drawn again, without a note saved since.
        void tick().then(() => (handed = null))
      })
    })
  })

  // The open person's name, from the person once loaded, and from the
  // list until then. A person can be open who is not in the list shown.
  let named = $state<{ id: number; name: string } | null>(null)
  let openName = $derived(
    openId === null ? '' : named?.id === openId ? named.name
      : (people.data?.find((x) => x.id === openId)?.name ?? (gone?.id === openId ? gone.name : '')),
  )
</script>

<svelte:window onkeydown={keydown} />
<svelte:document onpaste={paste} />

<div class={['people', { wide, open: wide && openId !== null, dragging }]} bind:this={peopleEl} bind:clientWidth={width}
  style:--detail-w="{percent}%" style:--over-w="{overPx}px">
  <section class="list-pane" aria-label="People">
    <div class="controls">
      <div class="toolbar tight">
        <SearchInput bind:value={q} placeholder="Search or paste LinkedIn links" label="Search people" title="Search names, work, profiles and your notes, or paste LinkedIn links" onsearch={setQuery} onenter={enter} />
        <button class={['btn start', { soft: !going || mode !== 'run' }]} type="button" onclick={act}
          disabled={runWatch.busy !== '' || mode === 'none'}
          title={runTitle} aria-label={runLabel}>
          {#if runWatch.working}<Busy fraction={runShare(going)} />{/if}
          <Icon name={mode === 'add' || mode === 'none' ? 'plus' : mode === 'open' ? 'chevron' : going ? 'stop' : 'run'} />{runLabel}
        </button>
        <button class="btn judge" type="button" onclick={judgeAct} disabled={judgeWatch.busy || (!judgeJob && !judgeCount.total)}
          title={judgeTitle} aria-label={judgeLabel}>
          {#if judgeJob}<Busy fraction={judgeJob.fraction} />{/if}
          <Icon name="judge" />{judgeLabel}
        </button>
      </div>
      <ProblemNote of={runWatch.problem} />
      <ProblemNote of={judgeWatch.problem} />
      <div class="segmented filters" role="group" aria-label="Show">
        {#each filters as f (f.value)}
          <button type="button" aria-pressed={filter === f.value} onclick={() => pickFilter(f.value)} title={f.title}>
            {f.label}{#if f.count !== undefined}<span class="n">{f.count}</span>{/if}
          </button>
        {/each}
      </div>
    </div>

    <div class="rows-wrap">
      {#if people.error && !people.data}
        <EmptyState icon="alert" tone="bad" title="Could not load people" text={people.error}>
          <button class="btn" type="button" onclick={() => reload++}><Icon name="refresh" />Try again</button>
        </EmptyState>
      {:else if !people.data}
        <Skeleton count={7} />
      {:else if !people.data.length}
        <EmptyState
          icon="people"
          title={empty.title}
          text={empty.text}>
          {#if empty.show}
            {const show = $derived(empty.show)}
            <button class="btn" type="button" onclick={() => pickFilter(show)}>Show under {filters.find((f) => f.value === show)?.label}</button>
          {:else if query || filter !== 'new'}
            <button class="btn" type="button" onclick={() => ((q = ''), setQuery(''), pickFilter(PeopleFilter.FilterNew))}>Show New</button>
          {/if}
        </EmptyState>
      {:else}
        <!-- Under New the days come one under another, the last 24 hours
             on top, each a list of its own under a line that says how
             many days ago they came in (Tim, 6 December 2026). -->
        {#each groups as g (g.key)}
          {#if g.day}
            <div class="day" role="separator" aria-label="{plural(g.day, 'day')} ago" title="Found {g.day === 1 ? '24 to 48 hours' : `${g.day} to ${g.day + 1} days`} ago">{plural(g.day, 'day')}</div>
          {/if}
          <ul class={['list rows', { stale: people.loading }]} data-personal aria-label="{plural(g.people.length, 'person', 'people')}">
            {#each g.people as p (p.id)}
              <li>
                <a class={['prow', { reading: p.read === 'reading' || judgeJob?.person_id === p.id }]} id="person-row-{p.id}" href="/app/people/{p.id}" aria-current={openId === p.id ? 'true' : undefined}>
                  {#if p.read === 'reading'}<Busy fraction={readFill(p)} />{:else if judgeJob?.person_id === p.id}<Busy />{/if}
                  <span class="who">
                    <b class="ellipsis">{p.name}</b>
                    {#if isNew(p)}<span class="dot new" title="Came in with this run"></span><span class="sr-only">, new</span>{/if}
                    </span>
                  {#if !p.read}<span class="fit {p.fit_level} num" title="Fit {p.fit_score} of 100. The person says why"><span class="sr-only">, fit </span>{p.fit_score}</span>{/if}
                  <span class={['ellipsis sub', { bad: p.read === 'not_indexed' || p.read === 'failed' }]} title={p.read === 'not_indexed' ? PASTE_HINT : p.read ? line(p) : p.match ? `Found in ${MATCH_TITLE[p.match.in]}: ${p.match.before}${p.match.hit}${p.match.after}` : age(p) ? (p.linkedin?.age_from_model ? 'The language model estimated the age from the LinkedIn profile' : p.linkedin?.age_at_least ? 'The LinkedIn profile shows only how old they are at least, so they may well be older' : 'The age is a guess from the LinkedIn profile') : undefined}>{#if p.connected && !p.read}<span class="connected">Connected</span>{' · '}{:else if p.snoozed_until && !p.read}<span class="snoozed" title="Snoozed until {fmtUntil(p.snoozed_until, true)}">Until {fmtUntil(p.snoozed_until)}</span>{' · '}{:else if p.back && !p.read}<span class="back">Back from snooze</span>{' · '}{:else if p.back_from_rejected && !p.read}<span class="back">Back from Rejected</span>{' · '}{/if}{#if p.judgement && !p.read}<span class="verdict {p.judgement.verdict}" title={verdictTitle(p.judgement, p.rejected_because)}>{p.judgement.label}</span>{' · '}{:else if p.not_judged && !p.read}<span class="verdict none" title={p.rejected_because ? `${NO_TEXT}. Rejected automatically: ${p.rejected_because}` : NO_TEXT}>Not judged</span>{' · '}{:else if p.rejected_because && !p.read}<span class="verdict none" title="Rejected automatically: {p.rejected_because}. Judge under Rejected has the language model estimate their age">Not judged</span>{' · '}{/if}{#if p.match && !p.read}{MATCH_IN[p.match.in]}: {p.match.before}<mark>{p.match.hit}</mark>{p.match.after}{:else}{line(p)}{/if}</span>
                </a>
              </li>
            {/each}
          </ul>
        {/each}
      {/if}
    </div>
  </section>

  <!-- One person, open or not, beside the list in a wide window and over
       it in a narrow one, so crossing 1000 px only moves it, see wide.
       The next person after a reject opens in it, without opening it
       again. -->
  {#if openId !== null}
    <section class={['detail-pane', { over: !wide, sheet: covers }]} in:grow out:shrink bind:this={pane}
      {@attach fromAction(sheet, () => ({ on: covers, close: () => navigate('/app/people'), home: openId !== null ? `person-row-${openId}` : undefined }))}
      role={covers ? 'dialog' : undefined} aria-modal={covers ? 'true' : undefined}
      aria-label={covers ? openName || 'Person' : 'Person'} data-personal={covers ? '' : undefined}>
      {#if wide}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
        <div class="edge" role="separator" aria-orientation="vertical" aria-label="Width of the person"
          aria-valuemin={Math.round(least * 100)} aria-valuemax={Math.round(most * 100)} aria-valuenow={percent} aria-valuetext="{percent} % of the window"
          tabindex="0" title="Drag to make the person wider or narrower. It snaps to steps of 5 %. Double-click for 45 %"
          onpointerdown={startDrag} onkeydown={edgeKey} ondblclick={() => setShare(0.45)}>
          {#if dragging}<span class="share">{percent} %</span>{/if}
        </div>
      {/if}
      <!-- The name and the cross stand in the row the list's controls
           stand in, the same height, the cross's glyph on the edge of the
           person under it. Tim asked for the name there on 21 November
           2026, so the person starts with what he does. -->
      <div class="detail-top">
        <h2 class="person-name ellipsis" data-personal title={openName}>{openName}</h2>
        <button class="btn quiet icon flush-end" type="button" onclick={() => navigate('/app/people')} aria-label="Close" title="Close (Esc)"><Icon name="close" /></button>
      </div>
      <div class="detail-body">
        {#key openId}
          <div class="one" {@attach fromAction(fresh)}>
            <PersonDetail id={openId} initial={handed ?? undefined} onmoved={moved} onname={(id, name) => (named = { id, name })} />
          </div>
        {/key}
      </div>
    </section>
  {/if}
</div>

<style>
  /* The list on the left and the person on the right, each a pane of its
     own that scrolls by itself, the way Mail is laid out. */
  .people { display: flex; height: 100%; min-width: 0; overflow: hidden; }
  /* "Judging 12 of 104" in tabular figures, so the button keeps its
     width while the count rises. */
  .btn.judge { font-variant-numeric: tabular-nums; }
  .list-pane, .detail-pane { min-width: 0; height: 100%; overflow-y: auto; overscroll-behavior: contain; display: flex; flex-direction: column; }
  /* A pane that scrolls holds what is placed absolutely in it, like a
     row's words for a screen reader. Without a position of its own those
     belong to the main area round it, which then grows as long as the
     whole list and scrolls the page away, issue #77. */
  .list-pane, .detail-body { position: relative; }
  .list-pane { flex: 1 1 0; }
  /* The person comes in from the right and takes its share of the width.
     Closed, it is not there at all. */
  /* The person scrolls, not the pane, so the edge can reach out over the
     list a little and still be caught. */
  .detail-pane { flex: 0 0 var(--detail-w); position: relative; overflow: visible; border-left: 1px solid var(--line); background: var(--surface); }
  /* Below 1000 px the same person stands over the list instead of
     beside it, and nothing else changes: the same place under the title
     bar, the same look, the same width it had beside the list. Only the
     list goes under it, and the sidebar still opens over both (Tim, 6
     December 2026). Where People is narrower, the person takes all of it. */
  .people { position: relative; }
  .detail-pane.over { position: absolute; top: 0; right: 0; bottom: 0; z-index: 2; width: var(--over-w); outline: none; }
  /* The person stands in the body as if nothing were around it. */
  .one { display: contents; }
  /* The person scrolls in it, under the buttons and the notes, see .rest
     in PersonDetail. */
  .detail-body { flex: 1 1 auto; min-height: 0; display: flex; flex-direction: column; }
  .detail-top, .detail-body { min-width: var(--pane-w, 0); }
  .dragging, .dragging * { cursor: col-resize !important; user-select: none; }
  /* The edge to drag: wider than the line it sits on, so it is easy to
     catch, and lit while it is held or has the keyboard. */
  .edge {
    position: absolute; z-index: 3; top: 0; bottom: 0; left: -5px; width: 9px; cursor: col-resize; touch-action: none;
    --wails-draggable: no-drag;
  }
  .edge::after {
    content: ""; position: absolute; top: 0; bottom: 0; left: 3px; width: 3px; border-radius: 2px; background: transparent;
    transition: background .15s;
  }
  .edge:hover::after { background: var(--line-strong); }
  .dragging .edge::after, .edge:focus-visible::after { background: var(--accent); }
  .share {
    position: absolute; top: 14px; left: 14px; padding: 3px 8px; border-radius: 6px; white-space: nowrap;
    background: var(--accent); color: var(--accent-ink); font-size: 12px; font-weight: 600; font-variant-numeric: tabular-nums;
  }
  /* People reads like Searches and Settings: the same centred column,
     the controls over a list of rows, each a name over one line
     of what is known. The column is the same with a person open or not,
     only narrower when the list is, so nothing moves when one opens. */
  .list-pane { --x: max(var(--pad), calc((100% - var(--col-w)) / 2)); }
  /* The first name stands --gap-page under the filters, as the person's
     first line does beside it, so the row's own --row-pad is left out. */
  .controls { display: grid; gap: var(--gap-control); padding: var(--gap-page) var(--x) calc(var(--gap-page) - var(--row-pad)); }
  /* The filters stand in one row, each at least as wide as its words
     and as even as the room allows. Where the row runs out of room, as
     beside a person open at half the window or at 390 px, it scrolls
     sideways inside itself and Snoozed, at the right end, goes out of
     sight first (Tim, 29 November 2026). The page never scrolls
     sideways. */
  .filters {
    display: grid; grid-auto-flow: column; grid-auto-columns: minmax(max-content, 1fr); width: 100%;
    overflow-x: auto; overscroll-behavior-x: contain; scrollbar-width: none;
  }
  .filters::-webkit-scrollbar { display: none; }
  .filters .n { margin-left: 6px; font-weight: 500; font-variant-numeric: tabular-nums; }
  .controls .toolbar { flex-wrap: nowrap; }
  .controls .toolbar > :global(.search) { flex: 1 1 0; }
  /* A phone-wide window gives the search field a line of its own, and
     the order and Run follow on the next, each as wide as its words. */
  @media (max-width: 520px) {
    .controls .toolbar { flex-wrap: wrap; }
    .controls .toolbar > :global(.search) { flex: 1 1 100%; }
  }
  /* Under the list the page's inset, so a list that fits never scrolls,
     issue #77. */
  .rows-wrap { padding: 0 var(--x) var(--gap-page); display: grid; }
  .stale { opacity: .6; transition: opacity .2s; }
  /* The line between one day and the next under New: the list ends, the
     days stand in the middle of a hairline, and the next list starts.
     It stands --gap-page from the filters or the words over it and from
     the name under it, so the first line under the filters and every line
     between two days sit alike, the hairline in the middle (Tim, 7
     December 2026). The rows' own --row-pad is a part of that. */
  .day {
    display: flex; align-items: center; gap: var(--gap-control); margin: calc(var(--gap-page) - var(--row-pad)) var(--row-in);
    color: var(--ink-3); font-size: 12px; font-weight: 600; font-variant-numeric: tabular-nums; white-space: nowrap;
  }
  .day:first-child { margin-top: var(--row-pad); }
  .day::before, .day::after { content: ""; flex: 1; border-top: var(--line-w) solid var(--line); }
  /* The rows stand --gap-inset apart, as the pages in the sidebar do, so
     the one under the pointer never touches the one open. No hairline
     between them, the two lines of a row hold together by themselves. */
  .rows { display: grid; gap: var(--gap-inset); }
  .rows > li { min-width: 0; margin: 0; }
  .rows > li::before { content: none; }
  /* The name over its line, and at the right end, in the middle of the
     two, the fit. */
  .prow {
    display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 1px 0; padding: var(--row-pad) var(--row-in);
    border-radius: 8px; color: inherit; text-decoration: none; min-width: 0;
  }
  .who, .prow > .sub { grid-column: 1; }
  /* A profile being read fills its row the way a clip being worked on
     fills its card in FrameFairy, several rows at once. The row holds the
     beam, see Busy, inside its own edge. */
  .prow.reading { position: relative; isolation: isolate; --beam-edge: 0px; }
  .prow:hover { background: var(--hover); text-decoration: none; }
  .prow:active { background: var(--press); }
  .prow[aria-current="true"] { background: var(--chosen); }
  .prow[aria-current="true"]:hover { background: var(--chosen-hover); }
  .prow[aria-current="true"]:active { background: var(--chosen-press); }
  /* The person open is marked already, the keyboard on it adds nothing. */
  .prow[aria-current="true"]:focus-visible { background-image: none; outline: none; }
  .who { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .who b { font-weight: 600; }
  /* A badge, so the ones worth opening are seen running down the list
     before a number is read: the accent for a strong fit, its quiet
     sibling for a fair one and nothing round the rest. The app says which
     it is, see rubric.LevelOf. */
  .prow .fit {
    grid-area: 1 / 2 / 3; align-self: center; margin-left: 12px; min-width: 34px; height: 22px; padding: 0 6px; border-radius: 6px;
    text-align: center; font-size: 13px; font-weight: 600; line-height: 22px; color: var(--ink-3);
  }
  .prow .fit.strong { background: var(--accent); color: var(--accent-ink); }
  .prow .fit.fair { background: var(--soft); color: var(--chosen-ink); }
  /* On the tint of the open row, and of one pressed, the quiet ones take a
     step up, or they would go under in it. */
  .prow[aria-current="true"] .fit.fair { background: color-mix(in srgb, var(--chosen-ink) 16%, var(--chosen)); }
  .prow:is([aria-current="true"], :active) .fit.weak { color: var(--ink-2); }
  /* A phone-wide row has no room to spare beside its line, so there the
     badge stands on the name's row alone. */
  @media (max-width: 520px) {
    .prow > .sub { grid-column: 1 / -1; }
    .prow .fit { grid-row: 1; }
  }
  .dot.new { width: 7px; height: 7px; background: var(--accent); }
  .sub { font-size: 13px; color: var(--ink-2); font-variant-numeric: tabular-nums; }
  .connected { color: var(--good); font-weight: 600; }
  /* Whom Tim snoozed says when they come back, and once back says so in
     the accent, like the dot of someone new. */
  .snoozed { color: var(--ink); font-weight: 600; }
  .back { color: var(--link); font-weight: 600; }
  /* The language model's verdict leads the line, in the colour of a
     tick, of a cross, or of the line itself for maybe. */
  .verdict { font-weight: 600; }
  .verdict.ask { color: var(--good); }
  .verdict.no { color: var(--bad-ink); }
  .sub.bad { color: var(--bad-ink); }
  /* The word of the search where the profile or the notes have it, in
     the weight of the name, never a colour of its own. */
  .sub mark { background: none; color: var(--ink); font-weight: 600; }
  /* Over the fill the line takes the colour of the name, so it reads as
     well as the name does, see walks/bridge/look.mjs. */
  .reading .sub { color: var(--ink); }
  /* The person mirrors the list beside it: the same inset at the sides
     and over the top, the name and the cross on the row of the search
     field, and the person's buttons on the row of the filter, a
     --gap-control under it, see walks/bridge/look.mjs. Wider than its column,
     the person stands in the middle, as the list does. */
  .detail-top {
    flex: none; display: flex; justify-content: space-between; align-items: center; gap: var(--gap-control);
    box-sizing: content-box; height: var(--control-h); padding: var(--gap-page) var(--dx) 0;
  }
  .detail-pane { --dx: max(var(--pad), calc((100% - 640px) / 2)); }
  .detail-body { padding-top: var(--gap-control); }
</style>
