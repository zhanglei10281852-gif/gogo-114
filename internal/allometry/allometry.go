// Package allometry turns measured diameters into biomass and carbon.
//
// Nobody weighs a standing tree. Its biomass is estimated from its diameter by an
// equation fitted to trees that were felled and weighed, and the equation belongs to the
// species and the size range it was fitted over. Two consequences follow, and both are
// enforced here rather than left to the caller. An equation applied to a species it was
// not fitted for is not an approximation, it is a number with no meaning, so an unknown
// species is an error and never a silent substitution. And an equation applied outside
// its fitted diameter range is an extrapolation, so it is counted and reported instead of
// being folded into the total unremarked.
package allometry

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"Canopy/internal/inventory"
)

// CarbonToCarbonDioxide converts a mass of carbon into the mass of carbon dioxide it
// stands for, which is the ratio of their molecular weights.
const CarbonToCarbonDioxide = 44.0 / 12.0

// Equation is a fitted relation between diameter at breast height and dry biomass.
//
// The aboveground biomass in kilograms is A times the diameter in centimetres raised to
// the power B. The root mass is taken as a fixed share of the aboveground mass, and the
// carbon mass as a fixed share of the total dry mass.
type Equation struct {
	Species        string
	A              float64
	B              float64
	MinDiameterCm  float64
	MaxDiameterCm  float64
	RootShootRatio float64
	CarbonFraction float64
	Source         string
}

// Validate checks that an equation could describe a tree.
func (e Equation) Validate() error {
	if strings.TrimSpace(e.Species) == "" {
		return fmt.Errorf("an equation needs a species")
	}
	if e.A <= 0 {
		return fmt.Errorf("equation for %s has a scale of %g", e.Species, e.A)
	}
	if e.B <= 1 || e.B > 4 {
		return fmt.Errorf("equation for %s has an exponent of %g, which is outside the plausible range",
			e.Species, e.B)
	}
	if e.MinDiameterCm <= 0 || e.MaxDiameterCm <= e.MinDiameterCm {
		return fmt.Errorf("equation for %s covers [%g, %g] cm", e.Species, e.MinDiameterCm, e.MaxDiameterCm)
	}
	if e.RootShootRatio < 0 || e.RootShootRatio > 1 {
		return fmt.Errorf("equation for %s has a root to shoot ratio of %g", e.Species, e.RootShootRatio)
	}
	if e.CarbonFraction <= 0 || e.CarbonFraction >= 1 {
		return fmt.Errorf("equation for %s has a carbon fraction of %g", e.Species, e.CarbonFraction)
	}
	return nil
}

// Covers reports whether a diameter lies in the range the equation was fitted over.
func (e Equation) Covers(diameterCm float64) bool {
	return diameterCm >= e.MinDiameterCm && diameterCm <= e.MaxDiameterCm
}

// AbovegroundKg returns the estimated aboveground dry mass of one stem.
func (e Equation) AbovegroundKg(diameterCm float64) (float64, error) {
	if diameterCm <= 0 {
		return 0, fmt.Errorf("a diameter of %g cm has no biomass", diameterCm)
	}
	return e.A * math.Pow(diameterCm, e.B), nil
}

// BelowgroundKg returns the estimated root mass of one stem.
func (e Equation) BelowgroundKg(diameterCm float64) (float64, error) {
	aboveground, err := e.AbovegroundKg(diameterCm)
	if err != nil {
		return 0, err
	}
	return aboveground * e.RootShootRatio, nil
}

// TotalKg returns the estimated total dry mass of one stem.
func (e Equation) TotalKg(diameterCm float64) (float64, error) {
	aboveground, err := e.AbovegroundKg(diameterCm)
	if err != nil {
		return 0, err
	}
	return aboveground * (1 + e.RootShootRatio), nil
}

// CarbonKg returns the estimated carbon held by one stem.
func (e Equation) CarbonKg(diameterCm float64) (float64, error) {
	total, err := e.TotalKg(diameterCm)
	if err != nil {
		return 0, err
	}
	return total * e.CarbonFraction, nil
}

// Describe renders the equation for a report.
func (e Equation) Describe() string {
	return fmt.Sprintf("%s: %g d^%g kg over [%g, %g] cm, roots %g of shoot, carbon %g (%s)",
		e.Species, e.A, e.B, e.MinDiameterCm, e.MaxDiameterCm, e.RootShootRatio,
		e.CarbonFraction, e.Source)
}

