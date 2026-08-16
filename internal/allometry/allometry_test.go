package allometry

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

// stem returns a living stem of the given species and diameter.
func stem(id, species string, diameter float64) inventory.Stem {
	return inventory.Stem{
		ID: id, PlotID: "P1", Cohort: "C1", Species: species,
		PlantedYear: 2015, MeasuredYear: 2024,
		DiameterCm: diameter, HeightM: 8, Status: inventory.StatusLive,
	}
}

func TestRegistryIsWellFormed(t *testing.T) {
	if len(Registry()) < 3 {
		t.Fatalf("the registry holds %d equation(s), want at least 3", len(Registry()))
	}
	for name, equation := range Registry() {
		if equation.Species != name {
			t.Fatalf("equation %q names species %q", name, equation.Species)
		}
		if err := equation.Validate(); err != nil {
			t.Fatalf("equation %q: %v", name, err)
		}
		if !strings.Contains(equation.Source, "study project") {
			t.Fatalf("equation %q does not say where it came from: %q", name, equation.Source)
		}
	}
	names := Names()
	for index := 1; index < len(names); index++ {
		if names[index] <= names[index-1] {
			t.Fatalf("Names came back out of order: %v", names)
		}
	}
}

func TestValidateRejectsImpossibleEquations(t *testing.T) {
	sound := Equation{
		Species: "pinus", A: 0.06, B: 2.5, MinDiameterCm: 2, MaxDiameterCm: 60,
		RootShootRatio: 0.24, CarbonFraction: 0.47,
	}
	if err := sound.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	broken := map[string]func(Equation) Equation{
		"no species":     func(e Equation) Equation { e.Species = " "; return e },
		"no scale":       func(e Equation) Equation { e.A = 0; return e },
		"negative scale": func(e Equation) Equation { e.A = -1; return e },
		"flat exponent":  func(e Equation) Equation { e.B = 1; return e },
		"wild exponent":  func(e Equation) Equation { e.B = 9; return e },
		"no range":       func(e Equation) Equation { e.MinDiameterCm = 0; return e },
		"inverted range": func(e Equation) Equation { e.MaxDiameterCm = 1; return e },
		"negative roots": func(e Equation) Equation { e.RootShootRatio = -0.1; return e },
		"too many roots": func(e Equation) Equation { e.RootShootRatio = 1.5; return e },
		"no carbon":      func(e Equation) Equation { e.CarbonFraction = 0; return e },
		"all carbon":     func(e Equation) Equation { e.CarbonFraction = 1; return e },
	}
	for label, change := range broken {
		if err := change(sound).Validate(); err == nil {
			t.Fatalf("%s: Validate = nil error, want a failure", label)
		}
	}
}

func TestLookupFindsAFittedSpecies(t *testing.T) {
	equation, err := Lookup("pinus")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if equation.Species != "pinus" {
		t.Fatalf("Lookup = %q", equation.Species)
	}
	spaced, err := Lookup("  PINUS ")
	if err != nil {
		t.Fatalf("Lookup with spaces and capitals: %v", err)
	}
	if spaced.Species != "pinus" {
		t.Fatalf("Lookup = %q", spaced.Species)
	}
}

func TestMassGrowsWithDiameter(t *testing.T) {
	equation, err := Lookup("pinus")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	// The equation is a power law, so doubling the diameter multiplies the mass by two to
	// the exponent.
	small, err := equation.AbovegroundKg(10)
	if err != nil {
		t.Fatalf("AbovegroundKg: %v", err)
	}
	large, err := equation.AbovegroundKg(20)
	if err != nil {
		t.Fatalf("AbovegroundKg: %v", err)
	}
	close(t, large/small, math.Pow(2, equation.B), 1e-12, "the ratio of the two masses")
	close(t, small, equation.A*math.Pow(10, equation.B), 1e-12, "the mass at 10 cm")

	roots, err := equation.BelowgroundKg(10)
	if err != nil {
		t.Fatalf("BelowgroundKg: %v", err)
	}
	close(t, roots, small*equation.RootShootRatio, 1e-12, "the root mass")
	total, err := equation.TotalKg(10)
	if err != nil {
		t.Fatalf("TotalKg: %v", err)
	}
	close(t, total, small+roots, 1e-12, "the total mass")
	carbon, err := equation.CarbonKg(10)
	if err != nil {
		t.Fatalf("CarbonKg: %v", err)
	}
	close(t, carbon, total*equation.CarbonFraction, 1e-12, "the carbon mass")
}

