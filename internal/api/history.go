package api

import (
	"errors"

	"github.com/timmrkz/speakertrail/internal/store"
)

// Undo takes back the last change Tim made, from Undo in the Edit menu,
// see store.Edit. It answers what it changed, so the interface can show
// it, or done false when there was nothing to undo.
// An undo of the page whose paste started a draft stops the draft, see
// draft.Drafter.Undone, and one that took people out stops their drafts,
// since there is nobody left to keep them for.
func (a *API) Undo() (store.Undone, error) {
	u, err := a.Engine.Undo()
	if err == nil && a.Drafter != nil {
		if u.Shows != nil && u.Shows.Kind == "person" {
			a.Drafter.Undone(u.Shows.ID)
		}
		for _, id := range u.Gone {
			// A draft that already ended has nothing to stop.
			_ = a.Drafter.Cancel(id)
		}
	}
	return a.undone(u, err)
}

// Redo does again what the last undo took back.
func (a *API) Redo() (store.Undone, error) {
	return a.undone(a.Engine.Redo())
}

func (a *API) undone(u store.Undone, err error) (store.Undone, error) {
	switch {
	case errors.Is(err, store.ErrChangedSince):
		return store.Undone{}, refused(capital(err.Error()))
	case err != nil:
		return store.Undone{}, a.failed(err)
	}
	return u, nil
}
