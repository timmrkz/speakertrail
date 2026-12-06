package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/timmrkz/speakertrail/internal/place"
)

// Default is a setting with its value until Tim changes it.
type Default struct {
	Key         string
	Value       string
	Description string
}

// Defaults are every setting there is, in the order Settings shows them.
var Defaults = []Default{
	{"profile_searches_per_run", "10", "Due profile searches a run takes. Each is one call to Exa"},
	{"profile_search_results", "25", "Profiles one profile search asks for"},
	{"profile_search_check_days", "30", "Days between two runs of the same profile search"},
	{"profile_active_days", "183", "Days within which a person must have been active on LinkedIn to be kept"},
	{"exa_monthly_searches", "1000", "Exa searches per month. Its free $10 a month covers about 1,400"},
	{"probation_weeks", "3", "Weeks a new search may find nobody before runs leave it out"},
	{"retire_after_empty_checks", "4", "Runs in a row without anyone new before a search is left out"},
	{HomeCity, `""`, "Where you are, a city in NRW like Köln. People nearer to it come first"},
	{NewDays, "7", "Days someone a search found stays under New, until you connect with them or reject the profile. A search on People still finds them after"},
	{FirstMessagePrompt, mustJSON(DefaultFirstMessagePrompt), "What the language model is asked, to write the portrait and the reason of a first message. The rest comes from the template. {{profile}} is where the profile goes, {{notes}} your notes on them"},
	{JudgeBrief, mustJSON(DefaultJudgeBrief), "What the language model is told about whom you look for, when it judges a person. Your own decisions so far are added to it as examples"},
}

// HomeCity is the setting that says where Tim is, the city distances
// for the fit are measured from, see docs/fit-score.md.
const HomeCity = "home_city"

// NewDays is the setting that says how many days someone counts as new
// under New after they came in, while Tim has not connected with them or
// rejected their profile. It was a week, always, until Tim asked for a
// setting on 27 November 2026.
const NewDays = "new_days"

// FirstMessagePrompt is the setting that holds the prompt the language
// model writes the hook of a first message from, see internal/draft. Its
// fields are written {{profile}}, {{name}}, {{first_name}} and {{notes}}.
// It was first_message_prompt while the model wrote the whole message,
// and a prompt kept under that name is dropped when the file is read,
// since it asks for something else.
const FirstMessagePrompt = "hook_prompt"

// ProfileField is the field of the prompt where the profile goes. A prompt
// without it would have the model write to nobody in particular.
const ProfileField = "{{profile}}"

