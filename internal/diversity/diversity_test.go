package diversity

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

// stem returns a living stem of the given species.
func stem(id, species, plot string) inventory.Stem {
	return inventory.Stem{
		ID: id, PlotID: plot, Cohort: "C1", Species: species,
		PlantedYear: 2015, MeasuredYear: 2024,
		DiameterCm: 10, HeightM: 8, Status: inventory.StatusLive,
	}
}

// mixture returns count stems of each of the given species.
func mixture(counts map[string]int) []inventory.Stem {
	out := []inventory.Stem{}
	index := 0
	for _, species := range []string{"pinus", "quercus", "betula", "alnus"} {
		for number := 0; number < counts[species]; number++ {
			index++
			out = append(out, stem(string(rune('A'+index%26))+string(rune('0'+index%10)), species, "P1"))
		}
	}
	for position := range out {
		out[position].ID = "S" + string(rune('a'+position%26)) + string(rune('0'+position/26))
	}
	return out
}

func TestOfAnEvenMixture(t *testing.T) {
	profile, err := Of(mixture(map[string]int{"pinus": 10, "quercus": 10}))
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	if profile.Stems != 20 || profile.Richness != 2 {
		t.Fatalf("Of = %+v", profile)
	}
	// Two species in equal parts give the logarithm of two, and evenness of one.
	close(t, profile.Shannon, math.Log(2), 1e-12, "the shannon index")
	close(t, profile.Evenness, 1, 1e-12, "the evenness")
	close(t, profile.Simpson, 0.5, 1e-12, "the simpson index")
	close(t, profile.SimpsonDiversity(), 0.5, 1e-12, "the simpson diversity")
	close(t, profile.EffectiveSpecies(), 2, 1e-12, "the effective species count")
	close(t, profile.DominantShare, 0.5, 1e-12, "the dominant share")
}

func TestOfASkewedMixture(t *testing.T) {
	profile, err := Of(mixture(map[string]int{"pinus": 18, "quercus": 2}))
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	if profile.Dominant != "pinus" {
		t.Fatalf("Dominant = %q, want pinus", profile.Dominant)
	}
	close(t, profile.DominantShare, 0.9, 1e-12, "the dominant share")
	expected := -(0.9*math.Log(0.9) + 0.1*math.Log(0.1))
	close(t, profile.Shannon, expected, 1e-12, "the shannon index")
	close(t, profile.Evenness, expected/math.Log(2), 1e-12, "the evenness")
	if profile.Evenness >= 1 {
		t.Fatalf("a skewed mixture is less than perfectly even, got %g", profile.Evenness)
	}
	close(t, profile.Simpson, 0.81+0.01, 1e-12, "the simpson index")
}

func TestOfASingleSpecies(t *testing.T) {
	profile, err := Of(mixture(map[string]int{"pinus": 12}))
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	if profile.Richness != 1 {
		t.Fatalf("Richness = %d, want 1", profile.Richness)
	}
	close(t, profile.Shannon, 0, 1e-12, "the shannon index of one species")
	close(t, profile.Simpson, 1, 1e-12, "the simpson index of one species")
	close(t, profile.Evenness, 1, 1e-12, "the evenness of one species")
	close(t, profile.EffectiveSpecies(), 1, 1e-12, "the effective species count")
	monoculture, err := profile.Monoculture(0.8)
	if err != nil {
		t.Fatalf("Monoculture: %v", err)
	}
	if !monoculture {
		t.Fatalf("a single species planting is a monoculture")
	}
}

func TestSharesComeBackLargestFirst(t *testing.T) {
	profile, err := Of(mixture(map[string]int{"pinus": 5, "quercus": 9, "betula": 2}))
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	if len(profile.Shares) != 3 {
		t.Fatalf("Shares = %+v", profile.Shares)
	}
	if profile.Shares[0].Species != "quercus" || profile.Shares[2].Species != "betula" {
		t.Fatalf("Shares came back in the order %s, %s, %s",
			profile.Shares[0].Species, profile.Shares[1].Species, profile.Shares[2].Species)
	}
	total := 0.0
	stems := 0
	for _, share := range profile.Shares {
		total += share.Proportion
		stems += share.Stems
	}
	close(t, total, 1, 1e-12, "the proportions added up")
	if stems != profile.Stems {
		t.Fatalf("the shares hold %d stem(s) of %d", stems, profile.Stems)
	}
}

func TestDeadStemsDoNotCount(t *testing.T) {
	stems := mixture(map[string]int{"pinus": 3, "quercus": 3})
	stems[0].Status = inventory.StatusDead
	stems[0].DiameterCm = 0
	stems[0].HeightM = 0
	profile, err := Of(stems)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	if profile.Stems != 5 {
		t.Fatalf("Stems = %d, want the five living ones", profile.Stems)
	}
	if _, err := Of(nil); err == nil {
		t.Fatalf("a set with no living stem must be reported")
	}
}

func TestMonocultureThreshold(t *testing.T) {
	profile, err := Of(mixture(map[string]int{"pinus": 17, "quercus": 3}))
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	over, err := profile.Monoculture(0.8)
	if err != nil {
		t.Fatalf("Monoculture: %v", err)
	}
	if !over {
		t.Fatalf("a share of 0.85 is over a threshold of 0.8")
	}
	under, err := profile.Monoculture(0.9)
	if err != nil {
		t.Fatalf("Monoculture: %v", err)
	}
	if under {
		t.Fatalf("a share of 0.85 is under a threshold of 0.9")
	}
	for _, threshold := range []float64{0, -1, 1.5} {
		if _, err := profile.Monoculture(threshold); err == nil {
			t.Fatalf("Monoculture(%g) = nil error, want a failure", threshold)
		}
	}
}

func TestByPlot(t *testing.T) {
	stems := []inventory.Stem{
		stem("S1", "pinus", "P1"), stem("S2", "quercus", "P1"),
		stem("S3", "pinus", "P2"), stem("S4", "pinus", "P2"),
	}
	inv := inventory.Inventory{
		Plots: []inventory.Plot{
			{ID: "P1", AreaSquareMetres: 400, Stratum: "valley"},
			{ID: "P2", AreaSquareMetres: 400, Stratum: "ridge"},
		},
		Stems: stems,
	}
	profiles, err := ByPlot(inv, 2024)
	if err != nil {
		t.Fatalf("ByPlot: %v", err)
	}
	if len(profiles) != 2 {
		t.Fatalf("ByPlot covered %d plot(s), want 2", len(profiles))
	}
	if profiles["P1"].Richness != 2 || profiles["P2"].Richness != 1 {
		t.Fatalf("ByPlot = %+v", profiles)
	}
	if _, err := ByPlot(inv, 1999); err == nil {
		t.Fatalf("a year with no living stem must be reported")
	}
}

func TestDescribe(t *testing.T) {
	profile, err := Of(mixture(map[string]int{"pinus": 6, "quercus": 4}))
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	got := profile.Describe()
	for _, fragment := range []string{"10 living stem(s)", "2 species", "shannon", "evenness", "pinus"} {
		if !strings.Contains(got, fragment) {
			t.Fatalf("Describe = %q, which is missing %q", got, fragment)
		}
	}
}
