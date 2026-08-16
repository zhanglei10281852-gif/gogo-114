// Package cli is the Canopy command surface.
//
// Exit codes are part of the contract: 0 means the command ran and produced an answer, 1
// means it could not run, and 2 means it ran and there was nothing to report. The last one
// matters here because an inventory year with no records, or a cohort list with nothing
// below the replanting threshold, is an answer a script has to be able to act on.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"Canopy/internal/allometry"
	"Canopy/internal/diversity"
	"Canopy/internal/growth"
	"Canopy/internal/inventory"
	"Canopy/internal/report"
	"Canopy/internal/sampling"
	"Canopy/internal/stand"
	"Canopy/internal/survival"
)

// Version identifies the build.
const Version = "canopy 1.0.0"

// Exit codes.
const (
	ExitOK    = 0
	ExitError = 1
	ExitEmpty = 2
)

// command is one subcommand.
type command struct {
	name    string
	summary string
	run     func(args []string, stdout, stderr io.Writer) (int, error)
}

// commands returns the subcommand table.
func commands() map[string]command {
	out := map[string]command{}
	for _, item := range []command{
		{"validate", "read a dataset and check every record", runValidate},
		{"stand", "stems, basal area and height per plot and per hectare", runStand},
		{"survival", "what became of each planting", runSurvival},
		{"growth", "diameter and height increments between two inventories", runGrowth},
		{"carbon", "biomass and carbon from the allometric equations", runCarbon},
		{"diversity", "how mixed the planting is", runDiversity},
		{"sample", "what the measured plots say about the whole planting", runSample},
		{"equations", "the allometric equations this tool knows", runEquations},
		{"report", "one figure per package for a dataset", runReport},
	} {
		out[item.name] = item
	}
	return out
}

// Run dispatches one invocation.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return ExitError
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, Version)
		fmt.Fprintln(stdout, "study tool only: a teaching implementation of plantation inventory analysis")
		return ExitOK
	case "help", "--help", "-h":
		usage(stdout)
		return ExitOK
	}
	chosen, known := commands()[args[0]]
	if !known {
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		usage(stderr)
		return ExitError
	}
	code, err := chosen.run(args[1:], stdout, stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return ExitError
	}
	return code
}

// usage prints the command surface.
func usage(writer io.Writer) {
	fmt.Fprintln(writer, Version)
	fmt.Fprintln(writer, "study tool only: a teaching implementation of plantation inventory analysis")
	fmt.Fprintln(writer, "")
	fmt.Fprintln(writer, "usage: canopy <command> [flags]")
	fmt.Fprintln(writer, "")
	table := report.Table{Gap: 2}
	names := make([]string, 0, len(commands()))
	for name := range commands() {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		table.AddRow("  "+name, commands()[name].summary)
	}
	fmt.Fprint(writer, table.Render())
	fmt.Fprintln(writer, "")
	fmt.Fprintln(writer, "exit codes: 0 produced an answer, 1 could not run, 2 ran and found nothing")
	fmt.Fprintln(writer, "datasets: "+strings.Join(datasetNames(), ", "))
	fmt.Fprintln(writer, "species with an equation: "+strings.Join(allometry.Names(), ", "))
	fmt.Fprintln(writer, "")
	fmt.Fprintln(writer, "the datasets and the equations are invented for this study project")
}

// parse reads the flags of one subcommand. A request for help is a successful run rather
// than a failure, and a bad flag reports itself once instead of once per layer.
func parse(set *flag.FlagSet, args []string, stdout, stderr io.Writer) (int, bool) {
	set.SetOutput(io.Discard)
	err := set.Parse(args)
	switch {
	case err == nil:
		return ExitOK, true
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprintf(stdout, "%s - %s\n\n", set.Name(), commands()[set.Name()].summary)
		set.SetOutput(stdout)
		set.PrintDefaults()
		return ExitOK, false
	default:
		fmt.Fprintln(stderr, err)
		set.SetOutput(stderr)
		set.PrintDefaults()
		return ExitError, false
	}
}

// dataFlags declares the flags every command that reads a dataset shares.
type dataFlags struct {
	name      string
	stems     *string
	plots     *string
	plantings *string
}

