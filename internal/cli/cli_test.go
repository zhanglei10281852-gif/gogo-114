package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// run executes one invocation and returns the exit code with both streams.
func run(args ...string) (int, string, string) {
	var stdout, stderr strings.Builder
	code := Run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// wants fails the test unless the text holds every fragment.
func wants(t *testing.T, text string, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(text, fragment) {
			t.Fatalf("output is missing %q:\n%s", fragment, text)
		}
	}
}

func TestRunWithoutArgumentsPrintsUsage(t *testing.T) {
	code, stdout, stderr := run()
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want nothing", stdout)
	}
	wants(t, stderr, "usage: canopy <command>")
}

func TestRunHelp(t *testing.T) {
	for _, argument := range []string{"help", "--help", "-h"} {
		code, stdout, _ := run(argument)
		if code != ExitOK {
			t.Fatalf("%s: code = %d, want %d", argument, code, ExitOK)
		}
		wants(t, stdout,
			"usage: canopy <command>",
			"study tool only",
			"exit codes: 0 produced an answer, 1 could not run, 2 ran and found nothing",
			"validate", "stand", "survival", "growth", "carbon", "diversity", "sample",
			"equations", "report",
			"datasets: block, monoculture, trial",
			"species with an equation: alnus, betula, pinus, quercus",
			"invented for this study project")
	}
}

func TestRunVersion(t *testing.T) {
	for _, argument := range []string{"version", "--version", "-v"} {
		code, stdout, _ := run(argument)
		if code != ExitOK {
			t.Fatalf("%s: code = %d, want %d", argument, code, ExitOK)
		}
		wants(t, stdout, Version)
	}
}

func TestRunUnknownCommand(t *testing.T) {
	code, _, stderr := run("thin")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	wants(t, stderr, `unknown command "thin"`, "usage: canopy <command>")
}

func TestSubcommandHelpFlag(t *testing.T) {
	code, stdout, _ := run("stand", "-h")
	if code != ExitOK {
		t.Fatalf("code = %d, want %d", code, ExitOK)
	}
	wants(t, stdout, "stand - stems, basal area and height", "-dataset", "-year", "-class")
}

func TestSubcommandRejectsAnUnknownFlag(t *testing.T) {
	code, _, stderr := run("stand", "-nope")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	wants(t, stderr, "flag provided but not defined")
}

func TestValidate(t *testing.T) {
	code, stdout, stderr := run("validate")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	wants(t, stdout, "trial", "plots", "4", "stem records", "183",
		"measurement years", "2019 2024", "alnus betula pinus quercus",
		"C1 C2 C3 C4 C5", "planting records", "5", "records live", "records dead",
		"records missing", "measured area in hectares", "0.16", "validation", "passed")
}

func TestValidateEveryDataset(t *testing.T) {
	for _, name := range []string{"trial", "block", "monoculture"} {
		code, stdout, stderr := run("validate", "-dataset", name)
		if code != ExitOK {
			t.Fatalf("%s: code = %d, stderr = %q", name, code, stderr)
		}
		wants(t, stdout, name, "validation", "passed")
	}
}

func TestUnknownDataset(t *testing.T) {
	code, _, stderr := run("validate", "-dataset", "orchard")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	wants(t, stderr, `unknown dataset "orchard"`, "block, monoculture, trial")
}

func TestEquations(t *testing.T) {
	code, stdout, stderr := run("equations")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	wants(t, stdout, "species", "scale", "exponent", "root share", "carbon share",
		"kg at 10 cm", "alnus", "betula", "pinus", "quercus",
		"invented for this study project", "3.66667")
}

func TestStand(t *testing.T) {
	code, stdout, stderr := run("stand")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	wants(t, stdout, "measured in 2024", "plot", "stratum", "live per ha", "basal per ha",
		"mean dbh", "qmd", "top height", "P1", "valley", "P4", "ridge",
		"live stems", "70", "live stems per hectare", "437.5",
		"measured area in hectares", "0.16", "from cm", "to cm", "stems")
}

func TestStandOfTheEarlierYear(t *testing.T) {
	code, stdout, stderr := run("stand", "-year", "2019")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	wants(t, stdout, "measured in 2019", "live stems per hectare", "443.75")
}