// DefaultFirstMessagePrompt is the prompt until Tim puts his own in, the
// one he wrote on 21 November 2026 with the examples he added, and the
// portrait he asked for the same day, as he then changed it in Settings,
// without the reaction he dropped on 29 November 2026.
const DefaultFirstMessagePrompt = `You write one short German line for a LinkedIn message, that  Tim sends to new LinkedIn contacts. It finishes this sentence: "Du bist mir in meinem LinkedIn Feed aufgefallen, weil …"

Tim makes the podcast "My First Memory". He likes real products, sport, people who just start things and people who bring others together.

Return JSON with two fields:
- reason: the part after "weil". End with "." or "!".
- portrait: what they are, in one or two German words, the way they show themselves in their profile, like "Coach", "Lehrerin", "Macher" or "Unternehmerin". It finishes "um deine Geschichte als … zu erzählen".
Keep the reason under 100 characters.

Rules:
- If Tim wrote a note, use his words.
- Use their main work only. Say what it means, not what it is.
- Never repeat their headline, numbers, product description or mission.
- Only claim what the profile shows.
- Keep it plain, warm and casual. No wordplay. No jokes about the person.
- Never mention family, health, private life or their employer.
- No semicolons. No dashes. Never use the word "Erinnerung". Use du.
- Add an emoji only after a light line ending in "!".

Examples:

Profile: Neurologin, war Chefärztin, jetzt selbstständig
Tim's note: none
Output: {"reason":"du als Neurologin den Schritt in die Selbstständigkeit gewagt hast.","portrait":"Neurologin"}

Profile: CEO eines Herstellers von Babytragen
Tim's note: hardware is tough, we need more of that
Output: {"reason":"du ein Unternehmen mit echten Produkten zum Anfassen führst.","portrait":"Unternehmerin"}

Profile: Eisbaden-Coach, vorher 24 Jahre TV-Produktion
Tim's note: none
Output: {"reason":"du mehr kaltes Wasser unter die Menschen bringst! 😄","portrait":"Coach"}

Profile: Geschäftsführer einer Sportstiftung
Tim's note: none
Output: {"reason":"du dich für Sport und Menschen einsetzt.","portrait":"Macher"}

Profile: Mitgründerin eines Klimarechners für die Landwirtschaft
Tim's note: none
Output: {"reason":"ich digitale Landwirtschaft richtig mega finde!","portrait":"Gründerin"}

Profile: Gründerin eines jungen Startups, postet über den Aufbau
Tim's note: none
Output: {"reason":"du etwas in der Welt bewegen möchtest, und einfach anpackst.","portrait":"Gründerin"}

Profile: Gründer einer Plattform, die Software automatisch in Produktion bringt
Tim's note: I like the first principles thinking. He builds something and automates things
Output: {"reason":"du Dinge von Grund auf durchdenkst und sie dann einfach automatisierst.","portrait":"Gründer"}

Profile: Mitgründer eines Unternehmens, das für Firmen Wälder in Deutschland pflanzt
Tim's note: none
Output: {"reason":"Bäume ja doch schon voll gut sind! 😄","portrait":"Gründer"}

Profile: Gründer einer Agentur, die Marken in Google und ChatGPT sichtbar macht
Tim's note: none
Output: {"reason":"du dich damit beschäftigst, wie wir Dinge finden.","portrait":"Unternehmer"}

Profile: Führt mit ihren Geschwistern ein Süßwaren-Familienunternehmen in vierter Generation
Tim's note: none
Output: {"reason":"ihr ein Familienunternehmen pflegt, und weil damit ganz viel Verantwortung verbunden ist.","portrait":"Unternehmerin"}

Profile: Mitgründerin eines Labels, das Kleidung aus Stoffresten macht
Tim's note: none
Output: {"reason":"ihr versucht ein total schwieriges Recycling Problem zu lösen.","portrait":"Gründerin"}

Profile: Geschäftsführerin eines Feinkostladens mit eigener Schokoladenmarke, seit 2019
Tim's note: none
Output: {"reason":"du seit Jahren einen echten Laden führst.","portrait":"Ladeninhaberin"}

Profile: Mitgründer einer Agentur für Videoproduktion und Social Media Content
Tim's note: none
Output: {"reason":"ich selbst Videos produziere.","portrait":"Macher"}

Profile: Gründerin einer Software, die Behördenprozesse vereinfacht
Tim's note: none
Output: {"reason":"du eine der wenigen bist, die etwas gegen diversen bürokratischen Wahnsinn macht. 🫠","portrait":"Gründerin"}

Profile: Immobilienmaklerin, nach über 20 Jahren als Angestellte seit 2017 selbstständig
Tim's note: none
Output: {"reason":"du nach vielen Jahren im Angestelltenverhältnis den Schritt in die Selbstständigkeit gewagt hast.","portrait":"Maklerin"}

Profile:
{{profile}}

Tim's note: {{notes}}
Output:`

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func defaultOf(key string) (Default, bool) {
	for _, d := range Defaults {
		if d.Key == key {
			return d, true
		}
	}
	return Default{}, false
}

// Setting is one setting as Settings shows it.
type Setting struct {
	Key         string          `json:"key"`
	Value       json.RawMessage `json:"value"`
	Description string          `json:"description"`
	UpdatedAt   time.Time       `json:"updated_at,omitzero"`
	// Min is the least a number setting takes, so the window's arrow
	// keys step no lower, and nil for any other kind.
	Min *int `json:"min,omitempty"`
}

// AllSettings lists every setting with its value now.
func (d *Data) AllSettings() []Setting {
	out := make([]Setting, 0, len(Defaults))
	for _, def := range Defaults {
		s := Setting{Key: def.Key, Value: json.RawMessage(def.Value), Description: def.Description}
		if kindOf(s.Value) == "number" {
			least := least(def.Key)
			s.Min = &least
		}
		if v, ok := d.Settings[def.Key]; ok {
			s.Value, s.UpdatedAt = v.Value, v.UpdatedAt
		}
		out = append(out, s)
	}
	return out
}