// declareData adds the dataset flags to a set.
func declareData(set *flag.FlagSet) *dataFlags {
	out := &dataFlags{}
	out.stems = set.String("stems", "", "read the stem table from this file")
	out.plots = set.String("plots", "", "read the plot table from this file")
	out.plantings = set.String("plantings", "", "read the planting table from this file")
	set.StringVar(&out.name, "dataset", "trial", "built in dataset to use")
	return out
}

// dataset is a dataset a command can work on.
type dataset struct {
	label     string
	inventory inventory.Inventory
	plantings []survival.Planting
	// StratumAreaHa is how much ground each stratum stands for, which is what turns plot
	// figures into a statement about the planting.
	stratumAreaHa map[string]float64
}

// resolve returns the dataset a command should work on.
func (d *dataFlags) resolve() (dataset, error) {
	if *d.stems != "" || *d.plots != "" || *d.plantings != "" {
		if *d.stems == "" || *d.plots == "" {
			return dataset{}, fmt.Errorf("reading from files needs both -stems and -plots")
		}
		stemText, err := os.ReadFile(*d.stems)
		if err != nil {
			return dataset{}, err
		}
		plotText, err := os.ReadFile(*d.plots)
		if err != nil {
			return dataset{}, err
		}
		stems, err := inventory.ParseStems(string(stemText))
		if err != nil {
			return dataset{}, fmt.Errorf("%s: %w", *d.stems, err)
		}
		plots, err := inventory.ParsePlots(string(plotText))
		if err != nil {
			return dataset{}, fmt.Errorf("%s: %w", *d.plots, err)
		}
		out := dataset{
			label:         fmt.Sprintf("%s with %s", *d.stems, *d.plots),
			inventory:     inventory.Inventory{Plots: plots, Stems: stems},
			stratumAreaHa: map[string]float64{},
		}
		for _, plot := range plots {
			out.stratumAreaHa[plot.Stratum] += 1
		}
		if *d.plantings != "" {
			plantingText, err := os.ReadFile(*d.plantings)
			if err != nil {
				return dataset{}, err
			}
			out.plantings, err = survival.ParsePlantings(string(plantingText))
			if err != nil {
				return dataset{}, fmt.Errorf("%s: %w", *d.plantings, err)
			}
		}
		return out, nil
	}
	built, known := datasets()[d.name]
	if !known {
		return dataset{}, fmt.Errorf("unknown dataset %q; the built in ones are %s",
			d.name, strings.Join(datasetNames(), ", "))
	}
	return built(), nil
}

// runValidate reads a dataset and checks every record.
func runValidate(args []string, stdout, stderr io.Writer) (int, error) {
	set := flag.NewFlagSet("validate", flag.ContinueOnError)
	flags := declareData(set)
	if code, ok := parse(set, args, stdout, stderr); !ok {
		return code, nil
	}
	data, err := flags.resolve()
	if err != nil {
		return ExitError, err
	}
	if err := data.inventory.Validate(); err != nil {
		return ExitError, err
	}
	years := data.inventory.Years()
	table := report.Table{
		Header:     []string{"measure", "value"},
		Alignments: []report.Alignment{report.AlignLeft, report.AlignRight},
	}
	table.AddRow("dataset", data.label)
	table.AddRow("plots", report.Int(len(data.inventory.Plots)))
	table.AddRow("stem records", report.Int(len(data.inventory.Stems)))
	table.AddRow("measurement years", report.Ints(years))
	table.AddRow("species", strings.Join(inventory.Species(data.inventory.Stems), " "))
	table.AddRow("cohorts", strings.Join(inventory.Cohorts(data.inventory.Stems), " "))
	table.AddRow("planting records", report.Int(len(data.plantings)))
	counts := inventory.CountByStatus(data.inventory.Stems)
	for _, status := range inventory.Statuses() {
		table.AddRow("records "+string(status), report.Int(counts[status]))
	}
	area := 0.0
	for _, plot := range data.inventory.Plots {
		area += plot.AreaHectares()
	}
	table.AddRow("measured area in hectares", report.Float(area))
	table.AddRow("validation", "passed")
	fmt.Fprint(stdout, table.Render())
	return ExitOK, nil
}