func TestStandRejectsBadFlags(t *testing.T) {
	for _, args := range [][]string{
		{"stand", "-year", "1999"},
		{"stand", "-class", "0"},
		{"stand", "-class", "-4"},
	} {
		code, _, stderr := run(args...)
		if code != ExitError {
			t.Fatalf("%v: code = %d, want %d", args, code, ExitError)
		}
		if stderr == "" {
			t.Fatalf("%v: stderr is empty, want an explanation", args)
		}
	}
}

func TestSurvivalReportsEveryCohort(t *testing.T) {
	code, stdout, stderr := run("survival")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	wants(t, stdout, "assessed in 2024", "cohort", "plot", "species", "planted",
		"live", "dead", "missing", "unaccounted", "survival", "replant",
		"C1", "C5", "cohort(s) below the threshold")
}

func TestSurvivalFindsNothingBelowALowThreshold(t *testing.T) {
	code, stdout, stderr := run("survival", "-threshold", "0.1")
	if code != ExitEmpty {
		t.Fatalf("code = %d, want %d, stderr = %q", code, ExitEmpty, stderr)
	}
	wants(t, stdout, "no cohort is below the threshold")
}

func TestSurvivalRejectsBadFlags(t *testing.T) {
	for _, args := range [][]string{
		{"survival", "-threshold", "-0.5"},
		{"survival", "-threshold", "2"},
		{"survival", "-year", "1999"},
	} {
		code, _, stderr := run(args...)
		if code != ExitError {
			t.Fatalf("%v: code = %d, want %d", args, code, ExitError)
		}
		if stderr == "" {
			t.Fatalf("%v: stderr is empty, want an explanation", args)
		}
	}
}

func TestCarbon(t *testing.T) {
	code, stdout, stderr := run("carbon")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	wants(t, stdout, "measured in 2024", "measured stems", "aboveground kg",
		"belowground kg", "total dry kg", "carbon kg", "carbon dioxide kg",
		"outside the fitted range", "carbon kg per hectare", "species", "pinus", "quercus")
}

func TestDiversity(t *testing.T) {
	code, stdout, stderr := run("diversity")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	wants(t, stdout, "living stems", "species", "4", "shannon index",
		"effective species", "simpson index", "evenness", "dominant species", "pinus",
		"monoculture at 0.8", "no", "share")
}

func TestDiversityOfAMonoculture(t *testing.T) {
	code, stdout, stderr := run("diversity", "-dataset", "monoculture")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	wants(t, stdout, "species", "1", "shannon index", "0", "evenness", "1",
		"monoculture at 0.8", "yes")
}

func TestDiversityRejectsABadThreshold(t *testing.T) {
	code, _, stderr := run("diversity", "-monoculture", "0")
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	if stderr == "" {
		t.Fatalf("stderr is empty, want an explanation")
	}
}

func TestSample(t *testing.T) {
	code, stdout, stderr := run("sample")
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	wants(t, stdout, "live stems per hectare", "plots", "4", "mean", "lowest plot",
		"highest plot", "standard deviation", "standard error", "interval low",
		"interval high", "relative error", "stratum", "weight", "valley", "ridge",
		"stratified:", "hectares:")
}

