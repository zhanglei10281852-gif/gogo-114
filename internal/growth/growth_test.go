package growth

import (
	"math"
	"strings"
	"testing"

	"Canopy/internal/inventory"
)

// close fails the test unless two numbers agree to the given tolerance.
func close(t *testing.T, got, want, tolerance float64, label string) {
	t.Helper()
	if math.Abs(got-want) > tolerance {
		t.Fatalf("%s = %g, want %g within %g", label, got, want, tolerance)
	}
}

// measured returns a living record of one position.
func measured(id, species string, year int, diameter, height float64) inventory.Stem {
	return inventory.Stem{
		ID: id, PlotID: "P1", Cohort: "C1", Species: species,
		PlantedYear: 2015, MeasuredYear: year,
		DiameterCm: diameter, HeightM: height, Status: inventory.StatusLive,
	}
}

// gone returns a dead record of one position.
func gone(id string, year int) inventory.Stem {
	return inventory.Stem{
		ID: id, PlotID: "P1", Cohort: "C1", Species: "pinus",
		PlantedYear: 2015, MeasuredYear: year, Status: inventory.StatusDead,
	}
}

// paired returns two years of records in which every position appears twice.
func paired() ([]inventory.Stem, []inventory.Stem) {
	before := []inventory.Stem{
		measured("S1", "pinus", 2019, 6, 5),
		measured("S2", "pinus", 2019, 8, 6),
		measured("S3", "quercus", 2019, 5, 4),
	}
	after := []inventory.Stem{
		measured("S1", "pinus", 2024, 10, 8),
		measured("S2", "pinus", 2024, 13, 10),
		measured("S3", "quercus", 2024, 8, 7),
	}
	return before, after
}

func TestPairArithmetic(t *testing.T) {
	first := measured("S1", "pinus", 2019, 6, 5)
	second := measured("S1", "pinus", 2024, 10, 8)
	pair := Pair{ID: "S1", Before: &first, After: &second}
	if got := pair.Years(); got != 5 {
		t.Fatalf("Years = %d, want 5", got)
	}
	close(t, pair.DiameterIncrementCm(), 4, 1e-12, "the diameter increment")
	close(t, pair.HeightIncrementM(), 3, 1e-12, "the height increment")
	annual, err := pair.AnnualDiameterIncrementCm()
	if err != nil {
		t.Fatalf("AnnualDiameterIncrementCm: %v", err)
	}
	close(t, annual, 0.8, 1e-12, "the annual diameter increment")
	if !pair.Survived() {
		t.Fatalf("two living records are a surviving position")
	}
	dead := gone("S1", 2024)
	stalled := Pair{ID: "S1", Before: &first, After: &first}
	if _, err := stalled.AnnualDiameterIncrementCm(); err == nil {
		t.Fatalf("two records in the same year have no growth period")
	}
	died := Pair{ID: "S1", Before: &first, After: &dead}
	if died.Survived() {
		t.Fatalf("a position that died did not survive")
	}
}

func TestPairsMatchesEveryPosition(t *testing.T) {
	before, after := paired()
	match, err := Pairs(before, after)
	if err != nil {
		t.Fatalf("Pairs: %v", err)
	}
	if got := match.Matched(); got != 3 {
		t.Fatalf("Matched = %d, want 3", got)
	}
	if len(match.Lost) != 0 || len(match.Added) != 0 {
		t.Fatalf("nothing was lost or added, got %v and %v", match.Lost, match.Added)
	}
	for _, pair := range match.Pairs {
		if pair.Before == nil || pair.After == nil {
			t.Fatalf("pair %s came back with a missing half", pair.ID)
		}
		if pair.Before.ID != pair.ID || pair.After.ID != pair.ID {
			t.Fatalf("pair %s holds records of %s and %s", pair.ID, pair.Before.ID, pair.After.ID)
		}
	}
	if match.Pairs[0].ID != "S1" || match.Pairs[2].ID != "S3" {
		t.Fatalf("the pairs came back out of order")
	}
	if got := match.Describe(); !strings.Contains(got, "3 matched") {
		t.Fatalf("Describe = %q", got)
	}
}

func TestPairsReportsAddedPositions(t *testing.T) {
	before, after := paired()
	after = append(after, measured("S9", "alnus", 2024, 3, 3))
	match, err := Pairs(before, after)
	if err != nil {
		t.Fatalf("Pairs: %v", err)
	}
	if got := match.Matched(); got != 3 {
		t.Fatalf("Matched = %d, want 3", got)
	}
	if len(match.Added) != 1 || match.Added[0] != "S9" {
		t.Fatalf("Added = %v, want the replanted position", match.Added)
	}
	if len(match.Lost) != 0 {
		t.Fatalf("Lost = %v, want nothing", match.Lost)
	}
}