// runStand reports the stand figures of each plot.
func runStand(args []string, stdout, stderr io.Writer) (int, error) {
	set := flag.NewFlagSet("stand", flag.ContinueOnError)
	flags := declareData(set)
	year := set.Int("year", 0, "measurement year, or 0 for the latest")
	width := set.Float64("class", 4, "diameter class width in centimetres")
	if code, ok := parse(set, args, stdout, stderr); !ok {
		return code, nil
	}
	data, err := flags.resolve()
	if err != nil {
		return ExitError, err
	}
	if err := data.inventory.Validate(); err != nil {
		return ExitError, err
	}
	chosen, err := pickYear(data.inventory, *year)
	if err != nil {
		return ExitError, err
	}
	metrics, err := stand.All(data.inventory, chosen)
	if err != nil {
		return ExitError, err
	}
	total, err := stand.Summarise(data.inventory, chosen)
	if err != nil {
		return ExitError, err
	}
	fmt.Fprintf(stdout, "%s, measured in %d\n\n", data.label, chosen)
	table := report.Table{
		Header: []string{"plot", "stratum", "area ha", "live", "live per ha",
			"basal m2", "basal per ha", "mean dbh", "qmd", "top height"},
		Alignments: []report.Alignment{
			report.AlignLeft, report.AlignLeft, report.AlignRight, report.AlignRight,
			report.AlignRight, report.AlignRight, report.AlignRight, report.AlignRight,
			report.AlignRight, report.AlignRight,
		},
	}
	for _, item := range metrics {
		table.AddRow(item.PlotID, item.Stratum, report.Float(item.AreaHa),
			report.Int(item.Live), report.Float(item.LivePerHectare),
			report.Float(item.BasalAreaM2), report.Float(item.BasalAreaPerHectare),
			report.Float(item.MeanDiameterCm), report.Float(item.QuadraticMeanDiameterCm),
			report.Float(item.TopHeightM))
	}
	fmt.Fprint(stdout, table.Render())
	summary := report.Table{
		Header:     []string{"measure", "value"},
		Alignments: []report.Alignment{report.AlignLeft, report.AlignRight},
	}
	summary.AddRow("plots", report.Int(total.Plots))
	summary.AddRow("measured area in hectares", report.Float(total.AreaHa))
	summary.AddRow("live stems", report.Int(total.Live))
	summary.AddRow("live stems per hectare", report.Float(total.LivePerHectare))
	summary.AddRow("basal area in square metres", report.Float(total.BasalAreaM2))
	summary.AddRow("basal area per hectare", report.Float(total.BasalAreaPerHectare))
	fmt.Fprint(stdout, "\n"+summary.Render())
	classes, err := stand.DiameterClasses(data.inventory.InYear(chosen), *width)
	if err != nil {
		return ExitError, err
	}
	largest := 0
	for _, class := range classes {
		if class.Count > largest {
			largest = class.Count
		}
	}
	block := report.Table{
		Header: []string{"from cm", "to cm", "stems", "basal m2", ""},
		Alignments: []report.Alignment{
			report.AlignRight, report.AlignRight, report.AlignRight,
			report.AlignRight, report.AlignLeft,
		},
	}
	for _, class := range classes {
		block.AddRow(report.Float(class.LowCm), report.Float(class.HighCm),
			report.Int(class.Count), report.Float(class.BasalAreaM2),
			report.Bar(class.Count, largest, 28))
	}
	fmt.Fprint(stdout, "\n"+block.Render())
	return ExitOK, nil
}

// pickYear returns the year to work on.
func pickYear(inv inventory.Inventory, wanted int) (int, error) {
	years := inv.Years()
	if len(years) == 0 {
		return 0, fmt.Errorf("the inventory has no measurement years")
	}
	if wanted == 0 {
		return years[len(years)-1], nil
	}
	for _, year := range years {
		if year == wanted {
			return wanted, nil
		}
	}
	return 0, fmt.Errorf("the inventory has no records for %d; it has %s",
		wanted, report.Ints(years))
}

