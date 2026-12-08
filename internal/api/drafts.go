package api

import (
	"github.com/timmrkz/speakertrail/internal/draft"
)

// The first messages the language model drafts on the Mac, see
// internal/draft. A draft runs in the background, and how far it is comes
// to the window as the event draft, the job as DraftJobs gives it.

// errNoDrafts is drafting asked for where no language model can run.
const errNoDrafts = "Drafting needs the Mac app"

// DraftJobs is the drafts under way and the latest of each person.
func (a *API) DraftJobs() []draft.Job {
	if a.Drafter == nil {
		return []draft.Job{}
	}
	return a.Drafter.Jobs()
}

// CancelDraft stops the draft of person id.
func (a *API) CancelDraft(id int64) error {
	if a.Drafter == nil {
		return refused(errNoDrafts)
	}
	if err := a.Drafter.Cancel(id); err != nil {
		return refused("No draft is under way for them")
	}
	return nil
}
