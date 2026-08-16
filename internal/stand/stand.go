// Package stand turns plot measurements into the figures a stand is described by.
//
// Every figure here comes in two forms: what was counted in the plot, and what that
// implies per hectare. The second form is the one people quote and the one that goes
// wrong, because a plantation plot is a few hundred square metres and the scale factor is
// large: a plot of 400 square metres stands for a twenty fifth of a hectare, so 24 stems
// in the plot mean 600 stems per hectare. Get that factor wrong and every derived figure
// is wrong by the same factor while every plot level figure stays right, which is exactly
// the kind of error a summary hides.
package stand

import (
	"fmt"
	"math"
	"sort"

	"Canopy/internal/inventory"
)

// BasalAreaM2 returns the cross sectional area at breast height of one stem, in square
// metres, from its diameter in centimetres.
func BasalAreaM2(diameterCm float64) float64 {
	radiusM := diameterCm / 200
	return math.Pi * radiusM * radiusM
}

// PerHectare scales a quantity counted in a plot to a hectare. The plot area is recorded
// in square metres, so the hectare figure needs the plot area in hectares.
func PerHectare(value float64, plot inventory.Plot) (float64, error) {
	area := plot.AreaHectares()
	if area <= 0 {
		return 0, fmt.Errorf("plot %s has an area of %g square metres, so it stands for nothing",
			plot.ID, plot.AreaSquareMetres)
	}
	return value / area, nil
}

// MeanDiameterCm returns the arithmetic mean diameter of the measured stems.
func MeanDiameterCm(stems []inventory.Stem) float64 {
	total, count := 0.0, 0
	for _, stem := range stems {
		if !stem.Measured() {
			continue
		}
		total += stem.DiameterCm
		count++
	}
	if count == 0 {
		return 0
	}
	return total / float64(count)
}

// QuadraticMeanDiameterCm returns the diameter of the stem of mean basal area, which is
// the average a stand is actually described by: it weights the large stems the way the
// basal area does.
func QuadraticMeanDiameterCm(stems []inventory.Stem) float64 {
	total, count := 0.0, 0
	for _, stem := range stems {
		if !stem.Measured() {
			continue
		}
		total += stem.DiameterCm * stem.DiameterCm
		count++
	}
	if count == 0 {
		return 0
	}
	return math.Sqrt(total / float64(count))
}

// TotalBasalAreaM2 returns the basal area of the measured stems.
func TotalBasalAreaM2(stems []inventory.Stem) float64 {
	total := 0.0
	for _, stem := range stems {
		if !stem.Measured() {
			continue
		}
		total += BasalAreaM2(stem.DiameterCm)
	}
	return total
}

// TopHeightM returns the mean height of the tallest given share of the measured stems,
// which is the height figure a site's productivity is read from.
func TopHeightM(stems []inventory.Stem, share float64) (float64, error) {
	if share <= 0 || share > 1 {
		return 0, fmt.Errorf("a top height needs a share between 0 and 1, got %g", share)
	}
	heights := make([]float64, 0, len(stems))
	for _, stem := range stems {
		if !stem.Measured() {
			continue
		}
		heights = append(heights, stem.HeightM)
	}
	if len(heights) == 0 {
		return 0, fmt.Errorf("no measured stem has a height")
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(heights)))
	take := int(math.Ceil(share * float64(len(heights))))
	if take < 1 {
		take = 1
	}
	total := 0.0
	for _, height := range heights[:take] {
		total += height
	}
	return total / float64(take), nil
}

// Metrics describes one plot.
type Metrics struct {
	PlotID   string
	Stratum  string
	AreaHa   float64
	Recorded int
	Live     int
	Measured int
	// LivePerHectare and BasalAreaPerHectare are the scaled figures.
	LivePerHectare      float64
	BasalAreaPerHectare float64
	// BasalAreaM2 is what was measured in the plot itself.
	BasalAreaM2              float64
	MeanDiameterCm           float64
	QuadraticMeanDiameterCm  float64
	TopHeightM               float64
	MeanAnnualHeightGrowthM  float64
	StemsPerHectareByCounted float64
}