// runSurvival reports what became of each planting.
func runSurvival(args []string, stdout, stderr io.Writer) (int, error) {
	set := flag.NewFlagSet("survival", flag.ContinueOnError)
	flags := declareData(set)
	year := set.Int("year", 0, "assessment year, or 0 for the latest")
	threshold := set.Float64("threshold", 0.85, "survival rate below which replanting is called for")
	if code, ok := parse(set, args, stdout, stderr); !ok {
		return code, nil
	}
	data, err := flags.resolve()
	if err != nil {
		return ExitError, err
	}
	if err := data.inventory.Validate(); err != nil {
		return ExitError, err
	}
	if len(data.plantings) == 0 {
		return ExitError, fmt.Errorf("this dataset has no planting records, so survival cannot be worked out")
	}
	chosen, err := pickYear(data.inventory, *year)
	if err != nil {
		return ExitError, err
	}
	summaries, err := survival.ByCohort(data.plantings, data.inventory.Stems, chosen, *threshold)
	if err != nil {
		return ExitError, err
	}
	overall, err := survival.Summarise(summaries)
	if err != nil {
		return ExitError, err
	}
	fmt.Fprintf(stdout, "%s, assessed in %d against a threshold of %s\n\n",
		data.label, chosen, report.Float(*threshold))
	table := report.Table{
		Header: []string{"cohort", "plot", "species", "planted", "live", "dead",
			"missing", "unaccounted", "survival", "replant"},
		Alignments: []report.Alignment{
			report.AlignLeft, report.AlignLeft, report.AlignLeft, report.AlignRight,
			report.AlignRight, report.AlignRight, report.AlignRight, report.AlignRight,
			report.AlignRight, report.AlignRight,
		},
	}
	for _, item := range summaries {
		table.AddRow(item.Cohort, item.PlotID, item.Species, report.Int(item.Planted),
			report.Int(item.Live), report.Int(item.Dead), report.Int(item.Missing),
			report.Int(item.Unaccounted), report.Float(item.SurvivalRate),
			report.Bool(item.ReplantNeeded))
	}
	fmt.Fprint(stdout, table.Render())
	fmt.Fprintf(stdout, "\n%s\n", overall.Describe())
	if overall.NeedReplanting == 0 {
		fmt.Fprintf(stdout, "\nno cohort is below the threshold\n")
		return ExitEmpty, nil
	}
	return ExitOK, nil
}

