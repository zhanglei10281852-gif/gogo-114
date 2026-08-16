package cli

import (
	"fmt"
	"math"
	"sort"

	"Canopy/internal/inventory"
	"Canopy/internal/survival"
)

// stream is a small deterministic generator. The built in datasets have to look like field
// data, with diameters that vary from stem to stem, and they also have to be the same every
// time anyone runs the tool, so the variation comes from a fixed recurrence rather than
// from the clock.
type stream struct {
	state uint64
}

// newStream returns a generator seeded by a name, so that each dataset varies in its own
// way and every run of that dataset is identical.
func newStream(seed uint64) *stream {
	return &stream{state: seed*2862933555777941757 + 3037000493}
}

// next returns the next value in the half open unit interval.
func (s *stream) next() float64 {
	s.state = s.state*6364136223846793005 + 1442695040888963407
	return float64(s.state>>11) / float64(uint64(1)<<53)
}

// between returns the next value scaled into a range.
func (s *stream) between(low, high float64) float64 {
	return low + (high-low)*s.next()
}

// round2 keeps a generated measurement to two decimals, which is how a field sheet records
// a diameter or a height.
func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

// cohortPlan describes one planting to generate.
type cohortPlan struct {
	cohort  string
	plotID  string
	species string
	year    int
	planted int
	// dead and missing are how many positions of the planting are found in that state at
	// the first assessment.
	dead    int
	missing int
	// removed is how many living positions are gone from the later inventory altogether,
	// which is what a thinning or a salvage cut leaves behind: no record at all.
	removed int
	// diedLater is how many positions alive at the first assessment are found dead at the
	// second one.
	diedLater int
	// vigour scales the growth of the planting, which is what makes one stratum better
	// than another.
	vigour float64
}

// datasetPlan describes a whole dataset to generate.
type datasetPlan struct {
	label       string
	seed        uint64
	plots       []inventory.Plot
	cohorts     []cohortPlan
	firstYear   int
	secondYear  int
	stratumArea map[string]float64
}

// build turns a plan into records.
func (p datasetPlan) build() dataset {
	source := newStream(p.seed)
	out := dataset{
		label:         p.label,
		inventory:     inventory.Inventory{Plots: append([]inventory.Plot(nil), p.plots...)},
		stratumAreaHa: map[string]float64{},
	}
	for name, area := range p.stratumArea {
		out.stratumAreaHa[name] = area
	}
	for _, plan := range p.cohorts {
		out.plantings = append(out.plantings, survival.Planting{
			Cohort:  plan.cohort,
			PlotID:  plan.plotID,
			Species: plan.species,
			Year:    plan.year,
			Planted: plan.planted,
		})
		type position struct {
			id       string
			status   inventory.Status
			diameter float64
			height   float64
		}
		positions := make([]position, 0, plan.planted)
		for index := 0; index < plan.planted; index++ {
			current := position{
				id:     fmt.Sprintf("%s-%03d", plan.cohort, index+1),
				status: inventory.StatusLive,
			}
			switch {
			case index < plan.dead:
				current.status = inventory.StatusDead
			case index < plan.dead+plan.missing:
				current.status = inventory.StatusMissing
			default:
				current.diameter = round2(source.between(3.2, 6.8) * plan.vigour)
				current.height = round2(source.between(3.4, 5.6) * plan.vigour)
			}
			positions = append(positions, current)
		}
		// A planting made after the first assessment appears in the later inventory only,
		// which is what a replanting looks like in the records.
		replant := plan.year > p.firstYear
		if !replant {
			for _, current := range positions {
				out.inventory.Stems = append(out.inventory.Stems, inventory.Stem{
					ID:           current.id,
					PlotID:       plan.plotID,
					Cohort:       plan.cohort,
					Species:      plan.species,
					PlantedYear:  plan.year,
					MeasuredYear: p.firstYear,
					DiameterCm:   current.diameter,
					HeightM:      current.height,
					Status:       current.status,
				})
			}
		}
		if replant {
			for _, current := range positions {
				out.inventory.Stems = append(out.inventory.Stems, inventory.Stem{
					ID:           current.id,
					PlotID:       plan.plotID,
					Cohort:       plan.cohort,
					Species:      plan.species,
					PlantedYear:  plan.year,
					MeasuredYear: p.secondYear,
					DiameterCm:   current.diameter,
					HeightM:      current.height,
					Status:       current.status,
				})
			}
			continue
		}
		// The later inventory drops the removed positions entirely, turns a few living
		// stems into dead ones, and grows the rest.
		removed, died := plan.removed, plan.diedLater
		for _, current := range positions {
			if current.status == inventory.StatusLive && removed > 0 {
				removed--
				continue
			}
			later := current
			switch {
			case current.status != inventory.StatusLive:
				// A dead or missing position stays that way.
			case died > 0:
				died--
				later.status = inventory.StatusDead
				later.diameter = 0
				later.height = 0
			default:
				later.diameter = round2(current.diameter + source.between(2.6, 4.4)*plan.vigour)
				later.height = round2(current.height + source.between(2.2, 3.8)*plan.vigour)
			}
			out.inventory.Stems = append(out.inventory.Stems, inventory.Stem{
				ID:           later.id,
				PlotID:       plan.plotID,
				Cohort:       plan.cohort,
				Species:      plan.species,
				PlantedYear:  plan.year,
				MeasuredYear: p.secondYear,
				DiameterCm:   later.diameter,
				HeightM:      later.height,
				Status:       later.status,
			})
		}
	}
	sort.SliceStable(out.inventory.Stems, func(i, j int) bool {
		left, right := out.inventory.Stems[i], out.inventory.Stems[j]
		if left.MeasuredYear != right.MeasuredYear {
			return left.MeasuredYear < right.MeasuredYear
		}
		return left.ID < right.ID
	})
	return out
}

