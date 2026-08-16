package inventory

import (
	"reflect"
	"strings"
	"testing"
)

// live returns a living stem with the given identifier and diameter.
func live(id string, diameter float64) Stem {
	return Stem{
		ID: id, PlotID: "P1", Cohort: "C1", Species: "pinus",
		PlantedYear: 2015, MeasuredYear: 2024,
		DiameterCm: diameter, HeightM: 6, Status: StatusLive,
	}
}

func TestParseStatus(t *testing.T) {
	cases := map[string]Status{
		"live": StatusLive, "LIVE": StatusLive, " dead ": StatusDead, "Missing": StatusMissing,
	}
	for text, want := range cases {
		got, err := ParseStatus(text)
		if err != nil {
			t.Fatalf("ParseStatus(%q): %v", text, err)
		}
		if got != want {
			t.Fatalf("ParseStatus(%q) = %q, want %q", text, got, want)
		}
	}
	for _, text := range []string{"", "alive", "felled"} {
		if _, err := ParseStatus(text); err == nil {
			t.Fatalf("ParseStatus(%q) = nil error, want a failure", text)
		}
	}
	if got := len(Statuses()); got != 3 {
		t.Fatalf("Statuses = %d, want 3", got)
	}
}

func TestStemHelpers(t *testing.T) {
	stem := live("S1", 12)
	if got := stem.Age(); got != 9 {
		t.Fatalf("Age = %d, want 9", got)
	}
	if !stem.IsLive() || !stem.Measured() {
		t.Fatalf("a living stem with a diameter is live and measured")
	}
	young := live("S2", 0)
	if !young.IsLive() {
		t.Fatalf("a stem below breast height is still alive")
	}
	if young.Measured() {
		t.Fatalf("a stem with no diameter is not measured")
	}
	dead := Stem{ID: "S3", PlotID: "P1", Cohort: "C1", Species: "pinus",
		PlantedYear: 2015, MeasuredYear: 2024, Status: StatusDead}
	if dead.IsLive() || dead.Measured() {
		t.Fatalf("a dead stem is neither live nor measured")
	}
}

func TestStemValidate(t *testing.T) {
	if err := live("S1", 12).Validate(); err != nil {
		t.Fatalf("a well formed record: %v", err)
	}
	broken := map[string]func(Stem) Stem{
		"no identifier":       func(s Stem) Stem { s.ID = " "; return s },
		"no plot":             func(s Stem) Stem { s.PlotID = ""; return s },
		"no cohort":           func(s Stem) Stem { s.Cohort = ""; return s },
		"no species":          func(s Stem) Stem { s.Species = ""; return s },
		"planted too early":   func(s Stem) Stem { s.PlantedYear = 1200; return s },
		"planted too late":    func(s Stem) Stem { s.PlantedYear = 3000; return s },
		"measured before":     func(s Stem) Stem { s.MeasuredYear = 2014; return s },
		"unknown status":      func(s Stem) Stem { s.Status = "felled"; return s },
		"negative diameter":   func(s Stem) Stem { s.DiameterCm = -1; return s },
		"negative height":     func(s Stem) Stem { s.HeightM = -1; return s },
		"live with no height": func(s Stem) Stem { s.HeightM = 0; return s },
		"impossible diameter": func(s Stem) Stem { s.DiameterCm = 400; return s },
		"impossible height":   func(s Stem) Stem { s.HeightM = 200; return s },
		"dead but measured": func(s Stem) Stem {
			s.Status = StatusDead
			return s
		},
	}
	for label, change := range broken {
		if err := change(live("S1", 12)).Validate(); err == nil {
			t.Fatalf("%s: Validate = nil error, want a failure", label)
		}
	}
}

func TestPlot(t *testing.T) {
	plot := Plot{ID: "P1", AreaSquareMetres: 400, Stratum: "valley"}
	if err := plot.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if got := plot.AreaHectares(); got != 0.04 {
		t.Fatalf("AreaHectares = %g, want 0.04", got)
	}
	broken := []Plot{
		{AreaSquareMetres: 400, Stratum: "valley"},
		{ID: "P1", AreaSquareMetres: 400},
		{ID: "P1", AreaSquareMetres: 0, Stratum: "valley"},
		{ID: "P1", AreaSquareMetres: -5, Stratum: "valley"},
		{ID: "P1", AreaSquareMetres: 20000, Stratum: "valley"},
	}
	for index, item := range broken {
		if err := item.Validate(); err == nil {
			t.Fatalf("plot %d: Validate = nil error, want a failure", index)
		}
	}
}