// runGrowth reports the increments between two inventories.
func runGrowth(args []string, stdout, stderr io.Writer) (int, error) {
	set := flag.NewFlagSet("growth", flag.ContinueOnError)
	flags := declareData(set)
	from := set.Int("from", 0, "earlier measurement year, or 0 for the first")
	to := set.Int("to", 0, "later measurement year, or 0 for the last")
	if code, ok := parse(set, args, stdout, stderr); !ok {
		return code, nil
	}
	data, err := flags.resolve()
	if err != nil {
		return ExitError, err
	}
	if err := data.inventory.Validate(); err != nil {
		return ExitError, err
	}
	years := data.inventory.Years()
	if len(years) < 2 {
		return ExitError, fmt.Errorf("growth needs two measurement years, the dataset has %s",
			report.Ints(years))
	}
	earlier, later := years[0], years[len(years)-1]
	if *from != 0 {
		earlier, err = pickYear(data.inventory, *from)
		if err != nil {
			return ExitError, err
		}
	}
	if *to != 0 {
		later, err = pickYear(data.inventory, *to)
		if err != nil {
			return ExitError, err
		}
	}
	if later <= earlier {
		return ExitError, fmt.Errorf("%d is not later than %d", later, earlier)
	}
	match, err := growth.Pairs(data.inventory.InYear(earlier), data.inventory.InYear(later))
	if err != nil {
		return ExitError, err
	}
	summary, err := growth.Summarise(match)
	if err != nil {
		return ExitError, err
	}
	fmt.Fprintf(stdout, "%s, %d to %d\n\n", data.label, earlier, later)
	table := report.Table{
		Header:     []string{"measure", "value"},
		Alignments: []report.Alignment{report.AlignLeft, report.AlignRight},
	}
	table.AddRow("records earlier", report.Int(len(data.inventory.InYear(earlier))))
	table.AddRow("records later", report.Int(len(data.inventory.InYear(later))))
	table.AddRow("matched positions", report.Int(summary.Matched))
	table.AddRow("lost positions", report.Int(len(match.Lost)))
	table.AddRow("added positions", report.Int(len(match.Added)))
	table.AddRow("growing positions", report.Int(summary.Growing))
	table.AddRow("died over the period", report.Int(summary.Died))
	table.AddRow("period in years", report.Int(summary.Years))
	table.AddRow("mean diameter increment cm", report.Float(summary.MeanDiameterIncrementCm))
	table.AddRow("mean height increment m", report.Float(summary.MeanHeightIncrementM))
	table.AddRow("periodic annual increment cm", report.Float(summary.PeriodicAnnualIncrementCm))
	table.AddRow("mean annual increment cm", report.Float(summary.MeanAnnualIncrementCm))
	table.AddRow("shrunk positions", report.Int(summary.Shrunk))
	fmt.Fprint(stdout, table.Render())
	best, rate, err := growth.Fastest(match)
	if err != nil {
		return ExitError, err
	}
	fmt.Fprintf(stdout, "\nfastest position: %s at %s cm a year\n", best, report.Float(rate))
	bySpecies, err := growth.BySpecies(match)
	if err != nil {
		return ExitError, err
	}
	block := report.Table{
		Header: []string{"species", "growing", "mean increment cm", "annual cm"},
		Alignments: []report.Alignment{
			report.AlignLeft, report.AlignRight, report.AlignRight, report.AlignRight,
		},
	}
	names := make([]string, 0, len(bySpecies))
	for name := range bySpecies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		item := bySpecies[name]
		block.AddRow(name, report.Int(item.Growing),
			report.Float(item.MeanDiameterIncrementCm),
			report.Float(item.PeriodicAnnualIncrementCm))
	}
	fmt.Fprint(stdout, "\n"+block.Render())
	return ExitOK, nil
}

// runCarbon reports biomass and carbon.
func runCarbon(args []string, stdout, stderr io.Writer) (int, error) {
	set := flag.NewFlagSet("carbon", flag.ContinueOnError)
	flags := declareData(set)
	year := set.Int("year", 0, "measurement year, or 0 for the latest")
	if code, ok := parse(set, args, stdout, stderr); !ok {
		return code, nil
	}
	data, err := flags.resolve()
	if err != nil {
		return ExitError, err
	}
	if err := data.inventory.Validate(); err != nil {
		return ExitError, err
	}
	chosen, err := pickYear(data.inventory, *year)
	if err != nil {
		return ExitError, err
	}
	stems := data.inventory.InYear(chosen)
	estimate, err := allometry.Summarise(stems)
	if err != nil {
		return ExitError, err
	}
	total, err := stand.Summarise(data.inventory, chosen)
	if err != nil {
		return ExitError, err
	}
	fmt.Fprintf(stdout, "%s, measured in %d\n\n", data.label, chosen)
	table := report.Table{
		Header:     []string{"measure", "value"},
		Alignments: []report.Alignment{report.AlignLeft, report.AlignRight},
	}
	table.AddRow("measured stems", report.Int(estimate.Stems))
	table.AddRow("stems without a diameter", report.Int(estimate.Skipped))
	table.AddRow("outside the fitted range", report.Int(estimate.Extrapolated))
	table.AddRow("aboveground kg", report.Float(estimate.AbovegroundKg))
	table.AddRow("belowground kg", report.Float(estimate.BelowgroundKg))
	table.AddRow("total dry kg", report.Float(estimate.TotalKg))
	table.AddRow("carbon kg", report.Float(estimate.CarbonKg))
	table.AddRow("carbon dioxide kg", report.Float(estimate.CarbonDioxide))
	if total.AreaHa > 0 {
		table.AddRow("carbon kg per hectare", report.Float(estimate.CarbonKg/total.AreaHa))
		table.AddRow("carbon dioxide t per hectare",
			report.Float(estimate.CarbonDioxide/1000/total.AreaHa))
	}
	fmt.Fprint(stdout, table.Render())
	bySpecies, err := allometry.BySpecies(stems)
	if err != nil {
		return ExitError, err
	}
	block := report.Table{
		Header: []string{"species", "stems", "aboveground kg", "carbon kg", "outside range"},
		Alignments: []report.Alignment{
			report.AlignLeft, report.AlignRight, report.AlignRight,
			report.AlignRight, report.AlignRight,
		},
	}
	names := make([]string, 0, len(bySpecies))
	for name := range bySpecies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		item := bySpecies[name]
		block.AddRow(name, report.Int(item.Stems), report.Float(item.AbovegroundKg),
			report.Float(item.CarbonKg), report.Int(item.Extrapolated))
	}
	fmt.Fprint(stdout, "\n"+block.Render())
	if estimate.Stems == 0 {
		fmt.Fprintf(stdout, "\nno stem in %d carries a diameter, so there is no biomass to report\n", chosen)
		return ExitEmpty, nil
	}
	return ExitOK, nil
}

