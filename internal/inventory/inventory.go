// Package inventory holds the records a forest inventory is made of.
//
// A plantation record is a measurement of one stem in one plot in one year, and almost
// everything that goes wrong downstream goes wrong because such a record was accepted
// when it should not have been. A stem recorded as alive with no diameter, a measurement
// taken before the trees were planted, the same stem entered twice under two species:
// each of those quietly changes a survival rate or a carbon total, and none of them is
// visible in a summary. So the records carry their own validation, and nothing here
// hands out a slice that the caller does not own.
package inventory

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Status is the state a stem was found in.
type Status string

// The recorded states of a stem.
const (
	// StatusLive is a living stem, which is the only state that carries measurements.
	StatusLive Status = "live"
	// StatusDead is a stem found dead in place.
	StatusDead Status = "dead"
	// StatusMissing is a planting position with no stem at all, which counts against
	// survival just as a dead stem does but has nothing to measure.
	StatusMissing Status = "missing"
)

// ParseStatus reads a status, accepting any capitalisation.
func ParseStatus(text string) (Status, error) {
	switch Status(strings.ToLower(strings.TrimSpace(text))) {
	case StatusLive:
		return StatusLive, nil
	case StatusDead:
		return StatusDead, nil
	case StatusMissing:
		return StatusMissing, nil
	default:
		return "", fmt.Errorf("%q is not a stem status; use live, dead or missing", text)
	}
}

// Statuses returns the three states in report order.
func Statuses() []Status { return []Status{StatusLive, StatusDead, StatusMissing} }

// Stem is one measurement of one planting position.
type Stem struct {
	// ID identifies the planting position across inventories, which is what makes a
	// growth increment possible at all.
	ID string
	// PlotID names the plot the position belongs to.
	PlotID string
	// Cohort names the planting the position belongs to.
	Cohort string
	// Species is the planted species.
	Species string
	// PlantedYear and MeasuredYear are calendar years.
	PlantedYear  int
	MeasuredYear int
	// DiameterCm is the diameter at breast height. It is zero for a stem that is not
	// alive, and for a live stem too young to have reached breast height.
	DiameterCm float64
	// HeightM is the total height.
	HeightM float64
	// Status is the state the stem was found in.
	Status Status
}

// Age is how many growing seasons the stem had at measurement.
func (s Stem) Age() int { return s.MeasuredYear - s.PlantedYear }

// IsLive reports whether the stem was alive at measurement.
func (s Stem) IsLive() bool { return s.Status == StatusLive }

// Measured reports whether the stem carries a diameter worth using.
func (s Stem) Measured() bool { return s.IsLive() && s.DiameterCm > 0 }

// Validate checks one record for the mistakes that a summary would hide.
func (s Stem) Validate() error {
	if strings.TrimSpace(s.ID) == "" {
		return fmt.Errorf("a stem needs an identifier")
	}
	if strings.TrimSpace(s.PlotID) == "" {
		return fmt.Errorf("stem %s needs a plot", s.ID)
	}
	if strings.TrimSpace(s.Cohort) == "" {
		return fmt.Errorf("stem %s needs a cohort", s.ID)
	}
	if strings.TrimSpace(s.Species) == "" {
		return fmt.Errorf("stem %s needs a species", s.ID)
	}
	if s.PlantedYear < 1900 || s.PlantedYear > 2200 {
		return fmt.Errorf("stem %s was planted in %d, which is outside the recorded range", s.ID, s.PlantedYear)
	}
	if s.MeasuredYear < s.PlantedYear {
		return fmt.Errorf("stem %s was measured in %d, before it was planted in %d",
			s.ID, s.MeasuredYear, s.PlantedYear)
	}
	if _, err := ParseStatus(string(s.Status)); err != nil {
		return fmt.Errorf("stem %s: %w", s.ID, err)
	}
	if s.DiameterCm < 0 {
		return fmt.Errorf("stem %s has a negative diameter", s.ID)
	}
	if s.HeightM < 0 {
		return fmt.Errorf("stem %s has a negative height", s.ID)
	}
	if !s.IsLive() && (s.DiameterCm > 0 || s.HeightM > 0) {
		return fmt.Errorf("stem %s is %s but carries measurements", s.ID, s.Status)
	}
	if s.IsLive() && s.HeightM == 0 {
		return fmt.Errorf("stem %s is live but has no height", s.ID)
	}
	if s.DiameterCm > 300 {
		return fmt.Errorf("stem %s has a diameter of %g cm, which is not a plantation stem",
			s.ID, s.DiameterCm)
	}
	if s.HeightM > 120 {
		return fmt.Errorf("stem %s has a height of %g m, which is not a plantation stem",
			s.ID, s.HeightM)
	}
	return nil
}