// Of returns the metrics of one plot of an inventory.
func Of(inv inventory.Inventory, plotID string, year int) (Metrics, error) {
	plot, known := inv.PlotByID(plotID)
	if !known {
		return Metrics{}, fmt.Errorf("plot %s is not in the inventory", plotID)
	}
	stems := inventory.Filter(inv.Stems, func(stem inventory.Stem) bool {
		return stem.PlotID == plotID && stem.MeasuredYear == year
	})
	if len(stems) == 0 {
		return Metrics{}, fmt.Errorf("plot %s has no records for %d", plotID, year)
	}
	live := inventory.Live(stems)
	out := Metrics{
		PlotID:                  plot.ID,
		Stratum:                 plot.Stratum,
		AreaHa:                  plot.AreaHectares(),
		Recorded:                len(stems),
		Live:                    len(live),
		BasalAreaM2:             TotalBasalAreaM2(stems),
		MeanDiameterCm:          MeanDiameterCm(stems),
		QuadraticMeanDiameterCm: QuadraticMeanDiameterCm(stems),
	}
	for _, stem := range stems {
		if stem.Measured() {
			out.Measured++
		}
	}
	density, err := PerHectare(float64(out.Live), plot)
	if err != nil {
		return Metrics{}, err
	}
	out.LivePerHectare = density
	basal, err := PerHectare(out.BasalAreaM2, plot)
	if err != nil {
		return Metrics{}, err
	}
	out.BasalAreaPerHectare = basal
	out.StemsPerHectareByCounted = density
	if out.Measured > 0 {
		top, err := TopHeightM(stems, 0.2)
		if err != nil {
			return Metrics{}, err
		}
		out.TopHeightM = top
		age := 0
		for _, stem := range stems {
			if stem.Measured() && stem.Age() > age {
				age = stem.Age()
			}
		}
		if age > 0 {
			out.MeanAnnualHeightGrowthM = top / float64(age)
		}
	}
	return out, nil
}

// All returns the metrics of every plot with records in the year, in plot order.
func All(inv inventory.Inventory, year int) ([]Metrics, error) {
	out := []Metrics{}
	for _, plot := range inv.Plots {
		stems := inventory.Filter(inv.Stems, func(stem inventory.Stem) bool {
			return stem.PlotID == plot.ID && stem.MeasuredYear == year
		})
		if len(stems) == 0 {
			continue
		}
		metrics, err := Of(inv, plot.ID, year)
		if err != nil {
			return nil, err
		}
		out = append(out, metrics)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no plot has records for %d", year)
	}
	return out, nil
}

// Class is one diameter class of a distribution.
type Class struct {
	LowCm       float64
	HighCm      float64
	Count       int
	BasalAreaM2 float64
}

// DiameterClasses groups the measured stems into classes of the given width.
func DiameterClasses(stems []inventory.Stem, widthCm float64) ([]Class, error) {
	if widthCm <= 0 {
		return nil, fmt.Errorf("a diameter class needs a positive width, got %g", widthCm)
	}
	widest := 0.0
	measured := 0
	for _, stem := range stems {
		if !stem.Measured() {
			continue
		}
		measured++
		if stem.DiameterCm > widest {
			widest = stem.DiameterCm
		}
	}
	if measured == 0 {
		return nil, fmt.Errorf("no measured stem has a diameter")
	}
	count := int(math.Floor(widest/widthCm)) + 1
	out := make([]Class, 0, count)
	for index := 0; index < count; index++ {
		out = append(out, Class{
			LowCm:  float64(index) * widthCm,
			HighCm: float64(index+1) * widthCm,
		})
	}
	for _, stem := range stems {
		if !stem.Measured() {
			continue
		}
		index := int(math.Floor(stem.DiameterCm / widthCm))
		if index >= len(out) {
			index = len(out) - 1
		}
		out[index].Count++
		out[index].BasalAreaM2 += BasalAreaM2(stem.DiameterCm)
	}
	return out, nil
}

// Total is the area weighted summary of several plots, which is the figure that stands for
// the whole trial rather than for any one plot.
type Total struct {
	Plots               int
	AreaHa              float64
	Live                int
	LivePerHectare      float64
	BasalAreaM2         float64
	BasalAreaPerHectare float64
}

// Summarise adds up the plots of a year.
func Summarise(inv inventory.Inventory, year int) (Total, error) {
	metrics, err := All(inv, year)
	if err != nil {
		return Total{}, err
	}
	out := Total{Plots: len(metrics)}
	for _, item := range metrics {
		out.AreaHa += item.AreaHa
		out.Live += item.Live
		out.BasalAreaM2 += item.BasalAreaM2
	}
	if out.AreaHa <= 0 {
		return Total{}, fmt.Errorf("the plots of %d cover no area", year)
	}
	out.LivePerHectare = float64(out.Live) / out.AreaHa
	out.BasalAreaPerHectare = out.BasalAreaM2 / out.AreaHa
	return out, nil
}