func TestPairsRejectsBadInput(t *testing.T) {
	before, after := paired()
	if _, err := Pairs(nil, after); err == nil {
		t.Fatalf("an empty earlier inventory must be reported")
	}
	if _, err := Pairs(before, nil); err == nil {
		t.Fatalf("an empty later inventory must be reported")
	}
	repeatedBefore := append(append([]inventory.Stem(nil), before...), before[0])
	if _, err := Pairs(repeatedBefore, after); err == nil {
		t.Fatalf("a repeated position in the earlier inventory must be reported")
	}
	repeatedAfter := append(append([]inventory.Stem(nil), after...), after[0])
	if _, err := Pairs(before, repeatedAfter); err == nil {
		t.Fatalf("a repeated position in the later inventory must be reported")
	}
	backwards := []inventory.Stem{measured("S1", "pinus", 2015, 4, 3)}
	if _, err := Pairs(before, append(append([]inventory.Stem(nil), after[1:]...), backwards...)); err == nil {
		t.Fatalf("a later record measured earlier must be reported")
	}
}

func TestSummarise(t *testing.T) {
	before, after := paired()
	match, err := Pairs(before, after)
	if err != nil {
		t.Fatalf("Pairs: %v", err)
	}
	summary, err := Summarise(match)
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	if summary.Matched != 3 || summary.Growing != 3 {
		t.Fatalf("Summarise = %+v", summary)
	}
	if summary.Years != 5 {
		t.Fatalf("Years = %d, want 5", summary.Years)
	}
	// The increments are 4, 5 and 3 centimetres.
	close(t, summary.MeanDiameterIncrementCm, 4, 1e-12, "the mean diameter increment")
	close(t, summary.PeriodicAnnualIncrementCm, 0.8, 1e-12, "the periodic annual increment")
	// The heights grew by 3, 4 and 3 metres.
	close(t, summary.MeanHeightIncrementM, 10.0/3, 1e-12, "the mean height increment")
	// The mean annual increment is the diameter over the age at the later measurement.
	close(t, summary.MeanAnnualIncrementCm, (10+13+8)/9.0/3, 1e-12, "the mean annual increment")
	if summary.Died != 0 || summary.Shrunk != 0 {
		t.Fatalf("Summarise = %+v", summary)
	}
	if got := summary.Describe(); !strings.Contains(got, "3 of 3 matched position(s)") {
		t.Fatalf("Describe = %q", got)
	}
}

func TestSummariseCountsDeathsAndShrinkage(t *testing.T) {
	before := []inventory.Stem{
		measured("S1", "pinus", 2019, 6, 5),
		measured("S2", "pinus", 2019, 9, 7),
		measured("S3", "pinus", 2019, 7, 6),
	}
	after := []inventory.Stem{
		measured("S1", "pinus", 2024, 10, 8),
		gone("S2", 2024),
		// A diameter that came out smaller is a measurement problem, not growth.
		measured("S3", "pinus", 2024, 6.5, 7),
	}
	match, err := Pairs(before, after)
	if err != nil {
		t.Fatalf("Pairs: %v", err)
	}
	summary, err := Summarise(match)
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	if summary.Matched != 3 {
		t.Fatalf("Matched = %d, want 3", summary.Matched)
	}
	if summary.Growing != 2 {
		t.Fatalf("Growing = %d, want the two positions alive in both years", summary.Growing)
	}
	if summary.Died != 1 {
		t.Fatalf("Died = %d, want 1", summary.Died)
	}
	if summary.Shrunk != 1 {
		t.Fatalf("Shrunk = %d, want 1", summary.Shrunk)
	}
	close(t, summary.MeanDiameterIncrementCm, (4-0.5)/2, 1e-12, "the mean diameter increment")
}

func TestSummariseRejectsWhatItCannotSummarise(t *testing.T) {
	if _, err := Summarise(Match{}); err == nil {
		t.Fatalf("a match with no pairs must be reported")
	}
	first := gone("S1", 2019)
	second := gone("S1", 2024)
	nothingAlive := Match{Pairs: []Pair{{ID: "S1", Before: &first, After: &second}}}
	if _, err := Summarise(nothingAlive); err == nil {
		t.Fatalf("a match with no living position must be reported")
	}
}

func TestBySpecies(t *testing.T) {
	before, after := paired()
	match, err := Pairs(before, after)
	if err != nil {
		t.Fatalf("Pairs: %v", err)
	}
	bySpecies, err := BySpecies(match)
	if err != nil {
		t.Fatalf("BySpecies: %v", err)
	}
	if len(bySpecies) != 2 {
		t.Fatalf("BySpecies covered %d species, want 2", len(bySpecies))
	}
	if bySpecies["pinus"].Growing != 2 || bySpecies["quercus"].Growing != 1 {
		t.Fatalf("BySpecies = %+v", bySpecies)
	}
	close(t, bySpecies["pinus"].MeanDiameterIncrementCm, 4.5, 1e-12, "the pine increment")
	close(t, bySpecies["quercus"].MeanDiameterIncrementCm, 3, 1e-12, "the oak increment")
}

func TestFastest(t *testing.T) {
	before, after := paired()
	match, err := Pairs(before, after)
	if err != nil {
		t.Fatalf("Pairs: %v", err)
	}
	best, rate, err := Fastest(match)
	if err != nil {
		t.Fatalf("Fastest: %v", err)
	}
	if best != "S2" {
		t.Fatalf("Fastest = %q, want S2", best)
	}
	close(t, rate, 1, 1e-12, "the fastest annual increment")
	first := gone("S1", 2019)
	second := gone("S1", 2024)
	if _, _, err := Fastest(Match{Pairs: []Pair{{ID: "S1", Before: &first, After: &second}}}); err == nil {
		t.Fatalf("a match with no living position must be reported")
	}
}
