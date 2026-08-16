package survival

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

// record returns a stem record of the given cohort and status.
func record(id, cohort string, status inventory.Status) inventory.Stem {
	out := inventory.Stem{
		ID: id, PlotID: "P1", Cohort: cohort, Species: "pinus",
		PlantedYear: 2015, MeasuredYear: 2024, Status: status,
	}
	if status == inventory.StatusLive {
		out.DiameterCm = 10
		out.HeightM = 8
	}
	return out
}

func TestPlantingValidate(t *testing.T) {
	sound := Planting{Cohort: "C1", PlotID: "P1", Species: "pinus", Year: 2015, Planted: 24}
	if err := sound.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	broken := map[string]func(Planting) Planting{
		"no cohort":       func(p Planting) Planting { p.Cohort = " "; return p },
		"no plot":         func(p Planting) Planting { p.PlotID = ""; return p },
		"no species":      func(p Planting) Planting { p.Species = ""; return p },
		"year too early":  func(p Planting) Planting { p.Year = 1000; return p },
		"year too late":   func(p Planting) Planting { p.Year = 2500; return p },
		"nothing planted": func(p Planting) Planting { p.Planted = 0; return p },
		"negative count":  func(p Planting) Planting { p.Planted = -5; return p },
	}
	for label, change := range broken {
		if err := change(sound).Validate(); err == nil {
			t.Fatalf("%s: Validate = nil error, want a failure", label)
		}
	}
}

func TestParsePlantings(t *testing.T) {
	text := strings.Join([]string{
		"# cohort\tplot\tspecies\tyear\tplanted",
		"C1\tP1\tpinus\t2015\t24",
		"",
		"C2,P2,quercus,2016,20",
	}, "\n")
	plantings, err := ParsePlantings(text)
	if err != nil {
		t.Fatalf("ParsePlantings: %v", err)
	}
	if len(plantings) != 2 {
		t.Fatalf("ParsePlantings read %d record(s), want 2", len(plantings))
	}
	if plantings[0].Cohort != "C1" || plantings[0].Planted != 24 {
		t.Fatalf("ParsePlantings = %+v", plantings[0])
	}
	if plantings[1].Species != "quercus" || plantings[1].Year != 2016 {
		t.Fatalf("ParsePlantings = %+v", plantings[1])
	}
	for label, text := range map[string]string{
		"nothing":        "",
		"only a comment": "# cohort\tplot",
		"short row":      "C1\tP1\tpinus\t2015",
		"bad year":       "C1\tP1\tpinus\tx\t24",
		"bad count":      "C1\tP1\tpinus\t2015\tx",
		"zero planted":   "C1\tP1\tpinus\t2015\t0",
	} {
		if _, err := ParsePlantings(text); err == nil {
			t.Fatalf("%s: ParsePlantings = nil error, want a failure", label)
		}
	}
}

func TestByCohortRejectsBadArguments(t *testing.T) {
	plantings := []Planting{{Cohort: "C1", PlotID: "P1", Species: "pinus", Year: 2015, Planted: 4}}
	stems := []inventory.Stem{record("C1-001", "C1", inventory.StatusLive)}
	if _, err := ByCohort(nil, stems, 2024, 0.85); err == nil {
		t.Fatalf("no planting record must be reported")
	}
	for _, threshold := range []float64{-0.1, 1.5} {
		if _, err := ByCohort(plantings, stems, 2024, threshold); err == nil {
			t.Fatalf("a threshold of %g must be reported", threshold)
		}
	}
	if _, err := ByCohort(plantings, stems, 1999, 0.85); err == nil {
		t.Fatalf("a year with no records must be reported")
	}
	broken := []Planting{{Cohort: "C1", PlotID: "P1", Species: "pinus", Year: 2015, Planted: 0}}
	if _, err := ByCohort(broken, stems, 2024, 0.85); err == nil {
		t.Fatalf("an invalid planting must be reported")
	}
}

func TestByCohortRejectsMoreRecordsThanPlanted(t *testing.T) {
	plantings := []Planting{{Cohort: "C1", PlotID: "P1", Species: "pinus", Year: 2015, Planted: 1}}
	stems := []inventory.Stem{
		record("C1-001", "C1", inventory.StatusLive),
		record("C1-002", "C1", inventory.StatusLive),
	}
	if _, err := ByCohort(plantings, stems, 2024, 0.85); err == nil {
		t.Fatalf("more records than planted stems must be reported")
	}
}

func TestSummarise(t *testing.T) {
	summaries := []CohortSummary{
		{Cohort: "C1", Planted: 20, Live: 18, Dead: 1, Missing: 1, SurvivalRate: 0.9},
		{Cohort: "C2", Planted: 20, Live: 10, Dead: 6, Missing: 2, Unaccounted: 2,
			SurvivalRate: 0.5, ReplantNeeded: true},
	}
	overall, err := Summarise(summaries)
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	if overall.Cohorts != 2 {
		t.Fatalf("Cohorts = %d, want 2", overall.Cohorts)
	}
	if overall.Planted != 40 || overall.Live != 28 {
		t.Fatalf("Summarise = %+v", overall)
	}
	if overall.Dead != 7 || overall.Missing != 3 || overall.Unaccounted != 2 {
		t.Fatalf("Summarise = %+v", overall)
	}
	close(t, overall.SurvivalRate, 0.7, 1e-12, "the overall survival rate")
	if overall.NeedReplanting != 1 {
		t.Fatalf("NeedReplanting = %d, want 1", overall.NeedReplanting)
	}
	if overall.WorstCohort != "C2" {
		t.Fatalf("WorstCohort = %q, want C2", overall.WorstCohort)
	}
	close(t, overall.WorstRate, 0.5, 1e-12, "the worst rate")
	if _, err := Summarise(nil); err == nil {
		t.Fatalf("no cohort must be reported")
	}
	if _, err := Summarise([]CohortSummary{{Cohort: "C1"}}); err == nil {
		t.Fatalf("a cohort that planted nothing must be reported")
	}
}

func TestOverallDescribe(t *testing.T) {
	overall := Overall{Cohorts: 3, Planted: 60, Live: 42, SurvivalRate: 0.7, NeedReplanting: 1}
	got := overall.Describe()
	for _, fragment := range []string{"3 cohort(s)", "42 of 60", "70.0%", "1 cohort(s) below"} {
		if !strings.Contains(got, fragment) {
			t.Fatalf("Describe = %q, which is missing %q", got, fragment)
		}
	}
}
