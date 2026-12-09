package api

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/timmrkz/speakertrail/internal/draft"
	"github.com/timmrkz/speakertrail/internal/store"
)

// The template a first message is put together from, as Settings edits
// it, see store.Template and docs/api.md, First message template.

// FirstMessageTemplate is the template with what the app and the model fill in.
type FirstMessageTemplate struct {
	Parts  []TemplatePart `json:"parts"`
	Fields []store.Field  `json:"fields"`
	// Changed says Tim changed it, so Reset has something to put back.
	Changed bool `json:"changed"`
}

// TemplatePart is a part, and why it cannot be taken out, empty when it can.
// The app says it, so the window only shows it.
type TemplatePart struct {
	Name       string   `json:"name"`
	Variations []string `json:"variations"`
	Kept       string   `json:"kept,omitempty"`
}

func templateOf(d *store.Data) FirstMessageTemplate {
	t := d.FirstMessageTemplate()
	parts := make([]TemplatePart, 0, len(t.Parts))
	for _, p := range t.Parts {
		out := TemplatePart{Name: p.Name, Variations: p.Variations}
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
	slices.SortFunc(parts, func(a, b TemplatePart) int {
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
	return FirstMessageTemplate{Parts: parts, Fields: store.TemplateFields, Changed: d.Template != nil}
}

// Template is the first message's template, as Settings shows it.
func (a *API) Template() FirstMessageTemplate {
	var out FirstMessageTemplate
	a.Store.Read(func(d *store.Data) { out = templateOf(d) })
	return out
}

// changeTemplate changes the template with fn and answers with it:
// notFound for a part that is not there, refused with what is wrong when
// the template that comes of it cannot work. Undo in the Edit menu takes
// it back.
func (a *API) changeTemplate(fn func(d *store.Data) error) (FirstMessageTemplate, error) {
	var out FirstMessageTemplate
	err := a.edit(store.TemplateThing(), func(d *store.Data) error {
		err := fn(d)
		switch {
		case errors.Is(err, store.ErrNoPart):
			return errNotFound
		case err != nil:
			return errBad{errors.New(draft.Sentence(err.Error()))}
		}
		out = templateOf(d)
		return nil
	})
	return out, err
}

// AddTemplatePart adds a part named as Tim typed it, with one empty
// variation, and answers the template with the name it was given.
func (a *API) AddTemplatePart(name string) (TemplateAdded, error) {
	var out TemplateAdded
	err := a.edit(store.TemplateThing(), func(d *store.Data) error {
		added, err := d.AddTemplatePart(name)
		if err != nil {
			return errBad{errors.New(draft.Sentence(err.Error()))}
		}
		out.FirstMessageTemplate, out.Added = templateOf(d), added
		return nil
	})
	return out, err
}

// TemplateAdded is the template, with the name the part just added
// was given.
type TemplateAdded struct {
	FirstMessageTemplate
	Added string `json:"added"`
}

// PutTemplatePart gives the part called name its variations, or adds it
// at at. An at of nil, or below 0, leaves it where it is, or adds it at
// the end.
func (a *API) PutTemplatePart(name string, variations []string, at *int) (FirstMessageTemplate, error) {
	where := -1
	if at != nil {
		where = *at
	}
	return a.changeTemplate(func(d *store.Data) error {
		return d.SetTemplatePart(name, variations, where)
	})
}

// DeleteTemplatePart takes the part called name out.
func (a *API) DeleteTemplatePart(name string) (FirstMessageTemplate, error) {
	return a.changeTemplate(func(d *store.Data) error { return d.RemoveTemplatePart(name) })
}

// ResetTemplate puts Tim's first template back.
func (a *API) ResetTemplate() (FirstMessageTemplate, error) {
	return a.changeTemplate(func(d *store.Data) error {
		d.ResetTemplate()
		return nil
	})
}

// TemplateExample puts one message together at random, with what the app
// and the model fill in shown by name, so Tim sees how the parts fit. The
// same seed makes the same picks, so the example keeps its shape while a
// variation is changed, and only New example rolls the dice again.
func (a *API) TemplateExample(seed uint64) (string, error) {
	var t store.Template
	a.Store.Read(func(d *store.Data) { t = d.FirstMessageTemplate() })
	if err := t.Check(); err != nil {
		return "", refused(draft.Sentence(err.Error()))
	}
	fields := map[string]string{}
	for _, f := range store.TemplateFields {
		fields[f.Name] = "[" + f.Name + "]"
	}
	return t.Expand(fields, rand.New(rand.NewPCG(seed, 0)).IntN), nil
}
