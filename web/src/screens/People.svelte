<script lang="ts">
  import { cubicOut } from 'svelte/easing'
  import { fade } from 'svelte/transition'
  import { tick, untrack } from 'svelte'
  import { api, type LinksFound, type PeopleFilter, type PeopleSort, type Person, type PersonDetail as Detail } from '../lib/api'
  import { fmtLeft, fmtUntil, plural } from '../lib/format'
  import { moveTab, pageKey, typing } from '../lib/keys'
  import { Load } from '../lib/load.svelte'
  import { PASTE_HINT, PASTE_LINE, pasting } from '../lib/paste.svelte'
  import { undoHistory } from '../lib/history.svelte'
  import { navigate, router } from '../lib/router.svelte'
  import { runCount, runSays, runShare, runWatch } from '../lib/run.svelte'
  import { judging, judgeWatch, verdictTitle } from '../lib/judging.svelte'
  import Busy from '../lib/components/Busy.svelte'
  import EmptyState from '../lib/components/EmptyState.svelte'
  import Icon from '../lib/components/Icon.svelte'
  import Pick from '../lib/components/Pick.svelte'
  import ProblemNote from '../lib/components/ProblemNote.svelte'
  import SearchInput from '../lib/components/SearchInput.svelte'
  import Skeleton from '../lib/components/Skeleton.svelte'
  import PersonDetail from './PersonDetail.svelte'

  let q = $state('')
  let query = $state('')
  // The best fit first, unless Tim chose another order on this device.
  const SORTS: PeopleSort[] = ['fit', 'young', 'new', 'name']
  let sort = $state<PeopleSort>(savedSort())
  // The orders the list can be in, in the app's own list, see Pick.
  const sorts = [
    { value: 'fit', label: 'Best fit' },
    { value: 'young', label: 'Youngest' },
    { value: 'new', label: 'Newest' },
    { value: 'name', label: 'Name' },
  ]
  let filter = $state<PeopleFilter>('all')

  // A new name, so the order kept before the fit, Youngest by default,
  // gives way to Best fit once.
  const SORT_KEY = 'people-sort-fit'
  function savedSort(): PeopleSort {
    try {
      const v = localStorage.getItem(SORT_KEY) as PeopleSort | null
      return v && SORTS.includes(v) ? v : 'fit'
    } catch {
      return 'fit'
    }
  }
  // The order Tim picked, while adding links turned it to Newest for a
  // while, see below. Only an order he picked is kept.
  let picked = $state<PeopleSort | null>(null)
  $effect(() => {
    if (picked) return
    try {
      localStorage.setItem(SORT_KEY, sort)
    } catch {
      // Private mode. The order is forgotten, which is fine.
    }
  })
  let reload = $state(0)

  const people = new Load<Person[]>()
  // How many each filter shows, so an empty filter never hides the rest.
  let counts = $state<Record<PeopleFilter, number> | null>(null)
  // How many days someone stays under New, the setting new_days, as the
  // app said with the list. A week until it answers.
  let newDays = $state(7)
  let lastDays = $derived(newDays === 1 ? 'the last day' : `the last ${plural(newDays, 'day')}`)
  let nobodyNew = $derived(newDays === 7 ? 'Nobody new this week' : `Nobody new in ${lastDays}`)

  $effect(() => {
    document.title = 'People · Speaker Trail'
  })

  // What the search holds when it holds links to LinkedIn profiles, as
  // the app reads them: then the list shows whom they lead to who is here
  // already, and Run turns into Add.
  let links = $state<LinksFound | null>(null)

  // How many open people the language model has still to judge.
  let toJudge = $state(0)
  let judgeAgain = $state(0)
  let judgeRejected = $state(0)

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
  // filter Tim picked, with one request for both.
  function setQuery(v: string) {
    if (!v.trim()) {
      movedFor = ''
      if (picks) filter = picks
      picks = null
    }
    query = v
  }

  // The list as last asked for, so moving to the filter an answer is of
  // does not ask for it again.
  let asked = ''
  const key = (p: { q: string; sort: PeopleSort; filter: PeopleFilter }) => JSON.stringify([p.q, p.sort, p.filter, reload])

  const fetchPeople = (params: { q: string; sort: PeopleSort; filter: PeopleFilter }) => async () => {
    const fresh = params.q.trim() !== '' && params.q !== movedFor
    const own = picks ?? params.filter
    const before = pickedFilters
    const r = await api.people(fresh ? { ...params, filter: own, first: true } : params)
    if (fresh && params.q === query && before === pickedFilters && !r.links) {
      movedFor = params.q
      picks = r.filter === own ? null : own
      if (r.filter !== filter) {
        asked = key({ ...params, filter: r.filter })
        filter = r.filter
      }
    }
    counts = r.counts
    newDays = r.new_days
    toJudge = r.to_judge
    judgeAgain = r.judge_again
    judgeRejected = r.judge_rejected
    // An answer to a search since changed says nothing of this one.
    if (params.q === query) links = r.links
    return r.people
  }

  $effect(() => {
    const params = { q: query, sort, filter }
    const k = key(params)
    if (k === untrack(() => asked)) return
    asked = k
    people.run(fetchPeople(params))
  })

  // While a run goes, new people come in without a refresh: the list reads
  // again every few seconds, with every answer while a profile in it is
  // read, and once more when the run ends.
  $effect(() => runWatch.watch())
  let lastLive = 0
  let reading = $derived(!!people.data?.some((p) => p.read === 'reading' || p.read === 'waiting'))
  $effect(() => {
    void runWatch.tick
    void runWatch.ended
    if (!runWatch.run && !runWatch.ended) return
    const t = Date.now()
    if (runWatch.run && t - lastLive < (untrack(() => reading) ? 1500 : 4000)) return
    lastLive = t
    untrack(() => people.run(fetchPeople({ q: query, sort, filter }), { quiet: true }))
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
    untrack(() => people.run(fetchPeople({ q: query, sort, filter }), { quiet: true }))
  })
  // How far it is shows on the button itself, not only in its title.
  // Tim, 5 December 2026: "The overview for the progress is like really
  // bad. I don't know what's happening."
  let judgeLabel = $derived(judgeJob ? (judgeJob.state === 'loading' ? 'Judging' : `Judging ${judgeJob.done} of ${judgeJob.total}`) : 'Judge')
  let judgeTitle = $derived.by(() => {
    const j = judgeJob
    if (j) {
      const left = j.seconds_left !== null ? `, ${fmtLeft(j.seconds_left)}` : ''
      return `${j.state === 'loading' ? 'Loading the language model' : `Judging ${j.done} of ${j.total}${left}`}. Click to stop. Whom it judged keeps the verdict`
    }
    // Judge works whenever someone is open: one pass down the list, whom
    // it judged already among the rest, and the answers add up (Tim, 5
    // December 2026).
    const n = toJudge + judgeAgain
    if (!n && !judgeRejected) return filter === 'new' ? 'Nobody under New has a profile to judge. Under All, Judge goes down everyone open' : 'Nobody open has a profile to judge. New people are judged after each run'
    const fresh = toJudge && judgeAgain ? `, ${toJudge} of them for the first time` : ''
    // Whom the model or the app rejected is judged again only on a new
    // brief or text, after All, and the title says so, since the beam is
    // out of sight under Rejected then.
    const rejected = judgeRejected ? `${n ? ', then ' : ''}${plural(judgeRejected, 'person', 'people')} under Rejected, on the new brief` : ''
    return `Have the language model judge ${n ? `${plural(n, 'person', 'people')}, from the top of ${filter === 'new' ? 'New' : 'All'} down, once each${fresh}` : ''}${rejected}: worth asking, maybe, or not for the podcast, and why. Each judgement adds to the ones before. Whom it turns down, or finds too old or too weak a fit, moves to Rejected. It reads each profile on this Mac, a few seconds each`
  })
  function judgeAct() {
    // From the top of the list as it is sorted now, so the row it
    // judges is where Tim looks (Tim, 2 December 2026), and only down New
    // while he is on New (5 December 2026).
    void (judgeJob ? judgeWatch.stop() : judgeWatch.start('open', sort, filter))
  }

  // What adding or a pasted profile changed, or Undo and Redo in the Edit
  // menu took back or did again, shows at once.
  // All are read, so all are followed, and only a change after People
  // opened counts.
  const changedAt = runWatch.changed + pasting.changed + undoHistory.changed
  $effect(() => {
    if (runWatch.changed + pasting.changed + undoHistory.changed === changedAt) return
    untrack(() => people.run(fetchPeople({ q: query, sort, filter }), { quiet: true }))
  })

  // People just added from links are marked connected, so they show
  // under Connected, newest on top, the search emptied for them (Tim, 29
  // November 2026). They may have been dropped on another page.
  // Connected follows the order like every list, so the order turns to
  // Newest, where the picker shows it, until Tim picks one or leaves
  // Connected, and then his own comes back. It is never kept, so Best fit
  // is not lost.
  $effect(() => {
    if (!runWatch.added) return
    untrack(() => {
      runWatch.added = null
      q = ''
      setQuery('')
      pickFilter('connected')
      if (sort !== 'new') {
        picked ??= sort
        sort = 'new'
      }
      reload++
    })
  })

  // Leaving Connected brings back the order Tim picked.
  $effect(() => {
    if (filter === 'connected') return
    untrack(() => {
      if (!picked) return
      sort = picked
      picked = null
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

  // People the going run found, or the one that just ended, are marked new.
  let since = $derived.by(() => {
    const at = (runWatch.run ?? runWatch.ended)?.started_at
    return at ? new Date(at).getTime() : null
  })
  let isNew = (p: Person) => since !== null && new Date(p.first_seen).getTime() >= since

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
  let counted = $derived<PeopleFilter>(runWatch.run?.kind === 'add' || runWatch.run?.progress?.reads_expected ? 'connected' : 'new')
  let filters = $derived(
    ([
      { value: 'all', label: 'All' },
      { value: 'new', label: 'New' },
      { value: 'connected', label: 'Connected' },
      { value: 'rejected', label: 'Rejected' },
      { value: 'snoozed', label: 'Snoozed' },
    ] as { value: PeopleFilter; label: string }[]).map((f) => ({
      ...f,
      count: f.value === counted && count ? `${count.done} of ${count.of}` : counts?.[f.value],
      title: f.value === counted && count ? `${count.done} of ${count.of} searches and profiles of this run are done`
        : f.value === 'new' ? `Found in ${lastDays} or back from a snooze, not yet connected or rejected`
        : f.value === 'snoozed' ? 'People you snoozed until you are ready for them. Each comes back to All and New on its day' : undefined,
    })),
  )

  // The run is started and stopped here, where its people show up. While
  // the search holds links, the same button adds them: Add for profiles
  // new to the app, Open for the one person a link leads to who is here,
  // greyed out for a link that leads to nobody. Enter does the same.
  let going = $derived(runWatch.run)
  let linked = $derived(links && query === q ? links : null)
  let mode = $derived<'run' | 'add' | 'open' | 'none'>(linked ? linked.act : 'run')
  let runLabel = $derived(
    runWatch.busy === 'adding' ? 'Adding' : mode === 'add' ? (linked!.new > 1 ? `Add ${linked!.new}` : 'Add') : mode === 'open' ? 'Open' : mode === 'none' ? 'Add'
      : runWatch.busy === 'starting' ? 'Starting' : runWatch.busy === 'stopping' ? 'Stopping' : going ? 'Stop' : 'Run',
  )
  let runTitle = $derived.by(() => {
    if (mode === 'add') return `Add ${linked!.new > 1 ? `these ${linked!.new} people` : 'this person'}, marked connected, and read ${linked!.new > 1 ? 'their profiles' : 'the profile'} from Exa${going ? ' in this run' : ''}`
    if (mode === 'open') return 'Open this person, marked connected'
    if (mode === 'none') return linked!.here.length ? 'Everyone these links lead to is here already' : "Not a link to a person's LinkedIn profile, like linkedin.com/in/name"
    if (going) return `${runSays(going, now, answeredAt)}. Stop this run: what is running finishes, the rest waits for the next run`
    return 'Run the due searches now, and new ones in more cities when few are due. Takes about a minute'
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
    if (entered === null || people.loading || query !== entered) return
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
  // see docs/api.md.
  const MATCH_IN = { roles: 'Roles', notes: 'Notes', profile: 'Profile' } as const
  const MATCH_TITLE = { roles: 'the roles they hold now', notes: 'your notes', profile: 'the profile' } as const

  const year = new Date().getFullYear()
  const age = (p: Person) => (p.linkedin?.born_about ? year - p.linkedin.born_about : null)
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
    return [p.headline || 'No headline yet', p.city, a ? `about ${a}` : ''].filter(Boolean).join(' · ')
  }
  // How far the read of a profile is, from how long reads took before,
  // never quite full until it is done, or -1 while that is not known.
  function readFill(p: Person): number {
    if (!p.read_ms || !p.read_since) return -1
    return Math.min(0.95, Math.max(0, (now - new Date(p.read_since).getTime()) / p.read_ms))
  }

  // Wide enough for the list and the person beside it, like Mail. Below
  // that the person stands over the list, in a sheet from the right.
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
    // Over the list, Escape closes the person from anywhere, as any
    // sheet does, but not while text is being composed: on a Mac Escape
    // also ends Dictation, and closing then would lose what was said. A
    // question asked over it is a dialog of its own and takes Escape.
    if (!wide && openId !== null && e.key === 'Escape' && !e.defaultPrevented && !e.isComposing
      && !(e.target instanceof Element && e.target.closest('dialog'))) {
      e.preventDefault()
      navigate('/app/people')
      return
    }
    if (!pageKey(e)) return
    const t = e.target as HTMLElement | null
    if (e.key === 'Escape' && wide && openId !== null) {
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

  // Over the list the person is a sheet that holds the keyboard: it has
  // it as it opens and as the window narrows under it, Tab stays inside
  // it, and the page under it neither scrolls nor takes keys. Closed, the
  // keyboard goes back where it was before the sheet opened.
  let pane = $state<HTMLElement>()
  let isOpen = $derived(openId !== null)
  let before: HTMLElement | null = null
  $effect(() => {
    if (!isOpen || !pane) return
    before = untrack(() => (wide ? null : (document.activeElement as HTMLElement | null)))
    return () => {
      const to = before
      before = null
      if (to && document.contains(to) && !untrack(() => wide)) to.focus({ preventScroll: true })
    }
  })
  $effect(() => {
    if (wide || !pane) return
    if (!pane.contains(document.activeElement)) pane.focus({ preventScroll: true })
    const html = document.documentElement
    const prev = html.style.overflow
    html.style.overflow = 'hidden'
    return () => {
      html.style.overflow = prev
    }
  })
  function paneKey(e: KeyboardEvent) {
    if (wide || e.key !== 'Tab' || !pane || e.defaultPrevented) return
    moveTab(pane, e)
  }

  // The next person starts at the top, as one who just opened does, and
  // over the list with the keyboard in the sheet.
  let first = true
  function fresh(node: HTMLElement) {
    if (first) {
      first = false
      return
    }
    node.closest('.detail-body')?.scrollTo({ top: 0 })
    if (!wide && pane && !pane.contains(document.activeElement)) pane.focus({ preventScroll: true })
  }

  let peopleEl = $state<HTMLElement>()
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
  // filters hold. Under All and New that may be someone connected or
  // rejected, whom a search by name finds only under Connected or
  // Rejected. show is the filter its button leads to.
  const PRESS_RUN = 'Press Run. Each search asks for LinkedIn profiles and keeps the people in NRW who run their own business.'
  let empty = $derived.by((): { title: string; text: string; show?: PeopleFilter } => {
    if (linked) {
      if (linked.new) return { title: 'Not in the app yet', text: `${linked.new > 1 ? `${linked.new} people` : 'This person'} ${linked.new > 1 ? 'are' : 'is'} new to the app. Press Add or Enter to add them, marked connected.` }
      return { title: "Not a person's profile", text: 'Only a link to a LinkedIn profile, like linkedin.com/in/name, adds someone.' }
    }
    const open = counts?.all ?? 0
    const connected = counts?.connected ?? 0
    const rejected = counts?.rejected ?? 0
    const snoozed = counts?.snoozed ?? 0
    const found = query ? 'match this search' : 'found so far'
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
    // New holds whoever of All came in lately, so who is left under All
    // came in earlier.
    if (filter === 'new' && open) return { title: nobodyNew, text: `${plural(open, 'person', 'people')} under All ${query ? `${matches(open)} this search` : 'still to go through'}, none of them found in ${lastDays}.`, show: 'all' }
    if (snoozed && query && !connected && !rejected) return { title: 'Only under Snoozed', text: `${plural(snoozed, 'person', 'people')} you snoozed ${matches(snoozed)} this search.`, show: 'snoozed' }
    if (snoozed && !query && !open) return { title: 'Nobody left to go through', text: `${plural(snoozed, 'person', 'people')} snoozed until later. Press Run to find more.`, show: 'snoozed' }
    if (connected && rejected && query) return { title: 'Only under Connected and Rejected', text: `${plural(connected, 'person', 'people')} you connected with and ${rejected} whose profile you rejected match this search.`, show: 'connected' }
    if (connected && query) return { title: 'Only under Connected', text: `${plural(connected, 'person', 'people')} you connected with ${matches(connected)} this search.`, show: 'connected' }
    if (rejected && query) return { title: 'Only under Rejected', text: `${plural(rejected, 'person', 'people')} whose profile you rejected ${matches(rejected)} this search.`, show: 'rejected' }
    if (connected && !rejected) return { title: 'Everyone is connected', text: `${plural(connected, 'person', 'people')} found so far, all of them connected. Press Run to find more.`, show: 'connected' }
    if (rejected && !connected) return { title: 'Nobody left to go through', text: `${plural(rejected, 'person', 'people')} found so far, all of them rejected. Press Run to find more.`, show: 'rejected' }
    if (connected) return { title: 'Nobody left to go through', text: `${plural(connected + rejected, 'person', 'people')} found so far, ${connected} connected and ${rejected} rejected. Press Run to find more.`, show: 'connected' }
    return { title: filter === 'new' ? nobodyNew : 'Nobody here yet', text: query ? 'Nobody matches this search.' : PRESS_RUN }
  })

  // Keep the list in step with changes made in the sheet.
  function updated(p: Detail) {
    if (!people.data) return
    people.data = people.data.map((x) => (x.id === p.id ? { ...x, profiles: p.profiles, headline: p.headline, connected: p.connected, snoozed_until: p.snoozed_until, back: p.back } : x))
  }

  // Someone connected is only under Connected, and someone whose profile
  // was rejected only under Rejected, so once the app took it the list
  // reads again: they leave All and New, or come back when taken
  // back, and the counts follow. Where they stood is kept, so the arrow
  // keys go on from there.
  let gone = $state<{ id: number; at: number; name: string } | null>(null)
  // After a reject the list opens whom it shows next, once it read
  // again, see below, and tells the person whether they left.
  let after = $state<{ id: number; at: number; answers: number; list: string; done: (left: boolean) => void } | null>(null)
  const listKey = () => JSON.stringify([query, sort, filter])
  function moved(next = false): Promise<boolean> {
    const at = people.data?.findIndex((x) => x.id === openId) ?? -1
    if (openId !== null && at >= 0) gone = { id: openId, at, name: people.data![at].name }
    after?.done(false)
    let done: (left: boolean) => void = () => {}
    const left = new Promise<boolean>((d) => (done = d))
    after = next && openId !== null && at >= 0 ? { id: openId, at, answers: people.answers, list: listKey(), done } : null
    if (!after) done(false)
    people.run(fetchPeople({ q: query, sort, filter }), { quiet: true })
    return left
  }

  // Once the list read again after a reject, whoever took the person's
  // place opens, or the one above when they were last, the neighbour the
  // arrow keys pick, chosen and scrolled to, so Tim goes on without a
  // click (Tim, 2 December 2026, #155). With nobody left the person
  // closes. A rejected person still in the list, as under Connected,
  // stays open, and so does another person Tim opened meanwhile. Any
  // answer to the same list counts, since an older request's is never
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
      api.person(to).then((p) => p, () => null).then((p) => {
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

<div class="people" class:wide class:open={wide && openId !== null} class:dragging bind:this={peopleEl} bind:clientWidth={width}
  style:--detail-w="{percent}%">
  <section class="list-pane" aria-label="People">
    <div class="controls">
      <div class="toolbar tight">
        <SearchInput bind:value={q} placeholder="Search or paste LinkedIn links" label="Search people" title="Search names, work, profiles and your notes, or paste LinkedIn links" onsearch={setQuery} onenter={enter} />
        <span class="sort">
          <Pick label="Sort by" title="Order" value={sort} options={sorts} onpick={(v) => ((picked = null), (sort = v as PeopleSort))} />
        </span>
        <button class="btn start" class:primary={!going || mode !== 'run'} type="button" onclick={act}
          disabled={runWatch.busy !== '' || mode === 'none' || (mode === 'run' && going !== null && going.id <= 0)}
          title={runTitle} aria-label={runLabel}>
          {#if going}<Busy fraction={runShare(going)} />{/if}
          <Icon name={mode === 'add' || mode === 'none' ? 'plus' : mode === 'open' ? 'chevron' : going ? 'stop' : 'run'} />{runLabel}
        </button>
        <button class="btn judge" type="button" onclick={judgeAct} disabled={judgeWatch.busy || (!judgeJob && !toJudge && !judgeAgain && !judgeRejected)}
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
            {@const show = empty.show}
            <button class="btn" type="button" onclick={() => pickFilter(show)}>Show under {filters.find((f) => f.value === show)?.label}</button>
          {:else if query || filter !== 'all'}
            <button class="btn" type="button" onclick={() => ((q = ''), setQuery(''), pickFilter('all'))}>Show everyone</button>
          {/if}
        </EmptyState>
      {:else}
        <ul class="list rows" data-personal class:stale={people.loading} aria-label="{plural(people.data.length, 'person', 'people')}">
          {#each people.data as p (p.id)}
            <li>
              <a class="prow" class:reading={p.read === 'reading' || judgeJob?.person_id === p.id} id="person-row-{p.id}" href="/app/people/{p.id}" aria-current={openId === p.id ? 'true' : undefined}>
                {#if p.read === 'reading'}<Busy fraction={readFill(p)} />{:else if judgeJob?.person_id === p.id}<Busy />{/if}
                <span class="who">
                  <b class="ellipsis">{p.name}</b>
                  {#if isNew(p)}<span class="dot new" title="Came in with this run"></span><span class="sr-only">, new</span>{/if}
                  {#if !p.read}<span class="fit num" title="Fit {p.fit_score} of 100. The person says why"><span class="sr-only">, fit </span>{p.fit_score}</span>{/if}
                </span>
                <span class="ellipsis sub" class:bad={p.read === 'not_indexed' || p.read === 'failed'} title={p.read === 'not_indexed' ? PASTE_HINT : p.read ? line(p) : p.match ? `Found in ${MATCH_TITLE[p.match.in]}: ${p.match.before}${p.match.hit}${p.match.after}` : age(p) ? 'The age is a guess from the LinkedIn profile' : undefined}>{#if p.connected && !p.read}<span class="connected">Connected</span>{' · '}{:else if p.snoozed_until && !p.read}<span class="snoozed" title="Snoozed until {fmtUntil(p.snoozed_until, true)}">Until {fmtUntil(p.snoozed_until)}</span>{' · '}{:else if p.back && !p.read}<span class="back">Back from snooze</span>{' · '}{/if}{#if p.judgement && !p.read}<span class="verdict {p.judgement.verdict}" title={verdictTitle(p.judgement, p.rejected_because)}>{p.judgement.label}</span>{' · '}{:else if p.not_judged && !p.read}<span class="verdict none" title={p.rejected_because ? `${NO_TEXT}. Rejected automatically: ${p.rejected_because}` : NO_TEXT}>Not judged</span>{' · '}{:else if p.rejected_because && !p.read}<span class="verdict none" title="Rejected automatically: {p.rejected_because}. The language model does not judge whom the app rejects for their age">Not judged</span>{' · '}{/if}{#if p.match && !p.read}{MATCH_IN[p.match.in]}: {p.match.before}<mark>{p.match.hit}</mark>{p.match.after}{:else}{line(p)}{/if}</span>
              </a>
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  </section>

  <!-- One person, open or not, beside the list in a wide window and over
       it in a narrow one, so crossing 1000 px only moves it, see wide.
       The next person after a reject opens in it, without opening it
       again. -->
  {#if openId !== null}
    <div class="scrim" onclick={() => navigate('/app/people')} aria-hidden="true" in:fade={{ duration: wide || reduced ? 0 : 180 }}></div>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <section class="detail-pane" class:sheet={!wide} in:grow out:shrink bind:this={pane} onkeydown={paneKey}
      role={wide ? undefined : 'dialog'} aria-modal={wide ? undefined : 'true'} tabindex={wide ? undefined : -1}
      aria-label={wide ? 'Person' : openName || 'Person'} data-personal={wide ? undefined : ''}>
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
           2026, so the person starts with what he does. Over the list
           they stand in the sheet's bar, which drags the window. -->
      <div class="detail-top" class:bar={!wide} class:sheet-bar={!wide}>
        <h2 class="person-name ellipsis" data-personal title={openName}>{openName}</h2>
        <button class="btn quiet icon flush-end" type="button" onclick={() => navigate('/app/people')} aria-label="Close" title="Close (Esc)"><Icon name="close" /></button>
      </div>
      <div class="detail-body">
        {#key openId}
          <div class="one" use:fresh>
            <PersonDetail id={openId} initial={handed ?? undefined} onupdate={updated} onmoved={moved} onname={(id, name) => (named = { id, name })} />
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
  /* Its body scrolls, not the pane, so the edge can reach out over the
     list a little and still be caught. */
  .detail-pane { flex: 0 0 var(--detail-w); position: relative; overflow: visible; border-left: 1px solid var(--line); background: var(--surface); }
  /* Over the list the same person is a sheet from the right, over a
     scrim that dims the list, as Sheet.svelte draws one. Beside the list
     there is no scrim. */
  .detail-pane.sheet {
    position: fixed; top: 0; right: 0; bottom: 0; width: min(560px, 100%); z-index: 41;
    border-left-color: var(--line-strong); outline: none;
  }
  .scrim { display: none; }
  .people:not(.wide) .scrim { display: block; position: fixed; inset: 0; background: var(--scrim); z-index: 40; }
  /* The person stands in the body as if nothing were around it. */
  .one { display: contents; }
  .detail-body { flex: 1 1 auto; overflow-y: auto; overscroll-behavior: contain; }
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
  .controls { display: grid; gap: var(--gap-control); padding: var(--gap-page) var(--x); }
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
  .filters .n { margin-left: 6px; color: var(--ink-3); font-weight: 500; font-variant-numeric: tabular-nums; }
  .sort { flex: none; }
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
  /* A row as Searches has one: 12 by 16 in, the name over its line. */
  .prow { display: grid; gap: 1px; padding: 12px 16px; color: inherit; text-decoration: none; min-width: 0; }
  /* A profile being read fills its row the way a clip being worked on
     fills its card in FrameFairy, several rows at once. The row holds the
     beam, see Busy, inside the lines between the rows. */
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
  .who .fit { margin-inline-start: auto; flex: none; font-size: 13px; color: var(--ink-3); }
  .dot.new { width: 7px; height: 7px; background: var(--accent); }
  .sub { font-size: 13px; color: var(--ink-2); font-variant-numeric: tabular-nums; }
  .connected { color: var(--good); font-weight: 600; }
  /* Whom Tim snoozed says when they come back, and once back says so in
     the accent, like the dot of someone new. */
  .snoozed { color: var(--ink); font-weight: 600; }
  .back { color: var(--accent); font-weight: 600; }
  /* The language model's verdict leads the line, in the colour of a
     tick, of a cross, or of the line itself for maybe. */
  .verdict { font-weight: 600; }
  .verdict.ask { color: var(--good); }
  .verdict.no { color: var(--bad); }
  .sub.bad { color: var(--bad); }
  /* The word of the search where the profile or the notes have it, in
     the weight of the name, never a colour of its own. */
  .sub mark { background: none; color: var(--ink); font-weight: 600; }
  /* Over the fill the line takes the colour of the name, so it reads as
     well as the name does, see walks/bridge/look.mjs. */
  .reading .sub { color: var(--ink); }
  @media (max-width: 520px) { .prow { padding: 12px 14px; } }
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
  /* Under the last section the same inset as round the rest, so a person
     who fits never scrolls, issue #77. */
  .detail-body { padding: var(--gap-control) var(--dx) var(--gap-page); }
  /* Over the list the name and the cross stand in a bar, as at the top
     of every sheet, and the person a --gap-control under it. */
  .sheet .detail-top { height: var(--bar-h); padding: 0 var(--pad); border-bottom-color: transparent; box-sizing: border-box; }
  .sheet .detail-body { padding: var(--gap-control) var(--pad) calc(var(--gap-page) + env(safe-area-inset-bottom, 0px)); }
</style>