func TestMassNeedsADiameter(t *testing.T) {
	equation, err := Lookup("pinus")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	for _, diameter := range []float64{0, -1} {
		if _, err := equation.AbovegroundKg(diameter); err == nil {
			t.Fatalf("AbovegroundKg(%g) = nil error, want a failure", diameter)
		}
		if _, err := equation.BelowgroundKg(diameter); err == nil {
			t.Fatalf("BelowgroundKg(%g) = nil error, want a failure", diameter)
		}
		if _, err := equation.TotalKg(diameter); err == nil {
			t.Fatalf("TotalKg(%g) = nil error, want a failure", diameter)
		}
		if _, err := equation.CarbonKg(diameter); err == nil {
			t.Fatalf("CarbonKg(%g) = nil error, want a failure", diameter)
		}
	}
}

func TestCovers(t *testing.T) {
	equation, err := Lookup("pinus")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if !equation.Covers(equation.MinDiameterCm) || !equation.Covers(equation.MaxDiameterCm) {
		t.Fatalf("the fitted range includes its own ends")
	}
	if equation.Covers(equation.MinDiameterCm-0.1) || equation.Covers(equation.MaxDiameterCm+0.1) {
		t.Fatalf("the fitted range excludes what lies outside it")
	}
}

func TestCarbonDioxideKg(t *testing.T) {
	close(t, CarbonDioxideKg(12), 44, 1e-12, "the carbon dioxide of twelve kilograms of carbon")
	close(t, CarbonToCarbonDioxide, 44.0/12, 1e-15, "the conversion factor")
}

func TestSummarise(t *testing.T) {
	dead := stem("S3", "pinus", 0)
	dead.Status = inventory.StatusDead
	dead.HeightM = 0
	stems := []inventory.Stem{
		stem("S1", "pinus", 10),
		stem("S2", "quercus", 12),
		dead,
		stem("S4", "pinus", 0),
	}
	estimate, err := Summarise(stems)
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	if estimate.Stems != 2 {
		t.Fatalf("Stems = %d, want the two measured ones", estimate.Stems)
	}
	if estimate.Skipped != 2 {
		t.Fatalf("Skipped = %d, want the dead one and the one with no diameter", estimate.Skipped)
	}
	if estimate.Extrapolated != 0 {
		t.Fatalf("Extrapolated = %d, want none", estimate.Extrapolated)
	}
	pine, err := Lookup("pinus")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	oak, err := Lookup("quercus")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	pineMass, err := pine.AbovegroundKg(10)
	if err != nil {
		t.Fatalf("AbovegroundKg: %v", err)
	}
	oakMass, err := oak.AbovegroundKg(12)
	if err != nil {
		t.Fatalf("AbovegroundKg: %v", err)
	}
	close(t, estimate.AbovegroundKg, pineMass+oakMass, 1e-9, "the aboveground total")
	close(t, estimate.TotalKg, estimate.AbovegroundKg+estimate.BelowgroundKg, 1e-9, "the dry total")
	close(t, estimate.CarbonDioxide, estimate.CarbonKg*CarbonToCarbonDioxide, 1e-9,
		"the carbon dioxide total")
	if estimate.CarbonKg >= estimate.TotalKg {
		t.Fatalf("the carbon %g is not less than the dry mass %g", estimate.CarbonKg, estimate.TotalKg)
	}
}

func TestSummariseCountsExtrapolation(t *testing.T) {
	// A stem far above the fitted range still gets a number, and the count says so.
	estimate, err := Summarise([]inventory.Stem{stem("S1", "betula", 60)})
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	if estimate.Extrapolated != 1 {
		t.Fatalf("Extrapolated = %d, want 1", estimate.Extrapolated)
	}
	if estimate.Stems != 1 {
		t.Fatalf("Stems = %d, want 1", estimate.Stems)
	}
}

func TestSummariseOfNothing(t *testing.T) {
	estimate, err := Summarise(nil)
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	if estimate.Stems != 0 || estimate.CarbonKg != 0 {
		t.Fatalf("Summarise of nothing = %+v", estimate)
	}
}

func TestBySpecies(t *testing.T) {
	stems := []inventory.Stem{
		stem("S1", "pinus", 10),
		stem("S2", "pinus", 14),
		stem("S3", "quercus", 12),
	}
	bySpecies, err := BySpecies(stems)
	if err != nil {
		t.Fatalf("BySpecies: %v", err)
	}
	if len(bySpecies) != 2 {
		t.Fatalf("BySpecies covered %d species, want 2", len(bySpecies))
	}
	if bySpecies["pinus"].Stems != 2 || bySpecies["quercus"].Stems != 1 {
		t.Fatalf("BySpecies = %+v", bySpecies)
	}
	whole, err := Summarise(stems)
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	close(t, bySpecies["pinus"].CarbonKg+bySpecies["quercus"].CarbonKg, whole.CarbonKg, 1e-9,
		"the species carbon added up")
}

func TestDescribe(t *testing.T) {
	equation, err := Lookup("quercus")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	got := equation.Describe()
	for _, fragment := range []string{"quercus", "kg over", "roots", "carbon", "study project"} {
		if !strings.Contains(got, fragment) {
			t.Fatalf("Describe = %q, which is missing %q", got, fragment)
		}
	}
}