func TestInventoryValidate(t *testing.T) {
	inv := Inventory{
		Plots: []Plot{{ID: "P1", AreaSquareMetres: 400, Stratum: "valley"}},
		Stems: []Stem{live("S1", 10), live("S2", 12)},
	}
	if err := inv.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if err := (Inventory{Stems: inv.Stems}).Validate(); err == nil {
		t.Fatalf("an inventory with no plots must be reported")
	}
	if err := (Inventory{Plots: inv.Plots}).Validate(); err == nil {
		t.Fatalf("an inventory with no stems must be reported")
	}
	repeatedPlot := inv.Clone()
	repeatedPlot.Plots = append(repeatedPlot.Plots, repeatedPlot.Plots[0])
	if err := repeatedPlot.Validate(); err == nil {
		t.Fatalf("a repeated plot must be reported")
	}
	strayStem := inv.Clone()
	strayStem.Stems[0].PlotID = "P9"
	if err := strayStem.Validate(); err == nil {
		t.Fatalf("a stem in an unknown plot must be reported")
	}
	repeatedStem := inv.Clone()
	repeatedStem.Stems = append(repeatedStem.Stems, repeatedStem.Stems[0])
	if err := repeatedStem.Validate(); err == nil {
		t.Fatalf("a stem recorded twice in one year must be reported")
	}
	twoYears := inv.Clone()
	later := twoYears.Stems[0]
	later.MeasuredYear = 2029
	twoYears.Stems = append(twoYears.Stems, later)
	if err := twoYears.Validate(); err != nil {
		t.Fatalf("the same stem in two years is fine: %v", err)
	}
}

func TestCloneIsIndependent(t *testing.T) {
	inv := Inventory{
		Plots: []Plot{{ID: "P1", AreaSquareMetres: 400, Stratum: "valley"}},
		Stems: []Stem{live("S1", 10)},
	}
	clone := inv.Clone()
	clone.Plots[0].ID = "changed"
	clone.Stems[0].ID = "changed"
	if inv.Plots[0].ID != "P1" || inv.Stems[0].ID != "S1" {
		t.Fatalf("Clone shares storage with the original")
	}
}

func TestPlotByID(t *testing.T) {
	inv := Inventory{Plots: []Plot{
		{ID: "P1", AreaSquareMetres: 400, Stratum: "valley"},
		{ID: "P2", AreaSquareMetres: 500, Stratum: "ridge"},
	}}
	plot, found := inv.PlotByID("P2")
	if !found || plot.Stratum != "ridge" {
		t.Fatalf("PlotByID = %+v, %t", plot, found)
	}
	if _, found := inv.PlotByID("P9"); found {
		t.Fatalf("PlotByID found a plot that is not there")
	}
}

func TestYearsAndSelection(t *testing.T) {
	first := live("S1", 6)
	first.MeasuredYear = 2019
	second := live("S1", 10)
	third := live("S2", 8)
	third.PlotID = "P2"
	inv := Inventory{
		Plots: []Plot{
			{ID: "P1", AreaSquareMetres: 400, Stratum: "valley"},
			{ID: "P2", AreaSquareMetres: 400, Stratum: "ridge"},
		},
		Stems: []Stem{second, first, third},
	}
	if got := inv.Years(); !reflect.DeepEqual(got, []int{2019, 2024}) {
		t.Fatalf("Years = %v, want [2019 2024]", got)
	}
	if got := len(inv.InYear(2019)); got != 1 {
		t.Fatalf("InYear(2019) = %d record(s), want 1", got)
	}
	if got := len(inv.InYear(2024)); got != 2 {
		t.Fatalf("InYear(2024) = %d record(s), want 2", got)
	}
	if got := len(inv.InPlot("P2")); got != 1 {
		t.Fatalf("InPlot(P2) = %d record(s), want 1", got)
	}
	if got := len(inv.InYear(1999)); got != 0 {
		t.Fatalf("InYear(1999) = %d record(s), want none", got)
	}
}

func TestFilterKeepsWhatThePredicateWants(t *testing.T) {
	stems := []Stem{live("S1", 10), live("S2", 0), live("S3", 14)}
	got := Filter(stems, func(stem Stem) bool { return stem.Measured() })
	if len(got) != 2 {
		t.Fatalf("Filter kept %d of 3 record(s), want 2", len(got))
	}
	if got[0].ID != "S1" || got[1].ID != "S3" {
		t.Fatalf("Filter kept %s and %s", got[0].ID, got[1].ID)
	}
	if none := Filter(stems, func(Stem) bool { return false }); len(none) != 0 {
		t.Fatalf("Filter kept %d record(s) for a predicate that keeps nothing", len(none))
	}
	if all := Filter(stems, func(Stem) bool { return true }); len(all) != 3 {
		t.Fatalf("Filter kept %d of 3 record(s)", len(all))
	}
}

