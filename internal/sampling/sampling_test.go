package sampling

import (
	"math"
	"strings"
	"testing"
)

// close fails the test unless two numbers agree to the given tolerance.
func close(t *testing.T, got, want, tolerance float64, label string) {
	t.Helper()
	if math.Abs(got-want) > tolerance {
		t.Fatalf("%s = %g, want %g within %g", label, got, want, tolerance)
	}
}

// observations returns one observation per value, all in one stratum.
func observations(stratum string, values ...float64) []Observation {
	out := make([]Observation, 0, len(values))
	for index, value := range values {
		out = append(out, Observation{
			PlotID:  strings.ToUpper(stratum[:1]) + string(rune('1'+index)),
			Stratum: stratum,
			Value:   value,
			AreaHa:  0.04,
		})
	}
	return out
}

func TestMeanOfFourPlots(t *testing.T) {
	estimate, err := Mean(observations("valley", 400, 500, 600, 700))
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	if estimate.Plots != 4 {
		t.Fatalf("Plots = %d, want 4", estimate.Plots)
	}
	close(t, estimate.Mean, 550, 1e-12, "the mean")
	close(t, estimate.Min, 400, 1e-12, "the lowest plot")
	close(t, estimate.Max, 700, 1e-12, "the highest plot")
	// The sample variance of 400, 500, 600 and 700 is 16667 to the nearest whole number.
	close(t, estimate.Variance, 50000.0/3, 1e-9, "the variance")
	close(t, estimate.StandardDeviation, math.Sqrt(50000.0/3), 1e-9, "the standard deviation")
	close(t, estimate.StandardError, math.Sqrt(50000.0/3)/2, 1e-9, "the standard error")
	// Three degrees of freedom carry a factor of 3.182.
	close(t, estimate.HalfWidth, 3.182*estimate.StandardError, 1e-9, "the half width")
	close(t, estimate.Low, estimate.Mean-estimate.HalfWidth, 1e-12, "the lower end")
	close(t, estimate.High, estimate.Mean+estimate.HalfWidth, 1e-12, "the upper end")
	close(t, estimate.Level, 0.95, 1e-15, "the confidence level")
	close(t, estimate.RelativeError(), estimate.HalfWidth/estimate.Mean, 1e-12, "the relative error")
}

func TestMeanOfIdenticalPlotsHasNoSpread(t *testing.T) {
	estimate, err := Mean(observations("flat", 500, 500, 500))
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	close(t, estimate.Mean, 500, 1e-12, "the mean")
	if estimate.Variance != 0 || estimate.HalfWidth != 0 {
		t.Fatalf("identical plots have no spread, got %+v", estimate)
	}
	close(t, estimate.RelativeError(), 0, 1e-15, "the relative error")
}

func TestMeanOfOnePlotCarriesNoInterval(t *testing.T) {
	estimate, err := Mean(observations("valley", 620))
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	close(t, estimate.Mean, 620, 1e-12, "the mean")
	if estimate.Low != 620 || estimate.High != 620 {
		t.Fatalf("one plot has no interval, got %g to %g", estimate.Low, estimate.High)
	}
	if estimate.Variance != 0 || estimate.StandardError != 0 {
		t.Fatalf("one plot has no measured spread, got %+v", estimate)
	}
	if _, err := Mean(nil); err == nil {
		t.Fatalf("an estimate of no plots must be reported")
	}
}

func TestWiderSpreadWidensTheInterval(t *testing.T) {
	narrow, err := Mean(observations("flat", 590, 600, 610, 620))
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	wide, err := Mean(observations("flat", 400, 600, 700, 720))
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	if wide.HalfWidth <= narrow.HalfWidth {
		t.Fatalf("the wider set has a half width of %g against %g", wide.HalfWidth, narrow.HalfWidth)
	}
	if wide.RelativeError() <= narrow.RelativeError() {
		t.Fatalf("the wider set has a relative error of %g against %g",
			wide.RelativeError(), narrow.RelativeError())
	}
}

func TestMorePlotsNarrowTheInterval(t *testing.T) {
	few, err := Mean(observations("flat", 400, 600))
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	many, err := Mean(observations("flat", 400, 600, 400, 600, 400, 600, 400, 600))
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	close(t, few.Mean, many.Mean, 1e-12, "the two means")
	if many.HalfWidth >= few.HalfWidth {
		t.Fatalf("eight plots gave a half width of %g against %g from two",
			many.HalfWidth, few.HalfWidth)
	}
}

func TestTotal(t *testing.T) {
	estimate, err := Mean(observations("flat", 400, 500, 600, 700))
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	mean, low, high, err := Total(estimate, 60)
	if err != nil {
		t.Fatalf("Total: %v", err)
	}
	close(t, mean, 550*60, 1e-9, "the total")
	close(t, low, estimate.Low*60, 1e-9, "the lower total")
	close(t, high, estimate.High*60, 1e-9, "the upper total")
	for _, area := range []float64{0, -5} {
		if _, _, _, err := Total(estimate, area); err == nil {
			t.Fatalf("Total over %g hectares = nil error, want a failure", area)
		}
	}
}

