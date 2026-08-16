// Package diversity measures how mixed a planting is.
//
// Richness counts the species and says nothing about their balance: a stand of a thousand
// pines and one oak is as rich as a stand of five hundred of each. The Shannon and Simpson
// indices answer the balance question, and evenness divides Shannon by the largest value it
// could take for that richness, which is what makes two stands with different species counts
// comparable at all.
package diversity

import (
	"fmt"
	"math"
	"sort"

	"Canopy/internal/inventory"
)

// Share is the standing of one species in a mixture.
type Share struct {
	Species    string
	Stems      int
	Proportion float64
}

// Profile is the mixture of a set of stems.
type Profile struct {
	Stems    int
	Richness int
	Shannon  float64
	Simpson  float64
	Evenness float64
	// Dominant is the species with the most stems, and DominantShare its proportion.
	Dominant      string
	DominantShare float64
	Shares        []Share
}

// Of measures the mixture of the living stems.
func Of(stems []inventory.Stem) (Profile, error) {
	live := inventory.Live(stems)
	if len(live) == 0 {
		return Profile{}, fmt.Errorf("no living stem was given")
	}
	counts := inventory.CountBySpecies(live)
	out := Profile{Stems: len(live), Richness: len(counts)}
	for _, species := range inventory.Species(live) {
		proportion := float64(counts[species]) / float64(len(live))
		out.Shares = append(out.Shares, Share{
			Species:    species,
			Stems:      counts[species],
			Proportion: proportion,
		})
		out.Shannon -= proportion * math.Log(proportion)
		out.Simpson += proportion * proportion
		if counts[species] > 0 && proportion > out.DominantShare {
			out.Dominant = species
			out.DominantShare = proportion
		}
	}
	// Shannon reaches the logarithm of the richness when every species is equally
	// represented, so that is what evenness divides by. A single species stand has no
	// balance to measure and is reported as perfectly even.
	if out.Richness > 1 {
		out.Evenness = out.Shannon / math.Log(float64(out.Richness))
	} else {
		out.Evenness = 1
	}
	sort.Slice(out.Shares, func(i, j int) bool {
		if out.Shares[i].Stems != out.Shares[j].Stems {
			return out.Shares[i].Stems > out.Shares[j].Stems
		}
		return out.Shares[i].Species < out.Shares[j].Species
	})
	return out, nil
}

// SimpsonDiversity is one minus the Simpson index, the chance that two stems drawn at
// random are of different species.
func (p Profile) SimpsonDiversity() float64 { return 1 - p.Simpson }

// EffectiveSpecies is the number of equally common species that would give the same
// Shannon index, which is easier to read than the index itself.
func (p Profile) EffectiveSpecies() float64 { return math.Exp(p.Shannon) }

// Monoculture reports whether one species holds at least the given share of the stems.
func (p Profile) Monoculture(threshold float64) (bool, error) {
	if threshold <= 0 || threshold > 1 {
		return false, fmt.Errorf("a monoculture threshold has to lie between 0 and 1, got %g", threshold)
	}
	return p.DominantShare >= threshold, nil
}

// Describe renders the profile for a report.
func (p Profile) Describe() string {
	return fmt.Sprintf(
		"%d living stem(s) of %d species, shannon %.4f, evenness %.4f, %s holds %.1f%%",
		p.Stems, p.Richness, p.Shannon, p.Evenness, p.Dominant, 100*p.DominantShare)
}

// ByPlot measures the mixture of every plot that has living stems, in plot order.
func ByPlot(inv inventory.Inventory, year int) (map[string]Profile, error) {
	out := map[string]Profile{}
	for _, plot := range inv.Plots {
		stems := inventory.Filter(inv.Stems, func(stem inventory.Stem) bool {
			return stem.PlotID == plot.ID && stem.MeasuredYear == year && stem.IsLive()
		})
		if len(stems) == 0 {
			continue
		}
		profile, err := Of(stems)
		if err != nil {
			return nil, fmt.Errorf("plot %s: %w", plot.ID, err)
		}
		out[plot.ID] = profile
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no plot has a living stem in %d", year)
	}
	return out, nil
}