// Plot is a measured area of ground.
type Plot struct {
	// ID names the plot.
	ID string
	// AreaSquareMetres is the measured area of the plot. Plantation plots are small, so
	// the recorded unit is square metres and every per hectare figure has to be scaled.
	AreaSquareMetres float64
	// Stratum groups plots that were laid out to represent the same conditions.
	Stratum string
}

// SquareMetresPerHectare is the conversion every per hectare figure needs.
const SquareMetresPerHectare = 10000.0

// AreaHectares is the plot area in hectares.
func (p Plot) AreaHectares() float64 { return p.AreaSquareMetres / SquareMetresPerHectare }

// Validate checks one plot.
func (p Plot) Validate() error {
	if strings.TrimSpace(p.ID) == "" {
		return fmt.Errorf("a plot needs an identifier")
	}
	if strings.TrimSpace(p.Stratum) == "" {
		return fmt.Errorf("plot %s needs a stratum", p.ID)
	}
	if p.AreaSquareMetres <= 0 {
		return fmt.Errorf("plot %s has an area of %g square metres", p.ID, p.AreaSquareMetres)
	}
	if p.AreaSquareMetres > SquareMetresPerHectare {
		return fmt.Errorf("plot %s covers %g square metres, which is more than a hectare",
			p.ID, p.AreaSquareMetres)
	}
	return nil
}

// Inventory is a set of plots with the stems measured in them.
type Inventory struct {
	Plots []Plot
	Stems []Stem
}

// Clone returns an independent copy.
func (i Inventory) Clone() Inventory {
	return Inventory{
		Plots: append([]Plot(nil), i.Plots...),
		Stems: append([]Stem(nil), i.Stems...),
	}
}

// PlotByID finds a plot.
func (i Inventory) PlotByID(id string) (Plot, bool) {
	for _, plot := range i.Plots {
		if plot.ID == id {
			return plot, true
		}
	}
	return Plot{}, false
}

// Validate checks the inventory as a whole: every record on its own, every plot
// reference resolving, and no planting position measured twice in one year.
func (i Inventory) Validate() error {
	if len(i.Plots) == 0 {
		return fmt.Errorf("an inventory needs at least one plot")
	}
	if len(i.Stems) == 0 {
		return fmt.Errorf("an inventory needs at least one stem record")
	}
	seenPlots := map[string]bool{}
	for _, plot := range i.Plots {
		if err := plot.Validate(); err != nil {
			return err
		}
		if seenPlots[plot.ID] {
			return fmt.Errorf("plot %s appears twice", plot.ID)
		}
		seenPlots[plot.ID] = true
	}
	type key struct {
		id   string
		year int
	}
	seenStems := map[key]bool{}
	for _, stem := range i.Stems {
		if err := stem.Validate(); err != nil {
			return err
		}
		if !seenPlots[stem.PlotID] {
			return fmt.Errorf("stem %s names plot %s, which is not in the inventory", stem.ID, stem.PlotID)
		}
		current := key{id: stem.ID, year: stem.MeasuredYear}
		if seenStems[current] {
			return fmt.Errorf("stem %s is recorded twice in %d", stem.ID, stem.MeasuredYear)
		}
		seenStems[current] = true
	}
	return nil
}

// Years returns the measurement years present, in increasing order.
func (i Inventory) Years() []int {
	seen := map[int]bool{}
	for _, stem := range i.Stems {
		seen[stem.MeasuredYear] = true
	}
	out := make([]int, 0, len(seen))
	for year := range seen {
		out = append(out, year)
	}
	sort.Ints(out)
	return out
}

// InYear returns the stems measured in one year.
func (i Inventory) InYear(year int) []Stem {
	return Filter(i.Stems, func(stem Stem) bool { return stem.MeasuredYear == year })
}

// InPlot returns the stems of one plot.
func (i Inventory) InPlot(id string) []Stem {
	return Filter(i.Stems, func(stem Stem) bool { return stem.PlotID == id })
}

// Filter returns the stems the predicate keeps. The result is a new slice, because a
// caller that filters an inventory down to its survivors still needs the inventory it
// filtered.
func Filter(stems []Stem, keep func(Stem) bool) []Stem {
	out := make([]Stem, 0, len(stems))
	for _, stem := range stems {
		if keep(stem) {
			out = append(out, stem)
		}
	}
	return out
}