func TestStratifiedWeightsByArea(t *testing.T) {
	data := append(observations("valley", 600, 700), observations("ridge", 300, 400)...)
	areas := map[string]float64{"valley": 42, "ridge": 18}
	combined, strata, err := Stratified(data, areas)
	if err != nil {
		t.Fatalf("Stratified: %v", err)
	}
	if len(strata) != 2 {
		t.Fatalf("Stratified covered %d stratum/strata, want 2", len(strata))
	}
	if strata[0].Stratum != "ridge" || strata[1].Stratum != "valley" {
		t.Fatalf("the strata came back in the order %s, %s", strata[0].Stratum, strata[1].Stratum)
	}
	close(t, strata[1].Weight, 0.7, 1e-12, "the valley weight")
	close(t, strata[0].Weight, 0.3, 1e-12, "the ridge weight")
	// The weighted mean is 0.7 times 650 plus 0.3 times 350.
	close(t, combined.Mean, 0.7*650+0.3*350, 1e-12, "the stratified mean")
	if combined.Plots != 4 {
		t.Fatalf("Plots = %d, want 4", combined.Plots)
	}
	if combined.HalfWidth <= 0 {
		t.Fatalf("four plots in two strata carry an interval, got %g", combined.HalfWidth)
	}
	// The weighted mean is not the mean of the plots, which would be 500.
	if math.Abs(combined.Mean-500) < 1 {
		t.Fatalf("the stratified mean %g ignored the weights", combined.Mean)
	}
}

func TestStratifiedRejectsBadInput(t *testing.T) {
	data := append(observations("valley", 600, 700), observations("ridge", 300, 400)...)
	areas := map[string]float64{"valley": 42, "ridge": 18}
	if _, _, err := Stratified(nil, areas); err == nil {
		t.Fatalf("no observation must be reported")
	}
	if _, _, err := Stratified(data, nil); err == nil {
		t.Fatalf("no stratum area must be reported")
	}
	if _, _, err := Stratified(data, map[string]float64{"valley": 42}); err == nil {
		t.Fatalf("a stratum with no recorded area must be reported")
	}
	if _, _, err := Stratified(data, map[string]float64{"valley": 42, "ridge": 0}); err == nil {
		t.Fatalf("a stratum covering nothing must be reported")
	}
	nameless := append([]Observation(nil), data...)
	nameless[0].Stratum = ""
	if _, _, err := Stratified(nameless, areas); err == nil {
		t.Fatalf("a plot with no stratum must be reported")
	}
}

func TestStratifiedWithOnePlotPerStratum(t *testing.T) {
	data := append(observations("valley", 600), observations("ridge", 300)...)
	areas := map[string]float64{"valley": 40, "ridge": 10}
	combined, strata, err := Stratified(data, areas)
	if err != nil {
		t.Fatalf("Stratified: %v", err)
	}
	if len(strata) != 2 {
		t.Fatalf("Stratified covered %d stratum/strata, want 2", len(strata))
	}
	close(t, combined.Mean, 0.8*600+0.2*300, 1e-12, "the stratified mean")
	if combined.HalfWidth != 0 || combined.Low != combined.Mean {
		t.Fatalf("one plot per stratum carries no interval, got %+v", combined)
	}
}

func TestPlotsNeeded(t *testing.T) {
	estimate, err := Mean(observations("flat", 400, 500, 600, 700))
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	needed, err := PlotsNeeded(estimate, 0.1)
	if err != nil {
		t.Fatalf("PlotsNeeded: %v", err)
	}
	if needed <= estimate.Plots {
		t.Fatalf("reaching a tenth needs more than the %d plot(s) measured, got %d",
			estimate.Plots, needed)
	}
	loose, err := PlotsNeeded(estimate, 0.5)
	if err != nil {
		t.Fatalf("PlotsNeeded: %v", err)
	}
	if loose >= needed {
		t.Fatalf("a looser target needs fewer plots, got %d against %d", loose, needed)
	}
	for _, target := range []float64{0, -1, 1, 2} {
		if _, err := PlotsNeeded(estimate, target); err == nil {
			t.Fatalf("PlotsNeeded(%g) = nil error, want a failure", target)
		}
	}
	single, err := Mean(observations("flat", 500))
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	if _, err := PlotsNeeded(single, 0.1); err == nil {
		t.Fatalf("an estimate with no measured spread must be reported")
	}
	zero, err := Mean(observations("flat", 0, 0, 0))
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	if _, err := PlotsNeeded(zero, 0.1); err == nil {
		t.Fatalf("an estimate with a mean of zero must be reported")
	}
}

func TestDescribe(t *testing.T) {
	estimate, err := Mean(observations("flat", 400, 500, 600, 700))
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	got := estimate.Describe()
	for _, fragment := range []string{"from 4 plot(s)", "95% interval", "relative error"} {
		if !strings.Contains(got, fragment) {
			t.Fatalf("Describe = %q, which is missing %q", got, fragment)
		}
	}
}