// runDiversity reports the species mixture.
func runDiversity(args []string, stdout, stderr io.Writer) (int, error) {
	set := flag.NewFlagSet("diversity", flag.ContinueOnError)
	flags := declareData(set)
	year := set.Int("year", 0, "measurement year, or 0 for the latest")
	threshold := set.Float64("monoculture", 0.8, "share of one species that counts as a monoculture")
	if code, ok := parse(set, args, stdout, stderr); !ok {
		return code, nil
	}
	data, err := flags.resolve()
	if err != nil {
		return ExitError, err
	}
	if err := data.inventory.Validate(); err != nil {
		return ExitError, err
	}
	chosen, err := pickYear(data.inventory, *year)
	if err != nil {
		return ExitError, err
	}
	profile, err := diversity.Of(data.inventory.InYear(chosen))
	if err != nil {
		return ExitError, err
	}
	monoculture, err := profile.Monoculture(*threshold)
	if err != nil {
		return ExitError, err
	}
	fmt.Fprintf(stdout, "%s, measured in %d\n\n", data.label, chosen)
	table := report.Table{
		Header:     []string{"measure", "value"},
		Alignments: []report.Alignment{report.AlignLeft, report.AlignRight},
	}
	table.AddRow("living stems", report.Int(profile.Stems))
	table.AddRow("species", report.Int(profile.Richness))
	table.AddRow("shannon index", report.Float(profile.Shannon))
	table.AddRow("effective species", report.Float(profile.EffectiveSpecies()))
	table.AddRow("simpson index", report.Float(profile.Simpson))
	table.AddRow("simpson diversity", report.Float(profile.SimpsonDiversity()))
	table.AddRow("evenness", report.Float(profile.Evenness))
	table.AddRow("dominant species", profile.Dominant)
	table.AddRow("dominant share", report.Float(profile.DominantShare))
	table.AddRow("monoculture at "+report.Float(*threshold), report.Bool(monoculture))
	fmt.Fprint(stdout, table.Render())
	block := report.Table{
		Header:     []string{"species", "stems", "share"},
		Alignments: []report.Alignment{report.AlignLeft, report.AlignRight, report.AlignRight},
	}
	for _, share := range profile.Shares {
		block.AddRow(share.Species, report.Int(share.Stems), report.Float(share.Proportion))
	}
	fmt.Fprint(stdout, "\n"+block.Render())
	return ExitOK, nil
}

