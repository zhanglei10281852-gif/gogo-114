// Package sampling turns plot figures into a statement about the whole planting.
//
// A trial measures a few plots and reports a figure for hundreds of hectares. That step is
// an inference, and the number that matters is not the mean but the interval around it: a
// mean of 620 stems per hectare from four plots that ranged from 400 to 850 says something
// quite different from the same mean from four plots that all landed near 620. So the mean
// never travels alone here, and a single plot yields a mean with no interval at all rather
// than an interval of zero.
package sampling

import (
	"fmt"
	"math"
	"sort"
)

// Observation is one plot's value together with the area it stands for.
type Observation struct {
	PlotID  string
	Stratum string
	Value   float64
	AreaHa  float64
}

// Estimate is a mean with the spread around it.
type Estimate struct {
	// Plots is how many observations went into the estimate.
	Plots int
	Mean  float64
	// Variance and StandardDeviation describe the spread between plots.
	Variance          float64
	StandardDeviation float64
	// StandardError is the spread of the mean itself.
	StandardError float64
	// HalfWidth is half the confidence interval at the level below.
	HalfWidth float64
	Level     float64
	Low       float64
	High      float64
	Min       float64
	Max       float64
}

// RelativeError is the half width as a share of the mean, which is the figure a sampling
// design is judged by.
func (e Estimate) RelativeError() float64 {
	if e.Mean == 0 {
		return 0
	}
	return e.HalfWidth / math.Abs(e.Mean)
}

// Describe renders the estimate for a report.
func (e Estimate) Describe() string {
	return fmt.Sprintf("%.4g from %d plot(s), %.0f%% interval %.4g to %.4g, relative error %.1f%%",
		e.Mean, e.Plots, 100*e.Level, e.Low, e.High, 100*e.RelativeError())
}

// student returns the two sided Student factor for the given degrees of freedom at the 95
// per cent level. The table is short on purpose: a plantation trial has a handful of plots,
// and reading a factor of 1.96 off the normal distribution for four of them would understate
// the interval by a third.
func student(degreesOfFreedom int) (float64, error) {
	table := map[int]float64{
		1: 12.706, 2: 4.303, 3: 3.182, 4: 2.776, 5: 2.571,
		6: 2.447, 7: 2.365, 8: 2.306, 9: 2.262, 10: 2.228,
		12: 2.179, 15: 2.131, 20: 2.086, 25: 2.060, 30: 2.042,
		40: 2.021, 60: 2.000, 120: 1.980,
	}
	if degreesOfFreedom < 1 {
		return 0, fmt.Errorf("a confidence interval needs at least one degree of freedom, got %d",
			degreesOfFreedom)
	}
	if factor, exact := table[degreesOfFreedom]; exact {
		return factor, nil
	}
	keys := make([]int, 0, len(table))
	for key := range table {
		keys = append(keys, key)
	}
	sort.Ints(keys)
	// Between two tabulated values the larger factor is used, which widens the interval
	// rather than narrowing it.
	best := 1.960
	for index := len(keys) - 1; index >= 0; index-- {
		if keys[index] <= degreesOfFreedom {
			break
		}
		best = table[keys[index]]
	}
	return best, nil
}

// Level is the confidence level every interval here is reported at.
const Level = 0.95

// Mean estimates the mean of the observations with a confidence interval.
func Mean(observations []Observation) (Estimate, error) {
	if len(observations) == 0 {
		return Estimate{}, fmt.Errorf("an estimate needs at least one plot")
	}
	out := Estimate{Plots: len(observations), Level: Level}
	out.Min, out.Max = math.Inf(1), math.Inf(-1)
	total := 0.0
	for _, observation := range observations {
		total += observation.Value
		out.Min = math.Min(out.Min, observation.Value)
		out.Max = math.Max(out.Max, observation.Value)
	}
	out.Mean = total / float64(len(observations))
	if len(observations) == 1 {
		// One plot gives a mean and nothing else: there is no spread to measure, and
		// reporting an interval of zero width would claim certainty that is not there.
		out.Low, out.High = out.Mean, out.Mean
		return out, nil
	}
	moment := 0.0
	for _, observation := range observations {
		difference := observation.Value - out.Mean
		moment += difference * difference
	}
	out.Variance = moment / float64(len(observations)-1)
	out.StandardDeviation = math.Sqrt(out.Variance)
	out.StandardError = out.StandardDeviation / math.Sqrt(float64(len(observations)))
	factor, err := student(len(observations) - 1)
	if err != nil {
		return Estimate{}, err
	}
	out.HalfWidth = factor * out.StandardError
	out.Low = out.Mean - out.HalfWidth
	out.High = out.Mean + out.HalfWidth
	return out, nil
}