func TestLive(t *testing.T) {
	dead := live("S2", 0)
	dead.Status = StatusDead
	dead.HeightM = 0
	stems := []Stem{live("S1", 10), dead, live("S3", 12)}
	got := Live(stems)
	if len(got) != 2 {
		t.Fatalf("Live kept %d of 3 record(s), want 2", len(got))
	}
}

func TestSpeciesAndCohorts(t *testing.T) {
	oak := live("S2", 9)
	oak.Species = "quercus"
	oak.Cohort = "C2"
	stems := []Stem{live("S1", 10), oak, live("S3", 11)}
	if got := Species(stems); !reflect.DeepEqual(got, []string{"pinus", "quercus"}) {
		t.Fatalf("Species = %v", got)
	}
	if got := Cohorts(stems); !reflect.DeepEqual(got, []string{"C1", "C2"}) {
		t.Fatalf("Cohorts = %v", got)
	}
}

func TestCounts(t *testing.T) {
	dead := live("S2", 0)
	dead.Status = StatusDead
	dead.HeightM = 0
	missing := live("S3", 0)
	missing.Status = StatusMissing
	missing.HeightM = 0
	stems := []Stem{live("S1", 10), dead, missing, live("S4", 12)}
	byStatus := CountByStatus(stems)
	if byStatus[StatusLive] != 2 || byStatus[StatusDead] != 1 || byStatus[StatusMissing] != 1 {
		t.Fatalf("CountByStatus = %v", byStatus)
	}
	bySpecies := CountBySpecies(stems)
	if bySpecies["pinus"] != 4 {
		t.Fatalf("CountBySpecies = %v", bySpecies)
	}
}

func TestParseStems(t *testing.T) {
	text := strings.Join([]string{
		"# id\tplot\tcohort\tspecies\tplanted\tmeasured\tdiameter\theight\tstatus",
		"S1\tP1\tC1\tpinus\t2015\t2024\t12.4\t8.1\tlive",
		"",
		"S2\tP1\tC1\tpinus\t2015\t2024\t0\t0\tdead",
	}, "\n")
	stems, err := ParseStems(text)
	if err != nil {
		t.Fatalf("ParseStems: %v", err)
	}
	if len(stems) != 2 {
		t.Fatalf("ParseStems read %d record(s), want 2", len(stems))
	}
	if stems[0].DiameterCm != 12.4 || stems[0].HeightM != 8.1 || stems[0].Status != StatusLive {
		t.Fatalf("ParseStems = %+v", stems[0])
	}
	commas, err := ParseStems("S1,P1,C1,pinus,2015,2024,12.4,8.1,live")
	if err != nil {
		t.Fatalf("ParseStems with commas: %v", err)
	}
	if len(commas) != 1 || commas[0].ID != "S1" {
		t.Fatalf("ParseStems with commas = %+v", commas)
	}
	for label, text := range map[string]string{
		"nothing":        "",
		"only a comment": "# id\tplot",
		"short row":      "S1\tP1\tC1\tpinus\t2015\t2024\t12.4\t8.1",
		"bad planted":    "S1\tP1\tC1\tpinus\tx\t2024\t12.4\t8.1\tlive",
		"bad measured":   "S1\tP1\tC1\tpinus\t2015\tx\t12.4\t8.1\tlive",
		"bad diameter":   "S1\tP1\tC1\tpinus\t2015\t2024\tx\t8.1\tlive",
		"bad height":     "S1\tP1\tC1\tpinus\t2015\t2024\t12.4\tx\tlive",
		"unknown status": "S1\tP1\tC1\tpinus\t2015\t2024\t12.4\t8.1\tfelled",
	} {
		if _, err := ParseStems(text); err == nil {
			t.Fatalf("%s: ParseStems = nil error, want a failure", label)
		}
	}
}

func TestParsePlots(t *testing.T) {
	plots, err := ParsePlots("# id\tarea\tstratum\nP1\t400\tvalley\nP2,500,ridge")
	if err != nil {
		t.Fatalf("ParsePlots: %v", err)
	}
	if len(plots) != 2 {
		t.Fatalf("ParsePlots read %d record(s), want 2", len(plots))
	}
	if plots[0].AreaSquareMetres != 400 || plots[1].Stratum != "ridge" {
		t.Fatalf("ParsePlots = %+v", plots)
	}
	for label, text := range map[string]string{
		"nothing":   "",
		"short row": "P1\t400",
		"bad area":  "P1\tx\tvalley",
	} {
		if _, err := ParsePlots(text); err == nil {
			t.Fatalf("%s: ParsePlots = nil error, want a failure", label)
		}
	}
}
