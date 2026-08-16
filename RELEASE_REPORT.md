# Canopy release report

This report records what was checked for this release. Every result below was produced by
running the command shown, on `linux/amd64` for the container checks and on the development
host for the Go toolchain checks.

## Size

Effective lines are counted after removing blank lines and lines that are only comments.

| part                              | effective lines |
| --------------------------------- | --------------- |
| production Go (`cmd`, `internal`) | 2585            |
| tests (`*_test.go`)               | 2034            |

Per file:

| file                              | production | tests |
| --------------------------------- | ---------- | ----- |
| `cmd/canopy/main.go`              | 8          | –     |
| `internal/allometry/allometry.go` | 181        | 255   |
| `internal/cli/cli.go`             | 803        | 340   |
| `internal/cli/datasets.go`        | 250        | –     |
| `internal/diversity/diversity.go` | 89         | 188   |
| `internal/growth/growth.go`       | 181        | 241   |
| `internal/inventory/inventory.go` | 318        | 312   |
| `internal/report/report.go`       | 137        | 111   |
| `internal/sampling/sampling.go`   | 193        | 235   |
| `internal/stand/stand.go`         | 245        | 203   |
| `internal/survival/survival.go`   | 180        | 149   |

## Toolchain checks

| check                    | result                                                   |
| ------------------------ | -------------------------------------------------------- |
| `gofmt -l internal cmd`  | no output                                                |
| `go vet ./...`           | no findings                                              |
| `go test ./... -count=1` | ok for all nine packages, `cmd/canopy` has no test files |

What the packages cover:

- `inventory`: status parsing with its rejection; the stem helpers for age, liveness and
  whether a record carries a usable diameter; record validation over the empty identifier,
  plot, cohort and species, an impossible planting year, a measurement before planting, a
  bad status, negative and implausible diameters and heights, a dead record carrying
  measurements and a live record with no height; plot validation including an area larger
  than a hectare; inventory validation over an empty plot list, an empty record list, a
  repeated plot, a dangling plot reference and the same position recorded twice in one year;
  clone independence; plot lookup; the measurement years and the selection by year and by
  plot; `Filter` over predicates that keep some, none and all of the records; `Live`; the
  distinct species and cohorts; the counts by status and by species; and both table
  parsers with their comment handling,
  separator detection, field count and number rejections.
- `stand`: basal area at 0, 10 and 100 cm and the quadratic ratio between two diameters; the
  arithmetic and quadratic mean diameters including the proof that the second exceeds the
  first for unequal stems and that both are 0 with nothing measured; the total basal area;
  top height for the tallest quarter, half and all of a plot with four rejections; the plot
  metrics for records, live, measured, area, basal area, mean diameter, top height and mean
  annual height growth; two rejections in `Of`; `All` over two plots in order with its
  rejection; the area weighted summary with its live count, area, per hectare density and
  basal area; and the diameter classes with their boundaries, counts, basal area sum and
  three rejections.
- `survival`: planting validation over the empty cohort, plot and species, a year too early
  and too late, and a zero and a negative planted count; the planting parser with its comment
  handling, separator detection and six rejections; five rejections in `ByCohort`; the refusal
  of a cohort with more records than planted stems; the overall summary with its planted, live, dead, missing and
  unaccounted totals, its rate, its count below the threshold and its worst cohort; and the
  rendered description.
- `growth`: the pair arithmetic for the period, the diameter and height increments, the
  annual increment with its rejection of a zero length period, and survival of a position;
  matching with every position present, with an added position, and five rejections; the
  summary over the matched set for its counts, its mean increments, its periodic and mean
  annual increments; the counting of deaths and of a diameter that came out smaller; two
  rejections in `Summarise`; the per species summaries; and the fastest position with its
  rejection.
- `allometry`: the registry being well formed, self naming and ordered; equation validation
  over eleven impossible coefficient sets; lookup of a fitted species, with and without
  surrounding spaces and capitals; mass following the power law and the root, total and carbon
  masses following from it; the refusal of a zero and a negative diameter on all four mass
  functions; the fitted range including its ends and excluding what lies outside; the carbon
  dioxide conversion; the summary over a mixed set for its measured and skipped counts and its
  aboveground, dry, carbon and carbon dioxide totals; the extrapolation count; a summary of
  nothing coming back empty rather than failing; the per species split adding up to the whole;
  and the rendered description.
- `diversity`: an even mixture, a skewed one and a single species stand; the shares coming
  back largest first; dead records not counting; the monoculture threshold with its
  rejections; the per plot profiles; and the rendered description.
- `sampling`: the mean of four plots against its spread, standard error and Student interval;
  identical plots giving no spread; one plot carrying no interval; a wider spread widening
  the interval and more plots narrowing it; the scaling to a whole area; the stratified
  estimate weighted by area and not by plot count; five rejections in `Stratified`; the
  stratified case with one plot per stratum and therefore no interval; the design size with its
  six rejections; and the rendered description.