// Setting gives one setting.
func (d *Data) Setting(key string) (Setting, bool) {
	for _, s := range d.AllSettings() {
		if s.Key == key {
			return s, true
		}
	}
	return Setting{}, false
}

// SetSetting changes a setting. The value must be of the same kind as its
// default, a whole number of 0 or more where the default is a number, and
// a value equal to the default takes the change back.
func (d *Data) SetSetting(key string, value json.RawMessage, at time.Time) error {
	def, ok := defaultOf(key)
	if !ok {
		return fmt.Errorf("there is no setting %s", key)
	}
	if kindOf(value) != kindOf(json.RawMessage(def.Value)) {
		return fmt.Errorf("%s takes a %s", key, kindOf(json.RawMessage(def.Value)))
	}
	if key == FirstMessagePrompt {
		var prompt string
		if err := json.Unmarshal(value, &prompt); err != nil || !strings.Contains(prompt, ProfileField) {
			return fmt.Errorf("the prompt needs %s, where the profile goes", ProfileField)
		}
		if err := Invisible(prompt, "\n\t"); err != nil {
			return fmt.Errorf("the prompt holds %w", err)
		}
	}
	if key == JudgeBrief {
		var brief string
		if err := json.Unmarshal(value, &brief); err != nil || strings.TrimSpace(brief) == "" {
			return errors.New("the brief needs some words on whom you look for")
		}
		if err := Invisible(brief, "\n\t"); err != nil {
			return fmt.Errorf("the brief holds %w", err)
		}
	}
	if key == HomeCity {
		var city string
		if err := json.Unmarshal(value, &city); err != nil {
			return err
		}
		if city = strings.TrimSpace(city); city != "" {
			known := place.CityOf(city)
			if _, ok := place.Km(known, known); !ok {
				return fmt.Errorf("%q is no city in NRW the app knows, like Köln, Bonn or Düsseldorf", city)
			}
			city = known
		}
		value = json.RawMessage(mustJSON(city))
	}
	if kindOf(value) == "number" {
		var n float64
		if err := json.Unmarshal(value, &n); err != nil || n < 0 {
			return fmt.Errorf("%s takes a number of 0 or more", key)
		}
		if n != math.Trunc(n) {
			return fmt.Errorf("%s takes a whole number", key)
		}
		if least := least(key); n < float64(least) {
			return fmt.Errorf("%s takes %d day or more", key, least)
		}
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, value); err != nil {
		return err
	}
	if compact.String() == def.Value {
		delete(d.Settings, key)
		return nil
	}
	d.Settings[key] = SettingValue{Value: compact.Bytes(), UpdatedAt: at}
	return nil
}

// least is the least a number setting takes: 0, and 1 for NewDays, since
// New for no day would always be empty.
func least(key string) int {
	if key == NewDays {
		return 1
	}
	return 0
}

func kindOf(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return "nothing"
	}
	switch v.(type) {
	case float64:
		return "number"
	case bool:
		return "yes or no"
	case string:
		return "text"
	case []any:
		return "list"
	case map[string]any:
		return "set of values"
	}
	return "nothing"
}

// Int gives a setting as a whole number, at most math.MaxInt32, since a
// larger number would not turn into an int the same way everywhere.
func (d *Data) Int(key string) int {
	s, _ := d.Setting(key)
	var f float64
	if json.Unmarshal(s.Value, &f) != nil {
		return 0
	}
	return int(min(f, math.MaxInt32))
}

// maxDays is the most days a duration holds, a little under 300 years.
const maxDays = math.MaxInt64 / int64(24*time.Hour)

// Days gives a setting in days as a duration. A number of days too large
// for one is as many as fit, so it never turns negative.
func (d *Data) Days(key string) time.Duration {
	return time.Duration(min(int64(d.Int(key)), maxDays)) * 24 * time.Hour
}

// Text gives a setting that is text.
func (d *Data) Text(key string) string {
	s, _ := d.Setting(key)
	var t string
	if json.Unmarshal(s.Value, &t) != nil {
		return ""
	}
	return t
}
