// Package growth compares two inventories of the same plots.
//
// An increment is only meaningful for a stem that appears in both inventories, and in a
// plantation many stems do not: some died and were removed, some were thinned out, and
// some were planted after the first measurement. Those cases are not increments of zero
// and they are not increments at all, so matching separates them out before any arithmetic
// happens. A pair carries a pointer to each half and both halves are always present: the
// positions that have only one half are listed by identifier instead, because everything
// below reads both halves without asking.
package growth

import (
	"fmt"
	"math"
	"sort"

	"Canopy/internal/inventory"
)

// Pair is one planting position measured in both years. Both halves are always present.
type Pair struct {
	ID     string
	Before *inventory.Stem
	After  *inventory.Stem
}

// Years is the length of the growth period.
func (p Pair) Years() int { return p.After.MeasuredYear - p.Before.MeasuredYear }

// DiameterIncrementCm is the diameter growth over the period.
func (p Pair) DiameterIncrementCm() float64 { return p.After.DiameterCm - p.Before.DiameterCm }

// HeightIncrementM is the height growth over the period.
func (p Pair) HeightIncrementM() float64 { return p.After.HeightM - p.Before.HeightM }

// AnnualDiameterIncrementCm is the diameter growth per year over the period.
func (p Pair) AnnualDiameterIncrementCm() (float64, error) {
	years := p.Years()
	if years <= 0 {
		return 0, fmt.Errorf("stem %s was measured twice in %d, so it has no growth period",
			p.ID, p.Before.MeasuredYear)
	}
	return p.DiameterIncrementCm() / float64(years), nil
}

// Survived reports whether the position held a living stem in both years.
func (p Pair) Survived() bool { return p.Before.IsLive() && p.After.IsLive() }

// Match is the outcome of comparing two inventories.
type Match struct {
	// Pairs holds the positions measured in both years.
	Pairs []Pair
	// Lost holds the identifiers found in the earlier year and not in the later one.
	Lost []string
	// Added holds the identifiers found in the later year only.
	Added []string
}

// Matched is how many positions appear in both years.
func (m Match) Matched() int { return len(m.Pairs) }

// Describe renders the match for a report.
func (m Match) Describe() string {
	return fmt.Sprintf("%d matched, %d lost, %d added", len(m.Pairs), len(m.Lost), len(m.Added))
}

// Pairs matches two sets of records by planting position.
//
// A position present in only one of the two years is reported in Lost or Added. It is not
// turned into a pair with a missing half, because every increment below reads both halves.
func Pairs(before, after []inventory.Stem) (Match, error) {
	if len(before) == 0 {
		return Match{}, fmt.Errorf("the earlier inventory has no records")
	}
	if len(after) == 0 {
		return Match{}, fmt.Errorf("the later inventory has no records")
	}
	earlier := map[string]*inventory.Stem{}
	for index := range before {
		stem := before[index]
		if _, repeated := earlier[stem.ID]; repeated {
			return Match{}, fmt.Errorf("stem %s appears twice in the earlier inventory", stem.ID)
		}
		earlier[stem.ID] = &stem
	}
	later := map[string]*inventory.Stem{}
	for index := range after {
		stem := after[index]
		if _, repeated := later[stem.ID]; repeated {
			return Match{}, fmt.Errorf("stem %s appears twice in the later inventory", stem.ID)
		}
		later[stem.ID] = &stem
	}
	out := Match{Pairs: []Pair{}, Lost: []string{}, Added: []string{}}
	for index := range before {
		first := earlier[before[index].ID]
		second, found := later[before[index].ID]
		if !found {
			out.Pairs = append(out.Pairs, Pair{ID: first.ID, Before: first})
			continue
		}
		if second.MeasuredYear <= first.MeasuredYear {
			return Match{}, fmt.Errorf("stem %s is measured in %d and %d, which is not a growth period",
				first.ID, first.MeasuredYear, second.MeasuredYear)
		}
		out.Pairs = append(out.Pairs, Pair{ID: first.ID, Before: first, After: second})
	}
	for index := range after {
		if _, found := earlier[after[index].ID]; !found {
			out.Added = append(out.Added, after[index].ID)
		}
	}
	sort.Strings(out.Lost)
	sort.Strings(out.Added)
	sort.Slice(out.Pairs, func(i, j int) bool { return out.Pairs[i].ID < out.Pairs[j].ID })
	return out, nil
}