- `report`: table rendering, right alignment and trailing padding, short rows, rune counting
  for multi byte headers, the fixed digit float and scientific formats, the boolean, integer
  and integer list formats, and the bar cell.
- `cli`: the usage screen with no arguments, `help` in three spellings, `version` in three
  spellings, an unknown command, per command help, an unknown flag, `validate` on the trial
  dataset and on all three datasets, an unknown dataset, `equations`, `stand` for the latest
  and the earlier year with three flag rejections, `survival` over every cohort, the empty
  answer below a low threshold and three flag rejections, `carbon`, `diversity` on a mixture
  and on a monoculture with a rejection, `sample`, `report` over a two year file dataset, the
  file input path for `validate` and `stand`, three rejections of the file flags, and a
  record measured before it was planted.

## Container checks

| check                                                                                                                                            | result                                                                                                 |
| ------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------ |
| `docker build --platform linux/amd64 -t canopy:verify .`                                                                                         | succeeded; the builder stage ran `go vet ./...` and `go test ./...` with `GOPROXY=off` and both passed |
| `docker run --rm --network none canopy:verify version`                                                                                           | version line plus the study tool notice, exit 0                                                        |
| `docker run --rm --network none canopy:verify report`                                                                                            | the same fourteen rows as the host run, ending at relative error 0.35211                               |
| `docker run --rm --network none canopy:verify validate -stems /examples/stems.tsv -plots /examples/plots.tsv -plantings /examples/plantings.tsv` | 183 records, 4 plots, 0.16 ha, validation passed                                                       |
| `docker run --rm --network none canopy:verify growth -stems /examples/stems.tsv -plots /examples/plots.tsv`                                      | 83 matched, 5 lost, 12 added, periodic annual increment 0.657267 cm                                    |
| `docker run --rm --network none canopy:verify carbon -stems /examples/unlisted-species.tsv -plots /examples/plots.tsv`                           | refused the unfitted species and named the four fitted ones, exit 1                                    |
| `docker run --rm --network none canopy:verify survival -threshold 0.1`                                                                           | the cohort table, then no cohort below the threshold, exit 2                                           |

The final image is `scratch` and contains only the binary and `examples/`. The example tables
in the image are the `trial` dataset written out, plus one table naming a species with no
equation and one two year table in which nothing is lost between the inventories.

## Command smoke tests

The exit code column is the observed code.

| command                                                                                          | observed result                                                                                            | exit |
| ------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------- | ---- |
| `version`                                                                                        | version line plus the study tool notice                                                                    | 0    |
| `help`                                                                                           | nine commands, the exit codes, the three datasets, the four fitted species                                 | 0    |
| `validate`                                                                                       | 183 records, 4 plots, 2019 and 2024, 141 live, 27 dead, 15 missing, 0.16 ha, passed                        | 0    |
| `validate -dataset block`                                                                        | passed                                                                                                     | 0    |
| `validate -dataset monoculture`                                                                  | passed                                                                                                     | 0    |
| `stand`                                                                                          | P1 475 and P4 525 stems per hectare, 70 live over 0.16 ha for 437.5 per hectare, basal 1.99832 per hectare | 0    |
| `stand -year 2019`                                                                               | 71 live for 443.75 per hectare, basal 0.815713 per hectare, two diameter classes                           | 0    |
| `stand -dataset monoculture`                                                                     | three plots, 43 live for 477.778 per hectare, basal 2.97601 per hectare                                    | 0    |
| `survival`                                                                                       | five cohorts, 70 of 100 planted alive, all five below the default threshold of 0.85                        | 0    |
| `survival -threshold 0.1`                                                                        | the same table, no cohort below the threshold                                                              | 2    |
| `growth`                                                                                         | 88 earlier and 95 later records, 83 matched, 5 lost, 12 added, 0.657267 cm a year, fastest C1-010 at 0.92  | 0    |
| `growth -dataset block`                                                                          | 154 matched, 11 lost, 0 added, 0.678903 cm a year, fastest N1-016 at 0.954                                 | 0    |
| `carbon`                                                                                         | 70 measured stems, 25 without a diameter, none extrapolated, 507.7 kg C, 11.6348 t CO2 per hectare         | 0    |
| `diversity`                                                                                      | four species, shannon 1.27874, effective 3.5921, evenness 0.922415, pinus at 0.442857, not a monoculture   | 0    |
| `diversity -dataset monoculture`                                                                 | one species, shannon 0, evenness 1, dominant share 1, monoculture yes                                      | 0    |
| `sample`                                                                                         | mean 437.5 from 4 plots, interval 283.452 to 591.548, relative error 0.35211, 19 plots needed for 0.1      | 0    |
| `sample -dataset block`                                                                          | mean 376.667 from 6 plots, stratified 393.3 with a 5.0% relative error, 62933.3 stems over 160 ha          | 0    |
| `equations`                                                                                      | four species with their coefficients and their mass at 10 cm, and the invented data notice                 | 0    |
| `report`                                                                                         | fourteen rows over seven packages                                                                          | 0    |
| `report -dataset block`                                                                          | 319 records, 376.667 per hectare, 6 cohorts below the threshold, shannon 1.29348                           | 0    |
| `report -dataset monoculture`                                                                    | 104 records, 477.778 per hectare, shannon 0, evenness 1                                                    | 0    |
| `validate -stems examples/stems.tsv -plots examples/plots.tsv -plantings examples/plantings.tsv` | the same 183 records as the built in trial dataset                                                         | 0    |
| `growth -stems examples/paired-stems.tsv -plots examples/plots.tsv`                              | 4 matched, 0 lost, 0 added, 0.7 cm a year                                                                  | 0    |
| `stand -h`                                                                                       | the flag list on standard output                                                                           | 0    |
| `stand -nope`                                                                                    | `flag provided but not defined: -nope` and the flag list                                                   | 1    |
| `mulch`                                                                                          | `unknown command "mulch"` and the usage screen                                                             | 1    |
| `validate -dataset orchard`                                                                      | the unknown dataset and the three built in names                                                           | 1    |
| `stand -year 1999`                                                                               | no records for 1999, and the years that do exist                                                           | 1    |
| `stand -class 0`                                                                                 | the plot and summary tables, then the refusal of a zero class width                                        | 1    |
| `survival -threshold 2`                                                                          | a threshold has to lie between 0 and 1                                                                     | 1    |
| `diversity -monoculture 0`                                                                       | a monoculture threshold has to lie between 0 and 1                                                         | 1    |
| `growth -from 2024 -to 2019`                                                                     | 2019 is not later than 2024                                                                                | 1    |
| `validate -stems examples/stems.tsv`                                                             | reading from files needs both `-stems` and `-plots`                                                        | 1    |
| `validate -stems missing.tsv -plots examples/plots.tsv`                                          | the open failure named the file                                                                            | 1    |
| `carbon -stems examples/unlisted-species.tsv -plots examples/plots.tsv`                          | no equation for `populus`, and the four species that are fitted                                            | 1    |

