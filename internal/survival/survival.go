// Package survival compares what was planted with what is still standing.
//
// A survival rate is a fraction with a numerator and a denominator that come from
// different documents: the living stems come from the latest inventory, and the planted
// count comes from the planting record written years earlier. That is the whole difficulty.
// The denominator is not the number of records found in the plot, because a planting
// position with nothing on it leaves no record to find; and the numerator has to be
// counted within the same cohort as the denominator, or a plot with two plantings reports
// one of them as thriving and the other as dead.
package survival

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"Canopy/internal/inventory"
)

// Planting is the record of what went into the ground.
type Planting struct {
	Cohort  string
	PlotID  string
	Species string
	Year    int
	Planted int
}

// Validate checks one planting record.
func (p Planting) Validate() error {
	if strings.TrimSpace(p.Cohort) == "" {
		return fmt.Errorf("a planting needs a cohort")
	}
	if strings.TrimSpace(p.PlotID) == "" {
		return fmt.Errorf("planting %s needs a plot", p.Cohort)
	}
	if strings.TrimSpace(p.Species) == "" {
		return fmt.Errorf("planting %s needs a species", p.Cohort)
	}
	if p.Year < 1900 || p.Year > 2200 {
		return fmt.Errorf("planting %s is dated %d", p.Cohort, p.Year)
	}
	if p.Planted <= 0 {
		return fmt.Errorf("planting %s put %d stems in the ground", p.Cohort, p.Planted)
	}
	return nil
}

// ParsePlantings reads a planting table with the columns cohort, plot, species, year and
// planted. A line starting with a hash is a comment.
func ParsePlantings(text string) ([]Planting, error) {
	out := []Planting{}
	for number, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		separator := "\t"
		if !strings.Contains(trimmed, "\t") {
			separator = ","
		}
		parts := strings.Split(trimmed, separator)
		if len(parts) != 5 {
			return nil, fmt.Errorf("planting line %d has %d field(s), want 5", number+1, len(parts))
		}
		for index := range parts {
			parts[index] = strings.TrimSpace(parts[index])
		}
		year, err := strconv.Atoi(parts[3])
		if err != nil {
			return nil, fmt.Errorf("planting line %d: year %q is not a number", number+1, parts[3])
		}
		planted, err := strconv.Atoi(parts[4])
		if err != nil {
			return nil, fmt.Errorf("planting line %d: planted count %q is not a number", number+1, parts[4])
		}
		record := Planting{
			Cohort:  parts[0],
			PlotID:  parts[1],
			Species: parts[2],
			Year:    year,
			Planted: planted,
		}
		if err := record.Validate(); err != nil {
			return nil, fmt.Errorf("planting line %d: %w", number+1, err)
		}
		out = append(out, record)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no planting records were given")
	}
	return out, nil
}

// CohortSummary is what became of one planting.
type CohortSummary struct {
	Cohort  string
	PlotID  string
	Species string
	Year    int
	Planted int
	// Live, Dead and Missing count the records of this cohort in the assessed year.
	Live    int
	Dead    int
	Missing int
	// Unaccounted is the planted positions with no record at all, which count against
	// survival exactly as a missing stem does.
	Unaccounted int
	// SurvivalRate is the living stems over the planted count.
	SurvivalRate float64
	// ReplantNeeded records that the rate fell below the threshold.
	ReplantNeeded bool
}

// ByCohort works out what became of every planting, using the records of the given year.
//
// The living stems of a cohort are counted within that cohort only. Counting them across
// the whole inventory would credit every planting with every survivor.
func ByCohort(plantings []Planting, stems []inventory.Stem, year int, threshold float64) ([]CohortSummary, error) {
	if len(plantings) == 0 {
		return nil, fmt.Errorf("no planting records were given")
	}
	if threshold < 0 || threshold > 1 {
		return nil, fmt.Errorf("a replanting threshold has to lie between 0 and 1, got %g", threshold)
	}
	assessed := inventory.Filter(stems, func(stem inventory.Stem) bool {
		return stem.MeasuredYear == year
	})
	if len(assessed) == 0 {
		return nil, fmt.Errorf("no stem was measured in %d", year)
	}
	out := make([]CohortSummary, 0, len(plantings))
	for _, planting := range plantings {
		if err := planting.Validate(); err != nil {
			return nil, err
		}
		records := inventory.Filter(assessed, func(stem inventory.Stem) bool {
			return stem.Cohort == planting.Cohort
		})
		summary := CohortSummary{
			Cohort:  planting.Cohort,
			PlotID:  planting.PlotID,
			Species: planting.Species,
			Year:    planting.Year,
			Planted: planting.Planted,
		}
		for _, stem := range records {
			switch stem.Status {
			case inventory.StatusLive:
				summary.Live++
			case inventory.StatusDead:
				summary.Dead++
			case inventory.StatusMissing:
				summary.Missing++
			}
		}
		summary.Unaccounted = planting.Planted - len(records)
		if summary.Unaccounted < 0 {
			return nil, fmt.Errorf("cohort %s has %d record(s) in %d but only %d planted stem(s)",
				planting.Cohort, len(records), year, planting.Planted)
		}
		summary.SurvivalRate = float64(summary.Live) / float64(planting.Planted)
		summary.ReplantNeeded = summary.SurvivalRate < threshold
		out = append(out, summary)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Cohort < out[j].Cohort })
	return out, nil
}

// Overall is the survival of every planting taken together.
type Overall struct {
	Cohorts        int
	Planted        int
	Live           int
	Dead           int
	Missing        int
	Unaccounted    int
	SurvivalRate   float64
	NeedReplanting int
	WorstCohort    string
	WorstRate      float64
}

// Summarise adds up the cohorts.
func Summarise(summaries []CohortSummary) (Overall, error) {
	if len(summaries) == 0 {
		return Overall{}, fmt.Errorf("no cohort was summarised")
	}
	out := Overall{Cohorts: len(summaries), WorstRate: 1}
	for _, summary := range summaries {
		out.Planted += summary.Planted
		out.Live += summary.Live
		out.Dead += summary.Dead
		out.Missing += summary.Missing
		out.Unaccounted += summary.Unaccounted
		if summary.ReplantNeeded {
			out.NeedReplanting++
		}
		if summary.SurvivalRate <= out.WorstRate {
			out.WorstRate = summary.SurvivalRate
			out.WorstCohort = summary.Cohort
		}
	}
	if out.Planted == 0 {
		return Overall{}, fmt.Errorf("the cohorts planted no stems")
	}
	out.SurvivalRate = float64(out.Live) / float64(out.Planted)
	return out, nil
}

// Describe renders the overall survival for a report.
func (o Overall) Describe() string {
	return fmt.Sprintf("%d cohort(s), %d of %d planted stems alive (%.1f%%), %d cohort(s) below the threshold",
		o.Cohorts, o.Live, o.Planted, 100*o.SurvivalRate, o.NeedReplanting)
}