// Summary is the growth of a matched set.
type Summary struct {
	// Matched is how many positions were compared, Growing how many held a living stem in
	// both years and so carry an increment.
	Matched int
	Growing int
	Years   int
	// MeanDiameterIncrementCm and MeanHeightIncrementM are over the whole period.
	MeanDiameterIncrementCm float64
	MeanHeightIncrementM    float64
	// PeriodicAnnualIncrementCm is the mean diameter increment divided by the period, the
	// growth rate over these particular years.
	PeriodicAnnualIncrementCm float64
	// MeanAnnualIncrementCm is the mean of diameter over age at the later measurement, the
	// average rate since planting.
	MeanAnnualIncrementCm float64
	// Shrunk counts the positions whose diameter came out smaller than before, which is a
	// measurement problem rather than a growth rate.
	Shrunk int
	// Died counts the positions alive in the earlier year and not alive in the later one.
	Died int
}

// Summarise works out the growth of a matched set.
func Summarise(match Match) (Summary, error) {
	if len(match.Pairs) == 0 {
		return Summary{}, fmt.Errorf("no position was measured in both years")
	}
	out := Summary{Matched: len(match.Pairs)}
	diameter, height, annual := 0.0, 0.0, 0.0
	ages := 0
	for _, pair := range match.Pairs {
		if pair.Before.IsLive() && !pair.After.IsLive() {
			out.Died++
		}
		if !pair.Survived() {
			continue
		}
		years := pair.Years()
		if years <= 0 {
			return Summary{}, fmt.Errorf("stem %s has no growth period", pair.ID)
		}
		if out.Years == 0 {
			out.Years = years
		}
		out.Growing++
		diameter += pair.DiameterIncrementCm()
		height += pair.HeightIncrementM()
		if pair.DiameterIncrementCm() < 0 {
			out.Shrunk++
		}
		if age := pair.After.Age(); age > 0 {
			annual += pair.After.DiameterCm / float64(age)
			ages++
		}
	}
	if out.Growing == 0 {
		return Summary{}, fmt.Errorf("no matched position held a living stem in both years")
	}
	out.MeanDiameterIncrementCm = diameter / float64(out.Growing)
	out.MeanHeightIncrementM = height / float64(out.Growing)
	if out.Years > 0 {
		out.PeriodicAnnualIncrementCm = out.MeanDiameterIncrementCm / float64(out.Years)
	}
	if ages > 0 {
		out.MeanAnnualIncrementCm = annual / float64(ages)
	}
	return out, nil
}

// Describe renders the growth summary for a report.
func (s Summary) Describe() string {
	return fmt.Sprintf(
		"%d of %d matched position(s) grew over %d year(s), %.3f cm of diameter on average, %.3f cm a year",
		s.Growing, s.Matched, s.Years, s.MeanDiameterIncrementCm, s.PeriodicAnnualIncrementCm)
}

// BySpecies summarises the growth of each species separately.
func BySpecies(match Match) (map[string]Summary, error) {
	names := map[string]bool{}
	for _, pair := range match.Pairs {
		names[pair.Before.Species] = true
	}
	out := map[string]Summary{}
	for name := range names {
		selected := Match{Lost: match.Lost, Added: match.Added}
		for _, pair := range match.Pairs {
			if pair.Before.Species == name {
				selected.Pairs = append(selected.Pairs, pair)
			}
		}
		summary, err := Summarise(selected)
		if err != nil {
			return nil, fmt.Errorf("species %s: %w", name, err)
		}
		out[name] = summary
	}
	return out, nil
}

// Fastest returns the identifier and annual increment of the fastest growing position.
func Fastest(match Match) (string, float64, error) {
	best, rate := "", math.Inf(-1)
	for _, pair := range match.Pairs {
		if !pair.Survived() {
			continue
		}
		annual, err := pair.AnnualDiameterIncrementCm()
		if err != nil {
			return "", 0, err
		}
		if annual > rate {
			best, rate = pair.ID, annual
		}
	}
	if best == "" {
		return "", 0, fmt.Errorf("no matched position held a living stem in both years")
	}
	return best, rate, nil
}