// Registry returns the fitted equations this tool knows, keyed by species.
//
// The numbers are invented for this study project. They are of a plausible shape for
// young plantation stems and they are not taken from any published fit.
func Registry() map[string]Equation {
	return map[string]Equation{
		"pinus": {
			Species: "pinus", A: 0.0605, B: 2.51,
			MinDiameterCm: 2, MaxDiameterCm: 60,
			RootShootRatio: 0.24, CarbonFraction: 0.47,
			Source: "invented for this study project",
		},
		"quercus": {
			Species: "quercus", A: 0.1183, B: 2.38,
			MinDiameterCm: 2, MaxDiameterCm: 70,
			RootShootRatio: 0.28, CarbonFraction: 0.48,
			Source: "invented for this study project",
		},
		"betula": {
			Species: "betula", A: 0.0714, B: 2.44,
			MinDiameterCm: 1.5, MaxDiameterCm: 45,
			RootShootRatio: 0.22, CarbonFraction: 0.47,
			Source: "invented for this study project",
		},
		"alnus": {
			Species: "alnus", A: 0.0821, B: 2.36,
			MinDiameterCm: 1.5, MaxDiameterCm: 40,
			RootShootRatio: 0.25, CarbonFraction: 0.46,
			Source: "invented for this study project",
		},
	}
}

// Names returns the species with a fitted equation, in alphabetical order.
func Names() []string {
	out := make([]string, 0, len(Registry()))
	for name := range Registry() {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Lookup returns the equation for a species. A species with no fitted equation is an
// error: substituting another species' equation would produce a total that looks just as
// authoritative as a real one.
func Lookup(species string) (Equation, error) {
	equation, known := Registry()[strings.ToLower(strings.TrimSpace(species))]
	if !known {
		return Equation{}, fmt.Errorf("no allometric equation for %q; the fitted species are %s",
			species, strings.Join(Names(), ", "))
	}
	return equation, nil
}

// Estimate is the biomass and carbon of a group of stems.
type Estimate struct {
	// Stems is how many live measured stems went into the estimate.
	Stems int
	// Skipped is how many stems had no usable diameter.
	Skipped int
	// Extrapolated is how many stems lay outside the fitted diameter range of their
	// equation, and so contribute a number the equation does not stand behind.
	Extrapolated  int
	AbovegroundKg float64
	BelowgroundKg float64
	TotalKg       float64
	CarbonKg      float64
	CarbonDioxide float64
}

// Add folds one stem into the estimate.
func (e *Estimate) Add(equation Equation, diameterCm float64) error {
	aboveground, err := equation.AbovegroundKg(diameterCm)
	if err != nil {
		return err
	}
	belowground := aboveground * equation.RootShootRatio
	total := aboveground + belowground
	carbon := total * equation.CarbonFraction
	e.Stems++
	if !equation.Covers(diameterCm) {
		e.Extrapolated++
	}
	e.AbovegroundKg += aboveground
	e.BelowgroundKg += belowground
	e.TotalKg += total
	e.CarbonKg += carbon
	e.CarbonDioxide += carbon * CarbonToCarbonDioxide
	return nil
}

// Summarise estimates the biomass and carbon of the live measured stems.
func Summarise(stems []inventory.Stem) (Estimate, error) {
	out := Estimate{}
	for _, stem := range stems {
		if !stem.Measured() {
			out.Skipped++
			continue
		}
		equation, err := Lookup(stem.Species)
		if err != nil {
			return Estimate{}, fmt.Errorf("stem %s: %w", stem.ID, err)
		}
		if err := out.Add(equation, stem.DiameterCm); err != nil {
			return Estimate{}, fmt.Errorf("stem %s: %w", stem.ID, err)
		}
	}
	return out, nil
}

// BySpecies estimates the biomass and carbon of each species separately, which is what a
// report needs when the mixture matters.
func BySpecies(stems []inventory.Stem) (map[string]Estimate, error) {
	out := map[string]Estimate{}
	for _, species := range inventory.Species(stems) {
		selected := inventory.Filter(stems, func(stem inventory.Stem) bool {
			return stem.Species == species
		})
		estimate, err := Summarise(selected)
		if err != nil {
			return nil, err
		}
		out[species] = estimate
	}
	return out, nil
}

// CarbonDioxideKg converts a carbon mass into carbon dioxide.
func CarbonDioxideKg(carbonKg float64) float64 { return carbonKg * CarbonToCarbonDioxide }