// Total scales an estimate of a per hectare figure up to a whole area.
func Total(estimate Estimate, areaHa float64) (float64, float64, float64, error) {
	if areaHa <= 0 {
		return 0, 0, 0, fmt.Errorf("an area of %g hectares carries no total", areaHa)
	}
	return estimate.Mean * areaHa, estimate.Low * areaHa, estimate.High * areaHa, nil
}

// StratumEstimate is the estimate of one stratum together with its weight.
type StratumEstimate struct {
	Stratum  string
	Weight   float64
	AreaHa   float64
	Estimate Estimate
}

// Stratified combines the strata of a design into one estimate, weighting each stratum by
// its share of the area rather than by how many plots happened to fall in it.
func Stratified(observations []Observation, areas map[string]float64) (Estimate, []StratumEstimate, error) {
	if len(observations) == 0 {
		return Estimate{}, nil, fmt.Errorf("an estimate needs at least one plot")
	}
	if len(areas) == 0 {
		return Estimate{}, nil, fmt.Errorf("a stratified estimate needs the area of each stratum")
	}
	grouped := map[string][]Observation{}
	for _, observation := range observations {
		if observation.Stratum == "" {
			return Estimate{}, nil, fmt.Errorf("plot %s has no stratum", observation.PlotID)
		}
		grouped[observation.Stratum] = append(grouped[observation.Stratum], observation)
	}
	names := make([]string, 0, len(grouped))
	totalArea := 0.0
	for name := range grouped {
		area, known := areas[name]
		if !known {
			return Estimate{}, nil, fmt.Errorf("stratum %q has no recorded area", name)
		}
		if area <= 0 {
			return Estimate{}, nil, fmt.Errorf("stratum %q covers %g hectares", name, area)
		}
		names = append(names, name)
		totalArea += area
	}
	sort.Strings(names)
	out := Estimate{Level: Level, Min: math.Inf(1), Max: math.Inf(-1)}
	strata := make([]StratumEstimate, 0, len(names))
	variance := 0.0
	for _, name := range names {
		estimate, err := Mean(grouped[name])
		if err != nil {
			return Estimate{}, nil, fmt.Errorf("stratum %q: %w", name, err)
		}
		weight := areas[name] / totalArea
		strata = append(strata, StratumEstimate{
			Stratum:  name,
			Weight:   weight,
			AreaHa:   areas[name],
			Estimate: estimate,
		})
		out.Plots += estimate.Plots
		out.Mean += weight * estimate.Mean
		variance += weight * weight * estimate.StandardError * estimate.StandardError
		out.Min = math.Min(out.Min, estimate.Min)
		out.Max = math.Max(out.Max, estimate.Max)
	}
	out.StandardError = math.Sqrt(variance)
	out.Variance = variance
	out.StandardDeviation = out.StandardError * math.Sqrt(float64(out.Plots))
	degrees := out.Plots - len(names)
	if degrees < 1 {
		// Every stratum held a single plot, so there is no within stratum spread to build
		// an interval from.
		out.Low, out.High = out.Mean, out.Mean
		return out, strata, nil
	}
	factor, err := student(degrees)
	if err != nil {
		return Estimate{}, nil, err
	}
	out.HalfWidth = factor * out.StandardError
	out.Low = out.Mean - out.HalfWidth
	out.High = out.Mean + out.HalfWidth
	return out, strata, nil
}

// PlotsNeeded returns how many plots an estimate of the given spread would need to reach a
// target relative error, which is what a caller asks after reading a wide interval.
func PlotsNeeded(estimate Estimate, target float64) (int, error) {
	if target <= 0 || target >= 1 {
		return 0, fmt.Errorf("a target relative error has to lie between 0 and 1, got %g", target)
	}
	if estimate.Plots < 2 {
		return 0, fmt.Errorf("a target needs an estimate with a measured spread")
	}
	if estimate.Mean == 0 {
		return 0, fmt.Errorf("a target needs a non-zero mean")
	}
	coefficient := estimate.StandardDeviation / math.Abs(estimate.Mean)
	needed := math.Ceil((1.96 * coefficient / target) * (1.96 * coefficient / target))
	if needed < 2 {
		needed = 2
	}
	return int(needed), nil
}
