package store

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/timmrkz/speakertrail/internal/place"
	"github.com/timmrkz/speakertrail/internal/rubric"
)

// SpreadKm is how far from Where you are Spread asks a city at most. Tim
// connected with 31 % of the people under 20 km away and 12 % of those
// 40 km or more, report of 6 December 2026: "Essen is a bit far from
// me".
const SpreadKm = 50

// Spread makes up to n new profile searches for a run that has room, so
// Run always searches, even when no search is due (Tim, 27 November 2026:
// "I need to search for more people. Doesn't matter whether a search is
// due"). Each asks a kind of person that led to connections, like
// "Gründer unter 30" of "Gründer unter 30 Köln", in a city of NRW it was
// never asked in. The kinds go by their rate, connected out of decided
// with rateDoubt, the best first, and take turns, each its nearest city
// to Where you are first, and none further than SpreadKm. Only the big
// cities are asked, see place.BigCities. A new search keeps the search
// it was made from, so Searches can say so, and is paused like any
// other. Nothing is made from a kind with no connection yet, from one
// whose rate is below the overall rate, from one with more searches
// paused than searches Tim added still going, nor with words an
// exclusion leaves out. Tim's report of 6 December 2026: Spread had
// taken the kinds with the most connections, so 33 of its 45 searches
// asked the general founder kinds, at 25 %, and 12 the makers, at 47 %.
// Searches in Dortmund, Essen and Bonn led to 10 to 11 %.
func (d *Data) Spread(n int, at time.Time) []*Search {
	if n <= 0 {
		return nil
	}
	type kind struct {
		name                string
		connected, rejected int
		paused, going       int
		from                *Search
		fromConnected       int
		asked               map[string]bool
	}
	yields := d.Yields()
	kinds := map[string]*kind{}
	var order []*kind
	for _, s := range d.Searches {
		name, city := place.Split(s.Query)
		if city == "" || name == "" {
			continue
		}
		key := strings.ToLower(name)
		k := kinds[key]
		if k == nil {
			k = &kind{name: name, asked: map[string]bool{}}
			kinds[key] = k
			order = append(order, k)
		}
		k.asked[city] = true
		// A search a run made never speaks for its kind, only against it
		// when paused, so pausing the searches Tim added stops a kind
		// however far it spread.
		switch {
		case s.Status == "retired":
			k.paused++
		case s.From == "":
			k.going++
		}
		y := yields[s.ID]
		k.connected += y.Connected
		k.rejected += y.Rejected
		if k.from == nil || y.Connected > k.fromConnected {
			k.from, k.fromConnected = s, y.Connected
		}
	}
	phrases := d.Phrases()
	overall, _ := d.ConnectRate()
	rate := func(k *kind) float64 { return likelyRate(k.connected, k.rejected, overall) }
	order = slices.DeleteFunc(order, func(k *kind) bool {
		_, excluded := rubric.Excluded(k.name, phrases)
		return k.connected == 0 || k.paused > k.going || excluded || rate(k) < overall
	})
	slices.SortStableFunc(order, func(a, b *kind) int {
		return cmp.Or(cmp.Compare(rate(b), rate(a)), cmp.Compare(b.connected, a.connected))
	})
	if len(order) == 0 {
		return nil
	}
	// The nearest cities first. Until Where you are is set, the biggest.
	cities := slices.Clone(place.NRWCities[:place.BigCities])
	if home := d.Text(HomeCity); home != "" {
		km := map[string]float64{}
		for _, c := range cities {
			if v, ok := place.Km(home, c); ok {
				km[c] = v
			}
		}
		if len(km) == len(cities) {
			slices.SortStableFunc(cities, func(a, b string) int { return cmp.Compare(km[a], km[b]) })
			cities = slices.DeleteFunc(cities, func(c string) bool { return km[c] > SpreadKm })
		}
	}
	var out []*Search
	for len(out) < n {
		made := false
		for _, k := range order {
			if len(out) == n {
				break
			}
			for _, c := range cities {
				if k.asked[c] {
					continue
				}
				k.asked[c] = true
				s, err := d.AddSearch(k.name+" "+c, 0, at)
				if err != nil {
					// There already under other spaces or capitals, or too long.
					continue
				}
				s.From = k.from.Query
				out = append(out, s)
				made = true
				break
			}
		}
		if !made {
			break
		}
	}
	return out
}