// datasets returns the built in datasets. Every one of them is invented for this study
// project: the plots, the plantings and the measurements describe no real planting.
func datasets() map[string]func() dataset {
	return map[string]func() dataset{
		"trial": func() dataset {
			return datasetPlan{
				label:      "trial: a four plot mixed species trial, invented",
				seed:       11,
				firstYear:  2019,
				secondYear: 2024,
				plots: []inventory.Plot{
					{ID: "P1", AreaSquareMetres: 400, Stratum: "valley"},
					{ID: "P2", AreaSquareMetres: 400, Stratum: "valley"},
					{ID: "P3", AreaSquareMetres: 400, Stratum: "ridge"},
					{ID: "P4", AreaSquareMetres: 400, Stratum: "ridge"},
				},
				stratumArea: map[string]float64{"valley": 42, "ridge": 18},
				cohorts: []cohortPlan{
					{cohort: "C1", plotID: "P1", species: "pinus", year: 2015, planted: 24,
						dead: 1, missing: 1, removed: 2, diedLater: 1, vigour: 1.08},
					{cohort: "C2", plotID: "P2", species: "quercus", year: 2015, planted: 24,
						dead: 2, missing: 1, removed: 1, diedLater: 2, vigour: 0.94},
					{cohort: "C3", plotID: "P3", species: "pinus", year: 2016, planted: 20,
						dead: 3, missing: 2, removed: 1, diedLater: 2, vigour: 0.82},
					{cohort: "C4", plotID: "P4", species: "betula", year: 2016, planted: 20,
						dead: 4, missing: 3, removed: 1, diedLater: 1, vigour: 0.76},
					// C5 is the replanting that followed the poor survival of C4, so it
					// appears in the later inventory only.
					{cohort: "C5", plotID: "P4", species: "alnus", year: 2020, planted: 12,
						dead: 1, missing: 1, removed: 0, diedLater: 0, vigour: 0.62},
				},
			}.build()
		},
		"block": func() dataset {
			return datasetPlan{
				label:      "block: a six plot production block, invented",
				seed:       29,
				firstYear:  2018,
				secondYear: 2023,
				plots: []inventory.Plot{
					{ID: "B1", AreaSquareMetres: 500, Stratum: "north"},
					{ID: "B2", AreaSquareMetres: 500, Stratum: "north"},
					{ID: "B3", AreaSquareMetres: 500, Stratum: "north"},
					{ID: "B4", AreaSquareMetres: 500, Stratum: "south"},
					{ID: "B5", AreaSquareMetres: 500, Stratum: "south"},
					{ID: "B6", AreaSquareMetres: 500, Stratum: "south"},
				},
				stratumArea: map[string]float64{"north": 96, "south": 64},
				cohorts: []cohortPlan{
					{cohort: "N1", plotID: "B1", species: "pinus", year: 2014, planted: 30,
						dead: 2, missing: 1, removed: 3, diedLater: 1, vigour: 1.12},
					{cohort: "N2", plotID: "B2", species: "pinus", year: 2014, planted: 30,
						dead: 1, missing: 2, removed: 2, diedLater: 2, vigour: 1.05},
					{cohort: "N3", plotID: "B3", species: "alnus", year: 2014, planted: 30,
						dead: 3, missing: 1, removed: 2, diedLater: 1, vigour: 0.98},
					{cohort: "S1", plotID: "B4", species: "quercus", year: 2015, planted: 25,
						dead: 4, missing: 2, removed: 1, diedLater: 2, vigour: 0.88},
					{cohort: "S2", plotID: "B5", species: "quercus", year: 2015, planted: 25,
						dead: 5, missing: 3, removed: 1, diedLater: 1, vigour: 0.8},
					{cohort: "S3", plotID: "B6", species: "betula", year: 2015, planted: 25,
						dead: 6, missing: 2, removed: 2, diedLater: 2, vigour: 0.72},
				},
			}.build()
		},
		"monoculture": func() dataset {
			return datasetPlan{
				label:      "monoculture: a three plot single species planting, invented",
				seed:       53,
				firstYear:  2017,
				secondYear: 2022,
				plots: []inventory.Plot{
					{ID: "M1", AreaSquareMetres: 300, Stratum: "flat"},
					{ID: "M2", AreaSquareMetres: 300, Stratum: "flat"},
					{ID: "M3", AreaSquareMetres: 300, Stratum: "flat"},
				},
				stratumArea: map[string]float64{"flat": 120},
				cohorts: []cohortPlan{
					{cohort: "K1", plotID: "M1", species: "pinus", year: 2013, planted: 18,
						dead: 1, missing: 0, removed: 1, diedLater: 1, vigour: 1.1},
					{cohort: "K2", plotID: "M2", species: "pinus", year: 2013, planted: 18,
						dead: 0, missing: 1, removed: 2, diedLater: 0, vigour: 1.02},
					{cohort: "K3", plotID: "M3", species: "pinus", year: 2013, planted: 18,
						dead: 2, missing: 1, removed: 1, diedLater: 1, vigour: 0.95},
				},
			}.build()
		},
	}
}

// datasetNames returns the built in dataset names in order.
func datasetNames() []string {
	out := make([]string, 0, len(datasets()))
	for name := range datasets() {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