// twoYearFiles writes a small two year inventory with its planting records and returns the
// three paths. Every position of the earlier year is measured again in the later one.
func twoYearFiles(t *testing.T) (string, string, string) {
	t.Helper()
	directory := t.TempDir()
	lines := []string{
		"# id\tplot\tcohort\tspecies\tplanted\tmeasured\tdiameter\theight\tstatus",
		"G-001\tP1\tG1\tpinus\t2015\t2019\t6\t5\tlive",
		"G-002\tP1\tG1\tpinus\t2015\t2019\t8\t6\tlive",
		"G-003\tP1\tG1\tpinus\t2015\t2019\t5\t4\tlive",
		"G-004\tP1\tG1\tpinus\t2015\t2019\t0\t0\tdead",
		"H-001\tP2\tH1\tquercus\t2015\t2019\t7\t6\tlive",
		"H-002\tP2\tH1\tquercus\t2015\t2019\t9\t7\tlive",
		"H-003\tP2\tH1\tquercus\t2015\t2019\t0\t0\tmissing",
		"G-001\tP1\tG1\tpinus\t2015\t2024\t10\t8\tlive",
		"G-002\tP1\tG1\tpinus\t2015\t2024\t13\t10\tlive",
		"G-003\tP1\tG1\tpinus\t2015\t2024\t8\t7\tlive",
		"G-004\tP1\tG1\tpinus\t2015\t2024\t0\t0\tdead",
		"H-001\tP2\tH1\tquercus\t2015\t2024\t11\t9\tlive",
		"H-002\tP2\tH1\tquercus\t2015\t2024\t14\t11\tlive",
		"H-003\tP2\tH1\tquercus\t2015\t2024\t0\t0\tmissing",
	}
	stems := filepath.Join(directory, "stems.tsv")
	if err := os.WriteFile(stems, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	plots := filepath.Join(directory, "plots.tsv")
	if err := os.WriteFile(plots, []byte("P1\t400\tvalley\nP2\t400\tridge\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	plantings := filepath.Join(directory, "plantings.tsv")
	if err := os.WriteFile(plantings, []byte("G1\tP1\tpinus\t2015\t5\nH1\tP2\tquercus\t2015\t4\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return stems, plots, plantings
}

func TestReportCoversEveryPackage(t *testing.T) {
	stems, plots, plantings := twoYearFiles(t)
	code, stdout, stderr := run("report", "-stems", stems, "-plots", plots, "-plantings", plantings)
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	wants(t, stdout, "inventory", "stand", "survival", "growth", "allometry",
		"diversity", "sampling", "package", "check", "value")
}

func TestReadingFromFiles(t *testing.T) {
	directory := t.TempDir()
	stems := filepath.Join(directory, "stems.tsv")
	plots := filepath.Join(directory, "plots.tsv")
	plantings := filepath.Join(directory, "plantings.tsv")
	if err := os.WriteFile(stems, []byte(strings.Join([]string{
		"# id\tplot\tcohort\tspecies\tplanted\tmeasured\tdiameter\theight\tstatus",
		"T1\tQ1\tD1\tpinus\t2015\t2024\t11.5\t9.2\tlive",
		"T2\tQ1\tD1\tpinus\t2015\t2024\t13.5\t9.8\tlive",
		"T3\tQ1\tD1\tpinus\t2015\t2024\t0\t0\tdead",
	}, "\n")), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(plots, []byte("Q1\t400\tflat\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(plantings, []byte("D1\tQ1\tpinus\t2015\t4\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	code, stdout, stderr := run("validate", "-stems", stems, "-plots", plots, "-plantings", plantings)
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	wants(t, stdout, "stem records", "3", "planting records", "1", "validation", "passed")

	code, stdout, stderr = run("stand", "-stems", stems, "-plots", plots)
	if code != ExitOK {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
	// Two living stems in four hundred square metres is fifty per hectare.
	wants(t, stdout, "live stems", "2", "live stems per hectare", "50")
}

func TestReadingFromFilesRejectsBadInput(t *testing.T) {
	directory := t.TempDir()
	stems := filepath.Join(directory, "stems.tsv")
	if err := os.WriteFile(stems, []byte("T1\tQ1\tD1\tpinus\t2015\t2024\t11.5\t9.2\tlive\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	code, _, stderr := run("validate", "-stems", stems)
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	wants(t, stderr, "-stems and -plots")

	missing := filepath.Join(directory, "absent.tsv")
	code, _, stderr = run("validate", "-stems", missing, "-plots", missing)
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	wants(t, stderr, "open")

	broken := filepath.Join(directory, "broken.tsv")
	if err := os.WriteFile(broken, []byte("T1\tQ1\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	plots := filepath.Join(directory, "plots.tsv")
	if err := os.WriteFile(plots, []byte("Q1\t400\tflat\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	code, _, stderr = run("validate", "-stems", broken, "-plots", plots)
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	wants(t, stderr, "broken.tsv")
}

func TestValidateReportsABadRecord(t *testing.T) {
	directory := t.TempDir()
	stems := filepath.Join(directory, "stems.tsv")
	// A record measured before it was planted.
	if err := os.WriteFile(stems, []byte("T1\tQ1\tD1\tpinus\t2020\t2015\t11.5\t9.2\tlive\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	plots := filepath.Join(directory, "plots.tsv")
	if err := os.WriteFile(plots, []byte("Q1\t400\tflat\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	code, _, stderr := run("validate", "-stems", stems, "-plots", plots)
	if code != ExitError {
		t.Fatalf("code = %d, want %d", code, ExitError)
	}
	wants(t, stderr, "before it was planted")
}