// runSample reports what the measured plots say about the whole planting.
func runSample(args []string, stdout, stderr io.Writer) (int, error) {
	set := flag.NewFlagSet("sample", flag.ContinueOnError)
	flags := declareData(set)
	year := set.Int("year", 0, "measurement year, or 0 for the latest")
	target := set.Float64("target", 0.1, "relative error a design should reach")
	if code, ok := parse(set, args, stdout, stderr); !ok {
		return code, nil
	}
	data, err := flags.resolve()
	if err != nil {
		return ExitError, err
	}
	if err := data.inventory.Validate(); err != nil {
		return ExitError, err
	}
	chosen, err := pickYear(data.inventory, *year)
	if err != nil {
		return ExitError, err
	}
	metrics, err := stand.All(data.inventory, chosen)
	if err != nil {
		return ExitError, err
	}
	observations := make([]sampling.Observation, 0, len(metrics))
	for _, item := range metrics {
		observations = append(observations, sampling.Observation{
			PlotID:  item.PlotID,
			Stratum: item.Stratum,
			Value:   item.LivePerHectare,
			AreaHa:  item.AreaHa,
		})
	}
	estimate, err := sampling.Mean(observations)
	if err != nil {
		return ExitError, err
	}
	fmt.Fprintf(stdout, "%s, measured in %d, live stems per hectare\n\n", data.label, chosen)
	table := report.Table{
		Header:     []string{"measure", "value"},
		Alignments: []report.Alignment{report.AlignLeft, report.AlignRight},
	}
	table.AddRow("plots", report.Int(estimate.Plots))
	table.AddRow("mean", report.Float(estimate.Mean))
	table.AddRow("lowest plot", report.Float(estimate.Min))
	table.AddRow("highest plot", report.Float(estimate.Max))
	table.AddRow("standard deviation", report.Float(estimate.StandardDeviation))
	table.AddRow("standard error", report.Float(estimate.StandardError))
	table.AddRow("interval low", report.Float(estimate.Low))
	table.AddRow("interval high", report.Float(estimate.High))
	table.AddRow("relative error", report.Float(estimate.RelativeError()))
	if needed, err := sampling.PlotsNeeded(estimate, *target); err == nil {
		table.AddRow("plots needed for "+report.Float(*target), report.Int(needed))
	}
	fmt.Fprint(stdout, table.Render())
	if len(data.stratumAreaHa) > 0 {
		combined, strata, err := sampling.Stratified(observations, data.stratumAreaHa)
		if err != nil {
			return ExitError, err
		}
		block := report.Table{
			Header: []string{"stratum", "area ha", "weight", "plots", "mean", "interval low", "interval high"},
			Alignments: []report.Alignment{
				report.AlignLeft, report.AlignRight, report.AlignRight, report.AlignRight,
				report.AlignRight, report.AlignRight, report.AlignRight,
			},
		}
		for _, item := range strata {
			block.AddRow(item.Stratum, report.Float(item.AreaHa), report.Float(item.Weight),
				report.Int(item.Estimate.Plots), report.Float(item.Estimate.Mean),
				report.Float(item.Estimate.Low), report.Float(item.Estimate.High))
		}
		fmt.Fprint(stdout, "\n"+block.Render())
		fmt.Fprintf(stdout, "\nstratified: %s\n", combined.Describe())
		area := 0.0
		for _, value := range data.stratumAreaHa {
			area += value
		}
		mean, low, high, err := sampling.Total(combined, area)
		if err != nil {
			return ExitError, err
		}
		fmt.Fprintf(stdout, "over %s hectares: %s stems, between %s and %s\n",
			report.Float(area), report.Float(mean), report.Float(low), report.Float(high))
	}
	return ExitOK, nil
}

// runEquations prints the allometric equations.
func runEquations(args []string, stdout, stderr io.Writer) (int, error) {
	set := flag.NewFlagSet("equations", flag.ContinueOnError)
	if code, ok := parse(set, args, stdout, stderr); !ok {
		return code, nil
	}
	table := report.Table{
		Header: []string{"species", "scale", "exponent", "from cm", "to cm",
			"root share", "carbon share", "kg at 10 cm"},
		Alignments: []report.Alignment{
			report.AlignLeft, report.AlignRight, report.AlignRight, report.AlignRight,
			report.AlignRight, report.AlignRight, report.AlignRight, report.AlignRight,
		},
	}
	for _, name := range allometry.Names() {
		equation, err := allometry.Lookup(name)
		if err != nil {
			return ExitError, err
		}
		if err := equation.Validate(); err != nil {
			return ExitError, err
		}
		mass, err := equation.AbovegroundKg(10)
		if err != nil {
			return ExitError, err
		}
		table.AddRow(equation.Species, report.Float(equation.A), report.Float(equation.B),
			report.Float(equation.MinDiameterCm), report.Float(equation.MaxDiameterCm),
			report.Float(equation.RootShootRatio), report.Float(equation.CarbonFraction),
			report.Float(mass))
	}
	fmt.Fprint(stdout, table.Render())
	fmt.Fprintln(stdout, "")
	fmt.Fprintln(stdout, "the equations are invented for this study project and fit no published dataset")
	fmt.Fprintf(stdout, "carbon becomes carbon dioxide by a factor of %s\n",
		report.Float(allometry.CarbonToCarbonDioxide))
	return ExitOK, nil
}

