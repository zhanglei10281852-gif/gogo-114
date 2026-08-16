package stand

import (
	"math"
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

// stem returns a living stem with the given diameter and height.
func stem(id string, diameter, height float64) inventory.Stem {
	return inventory.Stem{
		ID: id, PlotID: "P1", Cohort: "C1", Species: "pinus",
		PlantedYear: 2015, MeasuredYear: 2024,
		DiameterCm: diameter, HeightM: height, Status: inventory.StatusLive,
	}
}

// dead returns a dead record.
func dead(id string) inventory.Stem {
	return inventory.Stem{
		ID: id, PlotID: "P1", Cohort: "C1", Species: "pinus",
		PlantedYear: 2015, MeasuredYear: 2024, Status: inventory.StatusDead,
	}
}

// inPlot moves a record to another plot.
func inPlot(stem inventory.Stem, plot string) inventory.Stem {
	stem.PlotID = plot
	return stem
}

// trial returns a two plot inventory: three records in the first plot of which one is
// dead, and three living stems in the second.
func trial() inventory.Inventory {
	return inventory.Inventory{
		Plots: []inventory.Plot{
			{ID: "P1", AreaSquareMetres: 400, Stratum: "valley"},
			{ID: "P2", AreaSquareMetres: 400, Stratum: "ridge"},
		},
		Stems: []inventory.Stem{
			stem("S1", 10, 8), stem("S2", 20, 12), dead("S3"),
			inPlot(stem("S4", 10, 9), "P2"),
			inPlot(stem("S5", 20, 11), "P2"),
			inPlot(stem("S6", 15, 10), "P2"),
		},
	}
}

func TestBasalAreaM2(t *testing.T) {
	// A stem of 100 cm has a radius of half a metre, so its basal area is pi over four.
	close(t, BasalAreaM2(100), math.Pi/4, 1e-12, "the basal area of a metre wide stem")
	close(t, BasalAreaM2(10), math.Pi*0.05*0.05, 1e-15, "the basal area of a ten centimetre stem")
	if got := BasalAreaM2(0); got != 0 {
		t.Fatalf("BasalAreaM2(0) = %g, want 0", got)
	}
	// The area grows with the square of the diameter.
	close(t, BasalAreaM2(20)/BasalAreaM2(10), 4, 1e-12, "the ratio of two basal areas")
}

func TestMeanAndQuadraticMeanDiameter(t *testing.T) {
	stems := []inventory.Stem{stem("S1", 10, 8), stem("S2", 20, 12), dead("S3")}
	close(t, MeanDiameterCm(stems), 15, 1e-12, "the arithmetic mean diameter")
	// The quadratic mean is the diameter of the stem of mean basal area, which is larger
	// than the arithmetic mean whenever the stems differ.
	close(t, QuadraticMeanDiameterCm(stems), math.Sqrt(250), 1e-12, "the quadratic mean diameter")
	if QuadraticMeanDiameterCm(stems) <= MeanDiameterCm(stems) {
		t.Fatalf("the quadratic mean must exceed the arithmetic mean for unequal stems")
	}
	if got := MeanDiameterCm(nil); got != 0 {
		t.Fatalf("MeanDiameterCm of nothing = %g, want 0", got)
	}
	if got := QuadraticMeanDiameterCm([]inventory.Stem{dead("S1")}); got != 0 {
		t.Fatalf("QuadraticMeanDiameterCm with nothing measured = %g, want 0", got)
	}
}

func TestTotalBasalAreaM2(t *testing.T) {
	stems := []inventory.Stem{stem("S1", 10, 8), stem("S2", 20, 12), dead("S3")}
	close(t, TotalBasalAreaM2(stems), BasalAreaM2(10)+BasalAreaM2(20), 1e-15, "the total basal area")
	if got := TotalBasalAreaM2([]inventory.Stem{dead("S1")}); got != 0 {
		t.Fatalf("TotalBasalAreaM2 of a dead plot = %g, want 0", got)
	}
}

func TestTopHeightM(t *testing.T) {
	stems := []inventory.Stem{
		stem("S1", 10, 6), stem("S2", 12, 8), stem("S3", 14, 10), stem("S4", 16, 12),
	}
	// The tallest quarter of four stems is one stem.
	got, err := TopHeightM(stems, 0.25)
	if err != nil {
		t.Fatalf("TopHeightM: %v", err)
	}
	close(t, got, 12, 1e-12, "the top height of the tallest quarter")
	half, err := TopHeightM(stems, 0.5)
	if err != nil {
		t.Fatalf("TopHeightM: %v", err)
	}
	close(t, half, 11, 1e-12, "the top height of the tallest half")
	all, err := TopHeightM(stems, 1)
	if err != nil {
		t.Fatalf("TopHeightM: %v", err)
	}
	close(t, all, 9, 1e-12, "the mean height of every stem")
	for _, share := range []float64{0, -0.5, 1.5} {
		if _, err := TopHeightM(stems, share); err == nil {
			t.Fatalf("TopHeightM(%g) = nil error, want a failure", share)
		}
	}
	if _, err := TopHeightM([]inventory.Stem{dead("S1")}, 0.2); err == nil {
		t.Fatalf("a plot with nothing measured has no top height")
	}
}

func TestOfCountsWhatIsInThePlot(t *testing.T) {
	metrics, err := Of(trial(), "P1", 2024)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	if metrics.PlotID != "P1" || metrics.Stratum != "valley" {
		t.Fatalf("Of = %+v", metrics)
	}
	if metrics.Recorded != 3 {
		t.Fatalf("Recorded = %d, want the three records of the plot", metrics.Recorded)
	}
	if metrics.Live != 2 {
		t.Fatalf("Live = %d, want 2", metrics.Live)
	}
	if metrics.Measured != 2 {
		t.Fatalf("Measured = %d, want 2", metrics.Measured)
	}
	close(t, metrics.AreaHa, 0.04, 1e-15, "the plot area in hectares")
	close(t, metrics.BasalAreaM2, BasalAreaM2(10)+BasalAreaM2(20), 1e-15, "the basal area of the plot")
	close(t, metrics.MeanDiameterCm, 15, 1e-12, "the mean diameter of the plot")
	close(t, metrics.TopHeightM, 12, 1e-12, "the top height of the plot")
	// The oldest measured stem was planted nine years before the measurement.
	close(t, metrics.MeanAnnualHeightGrowthM, 12.0/9, 1e-12, "the mean annual height growth")
}

func TestOfRejectsWhatIsNotThere(t *testing.T) {
	if _, err := Of(trial(), "P9", 2024); err == nil {
		t.Fatalf("a plot that is not in the inventory must be reported")
	}
	if _, err := Of(trial(), "P1", 1999); err == nil {
		t.Fatalf("a year with no records must be reported")
	}
}

func TestAll(t *testing.T) {
	metrics, err := All(trial(), 2024)
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if len(metrics) != 2 {
		t.Fatalf("All returned %d plot(s), want 2", len(metrics))
	}
	if metrics[0].PlotID != "P1" || metrics[1].PlotID != "P2" {
		t.Fatalf("All came back in the order %s, %s", metrics[0].PlotID, metrics[1].PlotID)
	}
	if _, err := All(trial(), 1999); err == nil {
		t.Fatalf("a year with no records must be reported")
	}
}

func TestSummariseIsAreaWeighted(t *testing.T) {
	total, err := Summarise(trial(), 2024)
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	if total.Plots != 2 {
		t.Fatalf("Plots = %d, want 2", total.Plots)
	}
	close(t, total.AreaHa, 0.08, 1e-15, "the measured area")
	if total.Live != 5 {
		t.Fatalf("Live = %d, want the five living stems", total.Live)
	}
	// Five living stems over eight hundred square metres is 62.5 per hectare.
	close(t, total.LivePerHectare, 62.5, 1e-12, "the live stems per hectare")
	close(t, total.BasalAreaPerHectare, total.BasalAreaM2/0.08, 1e-12, "the basal area per hectare")
	if _, err := Summarise(trial(), 1999); err == nil {
		t.Fatalf("a year with no records must be reported")
	}
}

func TestDiameterClasses(t *testing.T) {
	stems := []inventory.Stem{
		stem("S1", 3, 5), stem("S2", 5, 6), stem("S3", 9, 8), stem("S4", 9.5, 8), dead("S5"),
	}
	classes, err := DiameterClasses(stems, 4)
	if err != nil {
		t.Fatalf("DiameterClasses: %v", err)
	}
	if len(classes) != 3 {
		t.Fatalf("DiameterClasses returned %d class(es), want 3", len(classes))
	}
	if classes[0].LowCm != 0 || classes[0].HighCm != 4 || classes[0].Count != 1 {
		t.Fatalf("the first class = %+v", classes[0])
	}
	if classes[1].Count != 1 {
		t.Fatalf("the second class holds %d stem(s), want 1", classes[1].Count)
	}
	if classes[2].Count != 2 {
		t.Fatalf("the third class holds %d stem(s), want 2", classes[2].Count)
	}
	total := 0
	basal := 0.0
	for _, class := range classes {
		total += class.Count
		basal += class.BasalAreaM2
	}
	if total != 4 {
		t.Fatalf("the classes hold %d measured stem(s), want 4", total)
	}
	close(t, basal, TotalBasalAreaM2(stems), 1e-15, "the basal area spread over the classes")
	for _, width := range []float64{0, -1} {
		if _, err := DiameterClasses(stems, width); err == nil {
			t.Fatalf("DiameterClasses(%g) = nil error, want a failure", width)
		}
	}
	if _, err := DiameterClasses([]inventory.Stem{dead("S1")}, 4); err == nil {
		t.Fatalf("a plot with nothing measured has no classes")
	}
}
