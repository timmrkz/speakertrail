package api

import (
	"net/http"
	"time"

	"github.com/timmrkz/speakertrail/internal/judge"
	"github.com/timmrkz/speakertrail/internal/store"
)

// The language model judges people on the Mac, see internal/judge. The
// judging under way comes to the window as the event judge, the job as
// GET /api/judge gives it.

// errNoJudge is judging asked for where no language model can run.
const errNoJudge = "Judging needs the Mac app"

// judgingJSON is the judging under way or the last, and how often the
// model agrees with Tim.
type judgingJSON struct {
	// Job is null before the first judging since the app started.
	Job       *judge.Job    `json:"job"`
	Agreement agreementJSON `json:"agreement"`
	// Rejected counts the people the model's no rejected, which Tim has
	// not taken back.
	Rejected int `json:"rejected"`
}

// agreementJSON says what the model made of the people Tim decided on
// himself: whom he connected with, and whose profile he rejected by his
// own hand. Unjudged counts those of them it has not judged yet.
type agreementJSON struct {
	Connected verdictsJSON `json:"connected"`
	Rejected  verdictsJSON `json:"rejected"`
	Unjudged  int          `json:"unjudged"`
}

type verdictsJSON struct {
	Ask   int `json:"ask"`
	Maybe int `json:"maybe"`
	No    int `json:"no"`
}

func (v *verdictsJSON) add(verdict string) {
	switch verdict {
	case store.Ask:
		v.Ask++
	case store.Maybe:
		v.Maybe++
	default:
		v.No++
	}
}

// agreement counts what the model made of the people Tim decided on, on
// the brief and the profile text there are now, its verdicts as they
// count now, as People shows them. A round's rejections were Claude's
// guesses, so they do not count.
func agreement(d *store.Data, now time.Time) agreementJSON {
	var out agreementJSON
	for _, p := range d.People {
		switch {
		case !d.Decided(p):
		case !d.Judged(p):
			// Not judged, or judged on another brief or text: Compare
			// asks again for whoever counts here.
			if p.LinkedIn.Text != "" {
				out.Unjudged++
			}
		case p.Connected:
			out.Connected.add(d.VerdictOf(p, now))
		default:
			out.Rejected.add(d.VerdictOf(p, now))
		}
	}
	return out
}

func (a *API) judging(w http.ResponseWriter, r *http.Request) {
	var out judgingJSON
	if a.Judger != nil {
		out.Job = a.Judger.Now()
	}
	a.Store.Read(func(d *store.Data) {
		out.Agreement = agreement(d, a.Store.Now())
		for _, p := range d.People {
			if store.JudgingRejected(p) {
				out.Rejected++
			}
		}
	})
	send(w, http.StatusOK, out)
}

// takenBackJudgedJSON is how many people taking back the model's no
// opened again.
type takenBackJudgedJSON struct {
	TakenBack int `json:"taken_back"`
}

// takeBackJudged opens again everyone the model's no rejected, so it
// never rejects them again, and says how many. Undo in the Edit menu
// takes it back.
func (a *API) takeBackJudged(w http.ResponseWriter, r *http.Request) {
	n := 0
	// One step of Undo, which rejects them all again.
	err := a.Store.Bring(func(d *store.Data) []store.Thing { return d.JudgingRejectedPeople() }, func(d *store.Data) ([]int64, error) {
		n = d.TakeBackJudged(a.Store.Now())
		return nil, nil
	})
	if !a.answered(w, r, err) {
		return
	}
	a.Log.Info("the language model's rejections were taken back", "people", n)
	send(w, http.StatusOK, takenBackJudgedJSON{TakenBack: n})
}

// startJudging starts judging: from open, Judge on People down the list
// People shows, see store.Data.JudgeList, or from decided, everyone Tim decided on, to see
// how often the model agrees with him.
func (a *API) startJudging(w http.ResponseWriter, r *http.Request) {
	var in struct {
		From string `json:"from"`
		// Filter is the list People shows, which says what open judges,
		// see store.Data.JudgeList.
		Filter string `json:"filter"`
	}
	if !decode(w, r, &in) {
		return
	}
	if a.Judger == nil {
		fail(w, http.StatusConflict, errNoJudge)
		return
	}
	var job judge.Job
	var err error
	switch in.From {
	case "open":
		job, err = a.Judger.Open(in.Filter)
	case "decided":
		job, err = a.Judger.Decided()
	default:
		fail(w, http.StatusBadRequest, "from is open or decided")
		return
	}
	if err != nil {
		fail(w, http.StatusConflict, judge.Sentence(err.Error()))
		return
	}
	send(w, http.StatusOK, job)
}

func (a *API) cancelJudging(w http.ResponseWriter, r *http.Request) {
	if a.Judger == nil {
		fail(w, http.StatusConflict, errNoJudge)
		return
	}
	if err := a.Judger.Cancel(); err != nil {
		fail(w, http.StatusConflict, "No judging is under way")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