// Live returns the living stems.
func Live(stems []Stem) []Stem {
	return Filter(stems, func(stem Stem) bool { return stem.IsLive() })
}

// Species returns the distinct species in alphabetical order.
func Species(stems []Stem) []string {
	seen := map[string]bool{}
	for _, stem := range stems {
		seen[stem.Species] = true
	}
	out := make([]string, 0, len(seen))
	for species := range seen {
		out = append(out, species)
	}
	sort.Strings(out)
	return out
}

// Cohorts returns the distinct cohorts in alphabetical order.
func Cohorts(stems []Stem) []string {
	seen := map[string]bool{}
	for _, stem := range stems {
		seen[stem.Cohort] = true
	}
	out := make([]string, 0, len(seen))
	for cohort := range seen {
		out = append(out, cohort)
	}
	sort.Strings(out)
	return out
}

// CountByStatus counts the stems in each state.
func CountByStatus(stems []Stem) map[Status]int {
	out := map[Status]int{}
	for _, stem := range stems {
		out[stem.Status]++
	}
	return out
}

// CountBySpecies counts the stems of each species.
func CountBySpecies(stems []Stem) map[string]int {
	out := map[string]int{}
	for _, stem := range stems {
		out[stem.Species]++
	}
	return out
}

// ParseStems reads a tab or comma separated stem table with one record per line and the
// columns id, plot, cohort, species, planted, measured, diameter, height, status. A line
// starting with a hash is a comment.
func ParseStems(text string) ([]Stem, error) {
	out := []Stem{}
	for number, line := range strings.Split(text, "\n") {
		fields, skip, err := splitRow(line, 9)
		if err != nil {
			return nil, fmt.Errorf("stem line %d: %w", number+1, err)
		}
		if skip {
			continue
		}
		planted, err := strconv.Atoi(fields[4])
		if err != nil {
			return nil, fmt.Errorf("stem line %d: planted year %q is not a number", number+1, fields[4])
		}
		measured, err := strconv.Atoi(fields[5])
		if err != nil {
			return nil, fmt.Errorf("stem line %d: measured year %q is not a number", number+1, fields[5])
		}
		diameter, err := strconv.ParseFloat(fields[6], 64)
		if err != nil {
			return nil, fmt.Errorf("stem line %d: diameter %q is not a number", number+1, fields[6])
		}
		height, err := strconv.ParseFloat(fields[7], 64)
		if err != nil {
			return nil, fmt.Errorf("stem line %d: height %q is not a number", number+1, fields[7])
		}
		status, err := ParseStatus(fields[8])
		if err != nil {
			return nil, fmt.Errorf("stem line %d: %w", number+1, err)
		}
		out = append(out, Stem{
			ID:           fields[0],
			PlotID:       fields[1],
			Cohort:       fields[2],
			Species:      fields[3],
			PlantedYear:  planted,
			MeasuredYear: measured,
			DiameterCm:   diameter,
			HeightM:      height,
			Status:       status,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no stem records were given")
	}
	return out, nil
}

// ParsePlots reads a plot table with the columns id, area in square metres, stratum.
func ParsePlots(text string) ([]Plot, error) {
	out := []Plot{}
	for number, line := range strings.Split(text, "\n") {
		fields, skip, err := splitRow(line, 3)
		if err != nil {
			return nil, fmt.Errorf("plot line %d: %w", number+1, err)
		}
		if skip {
			continue
		}
		area, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			return nil, fmt.Errorf("plot line %d: area %q is not a number", number+1, fields[1])
		}
		out = append(out, Plot{ID: fields[0], AreaSquareMetres: area, Stratum: fields[2]})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no plot records were given")
	}
	return out, nil
}

// splitRow splits one line of a table, reporting whether the line should be skipped.
func splitRow(line string, want int) ([]string, bool, error) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return nil, true, nil
	}
	separator := "\t"
	if !strings.Contains(trimmed, "\t") {
		separator = ","
	}
	parts := strings.Split(trimmed, separator)
	fields := make([]string, 0, len(parts))
	for _, part := range parts {
		fields = append(fields, strings.TrimSpace(part))
	}
	if len(fields) != want {
		return nil, false, fmt.Errorf("has %d field(s), want %d", len(fields), want)
	}
	return fields, false, nil
}
