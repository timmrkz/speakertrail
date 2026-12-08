package api

import (
	"errors"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/timmrkz/speakertrail/internal/draft"
	"github.com/timmrkz/speakertrail/internal/store"
)

// The template a first message is put together from, as Settings edits
// it, see store.Template and docs/api.md, First message template.

// templateJSON is the template with what the app and the model fill in.
type templateJSON struct {
	Parts  []partJSON    `json:"parts"`
	Fields []store.Field `json:"fields"`
	// Changed says Tim changed it, so Reset has something to put back.
	Changed bool `json:"changed"`
}

// partJSON is a part, and why it cannot be taken out, empty when it can.
// The app says it, so the window only shows it.
type partJSON struct {
	Name       string   `json:"name"`
	Variations []string `json:"variations"`
	Kept       string   `json:"kept,omitempty"`
}

func templateOf(d *store.Data) templateJSON {
	t := d.FirstMessageTemplate()
	parts := make([]partJSON, 0, len(t.Parts))
	for _, p := range t.Parts {
		out := partJSON{Name: p.Name, Variations: p.Variations}
		if out.Variations == nil {
			out.Variations = []string{}
		}
		if err := t.Removable(p.Name); err != nil {
			out.Kept = draft.Sentence(err.Error())
		}
		parts = append(parts, out)
	}
	// Origin first, where the message starts, and the rest by name, so
	// Tim finds a part where he looks for it (30 November 2026).
	slices.SortFunc(parts, func(a, b partJSON) int {
		switch {
		case a.Name == b.Name:
			return 0
		case a.Name == store.TemplateOrigin:
			return -1
		case b.Name == store.TemplateOrigin:
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return templateJSON{Parts: parts, Fields: store.TemplateFields, Changed: d.Template != nil}
}

func (a *API) template(w http.ResponseWriter, r *http.Request) {
	var out templateJSON
	a.Store.Read(func(d *store.Data) { out = templateOf(d) })
	send(w, http.StatusOK, out)
}

// changeTemplate changes the template with fn and answers with it: 404
// for a part that is not there, 400 with what is wrong when the template
// that comes of it cannot work. Undo in the Edit menu takes it back.
func (a *API) changeTemplate(w http.ResponseWriter, r *http.Request, fn func(d *store.Data) error) {
	var out templateJSON
	if a.edit(w, r, store.TemplateThing(), func(d *store.Data) error {
		err := fn(d)
		switch {
		case errors.Is(err, store.ErrNoPart):
			return errNotFound
		case err != nil:
			return errBad{errors.New(draft.Sentence(err.Error()))}
		}
		out = templateOf(d)
		return nil
	}) {
		send(w, http.StatusOK, out)
	}
}

// addTemplatePart adds a part named as Tim typed it, with one empty
// variation, and answers the template with the name it was given.
func (a *API) addTemplatePart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &body) {
		return
	}
	var added string
	var out templateAddedJSON
	if a.edit(w, r, store.TemplateThing(), func(d *store.Data) error {
		var err error
		if added, err = d.AddTemplatePart(body.Name); err != nil {
			return errBad{errors.New(draft.Sentence(err.Error()))}
		}
		out.templateJSON, out.Added = templateOf(d), added
		return nil
	}) {
		send(w, http.StatusOK, out)
	}
}

// templateAddedJSON is the template, with the name the part just added
// was given.
type templateAddedJSON struct {
	templateJSON
	Added string `json:"added"`
}

// exampleJSON is a first message put together from the template, for
// Example in Settings.
type exampleJSON struct {
	Text string `json:"text"`
}

// putTemplatePart gives a part its variations, or adds it at at.
func (a *API) putTemplatePart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Variations []string `json:"variations"`
		At         *int     `json:"at"`
	}
	if !decode(w, r, &body) {
		return
	}
	at := -1
	if body.At != nil {
		at = *body.At
	}
	a.changeTemplate(w, r, func(d *store.Data) error {
		return d.SetTemplatePart(r.PathValue("name"), body.Variations, at)
	})
}

func (a *API) deleteTemplatePart(w http.ResponseWriter, r *http.Request) {
	a.changeTemplate(w, r, func(d *store.Data) error { return d.RemoveTemplatePart(r.PathValue("name")) })
}

// resetTemplate puts Tim's first template back.
func (a *API) resetTemplate(w http.ResponseWriter, r *http.Request) {
	a.changeTemplate(w, r, func(d *store.Data) error {
		d.ResetTemplate()
		return nil
	})
}

// templateExample puts one message together at random, with what the app
// and the model fill in shown by name, so Tim sees how the parts fit. The
// same seed makes the same picks, so the example keeps its shape while a
// variation is changed, and only New example rolls the dice again.
func (a *API) templateExample(w http.ResponseWriter, r *http.Request) {
	seed, err := strconv.ParseUint(r.URL.Query().Get("seed"), 10, 64)
	if err != nil {
		seed = rand.Uint64()
	}
	var t store.Template
	a.Store.Read(func(d *store.Data) { t = d.FirstMessageTemplate() })
	if err := t.Check(); err != nil {
		fail(w, http.StatusConflict, draft.Sentence(err.Error()))
		return
	}
	fields := map[string]string{}
	for _, f := range store.TemplateFields {
		fields[f.Name] = "[" + f.Name + "]"
	}
	send(w, http.StatusOK, exampleJSON{Text: t.Expand(fields, rand.New(rand.NewPCG(seed, 0)).IntN)})
}