// runReport prints one figure per package for a dataset.
func runReport(args []string, stdout, stderr io.Writer) (int, error) {
	set := flag.NewFlagSet("report", flag.ContinueOnError)
	flags := declareData(set)
	if code, ok := parse(set, args, stdout, stderr); !ok {
		return code, nil
	}
	data, err := flags.resolve()
	if err != nil {
		return ExitError, err
	}
	if err := data.inventory.Validate(); err != nil {
		return ExitError, err
	}
	years := data.inventory.Years()
	latest := years[len(years)-1]
	table := report.Table{
		Header:     []string{"package", "check", "value"},
		Alignments: []report.Alignment{report.AlignLeft, report.AlignLeft, report.AlignRight},
	}
	table.AddRow("inventory", "stem records", report.Int(len(data.inventory.Stems)))
	table.AddRow("inventory", "living stems in the latest year",
		report.Int(len(inventory.Live(data.inventory.InYear(latest)))))

	total, err := stand.Summarise(data.inventory, latest)
	if err != nil {
		return ExitError, err
	}
	table.AddRow("stand", "live stems per hectare", report.Float(total.LivePerHectare))
	table.AddRow("stand", "basal area per hectare", report.Float(total.BasalAreaPerHectare))

	if len(data.plantings) > 0 {
		summaries, err := survival.ByCohort(data.plantings, data.inventory.Stems, latest, 0.85)
		if err != nil {
			return ExitError, err
		}
		overall, err := survival.Summarise(summaries)
		if err != nil {
			return ExitError, err
		}
		table.AddRow("survival", "surviving share of the planted stems",
			report.Float(overall.SurvivalRate))
		table.AddRow("survival", "cohorts below the threshold", report.Int(overall.NeedReplanting))
	}

	if len(years) > 1 {
		match, err := growth.Pairs(data.inventory.InYear(years[0]), data.inventory.InYear(latest))
		if err != nil {
			return ExitError, err
		}
		summary, err := growth.Summarise(match)
		if err != nil {
			return ExitError, err
		}
		table.AddRow("growth", "periodic annual diameter increment cm",
			report.Float(summary.PeriodicAnnualIncrementCm))
		table.AddRow("growth", "positions lost between the inventories", report.Int(len(match.Lost)))
	}

	estimate, err := allometry.Summarise(data.inventory.InYear(latest))
	if err != nil {
		return ExitError, err
	}
	table.AddRow("allometry", "carbon in the measured plots kg", report.Float(estimate.CarbonKg))
	if total.AreaHa > 0 {
		table.AddRow("allometry", "carbon dioxide t per hectare",
			report.Float(estimate.CarbonDioxide/1000/total.AreaHa))
	}

	profile, err := diversity.Of(data.inventory.InYear(latest))
	if err != nil {
		return ExitError, err
	}
	table.AddRow("diversity", "shannon index", report.Float(profile.Shannon))
	table.AddRow("diversity", "evenness", report.Float(profile.Evenness))

	metrics, err := stand.All(data.inventory, latest)
	if err != nil {
		return ExitError, err
	}
	observations := make([]sampling.Observation, 0, len(metrics))
	for _, item := range metrics {
		observations = append(observations, sampling.Observation{
			PlotID: item.PlotID, Stratum: item.Stratum,
			Value: item.LivePerHectare, AreaHa: item.AreaHa,
		})
	}
	sample, err := sampling.Mean(observations)
	if err != nil {
		return ExitError, err
	}
	table.AddRow("sampling", "mean live stems per hectare", report.Float(sample.Mean))
	table.AddRow("sampling", "relative error of that mean", report.Float(sample.RelativeError()))
	fmt.Fprint(stdout, table.Render())
	return ExitOK, nil
}