## Known limitations

- The allometric equations are invented. Their coefficients, fitted ranges, root to shoot
  ratios and carbon fractions were chosen to be readable and to differ between species, and
  they fit no published dataset. Every biomass and carbon figure this tool prints is a
  demonstration of the arithmetic, not an estimate of anything real. The same holds for the
  three built in datasets and for `examples/`.
- A stratified interval can come out negative when a stratum holds two plots. `sample`
  reports the `ridge` stratum of the `trial` dataset as 412.5 stems per hectare with an
  interval of -1016.92 to 1841.92, because two plots give one degree of freedom and a
  Student factor of 12.706. The number is arithmetically right and practically useless; it is
  printed rather than clamped so that the reader sees what two plots buy.
- The per plot per hectare figures and the summary row answer different questions. The
  summary divides the total live count by the total measured area, so it is area weighted; a
  mean of the per plot densities would not be, unless every plot is the same size. In the
  `trial` dataset every plot is 400 m2 and the two agree at 437.5; in a design with unequal
  plots they would not, and the summary row is the one to quote.
- `sample` treats the measured plots as a simple random sample of the stratum. A plantation
  trial rarely is one, and no finite population correction is applied, so the intervals are
  wider than a full design would give and rest on an independence assumption the data cannot
  support.
- `stand -class 0` prints the plot table and the summary before it reports the bad class
  width, because the class width is only used for the last block. The exit code is 1 and the
  partial output should be discarded.
- Survival is counted against the planting record, so a cohort whose planting record is
  missing cannot be assessed at all: `survival` refuses a dataset with no planting records
  rather than counting records in the plot as the denominator.
- Growth is reported only for positions measured in both years. A position removed between
  the inventories is listed as lost and contributes nothing, so the mean increment describes
  the survivors and says nothing about what was taken out. `growth` prints the lost and added
  counts next to the increments for exactly this reason.
- The mean annual increment divides the later diameter by the age at that measurement, which
  assumes the planting year is right. Nothing here can check a planting year against anything
  else.
- Everything is float64 and every plot area is recorded in square metres. A plot larger than
  a hectare is rejected as a recording mistake rather than accepted.
- Performance is not a concern at this size. Filtering is linear and repeated per plot and per
  year, so the work is quadratic in the number of plots; the largest dataset here is 319
  records over six plots.

## Provenance

Canopy was written from scratch for this repository. There is no upstream project and no
upstream fix commit behind any part of it, so any process that requires a real upstream
repair as evidence does not apply here and is left for human review.
