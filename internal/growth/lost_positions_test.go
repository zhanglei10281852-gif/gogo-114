package growth

import "testing"

// TestPairsKeepsLostPositionsOutOfThePairs checks the invariant every increment rests on: a
// pair holds both halves. A position that the later inventory does not hold at all has no
// increment of any size, so it is listed by identifier and never paired with a missing half.
func TestPairsKeepsLostPositionsOutOfThePairs(t *testing.T) {
	before, after := paired()
	// The later inventory has no record of S3 at all, which is what a removal looks like.
	match, err := Pairs(before, after[:2])
	if err != nil {
		t.Fatalf("Pairs: %v", err)
	}
	if match.Matched() != 2 {
		t.Fatalf("Matched = %d, want the two positions measured twice", match.Matched())
	}
	if len(match.Lost) != 1 || match.Lost[0] != "S3" {
		t.Fatalf("Lost = %v, want the one position the later inventory does not hold", match.Lost)
	}
	if len(match.Added) != 0 {
		t.Fatalf("Added = %v, want nothing", match.Added)
	}
	for _, pair := range match.Pairs {
		if pair.Before == nil || pair.After == nil {
			t.Fatalf("pair %s came back with a missing half", pair.ID)
		}
	}

	summary, err := Summarise(match)
	if err != nil {
		t.Fatalf("Summarise: %v", err)
	}
	if summary.Matched != 2 || summary.Growing != 2 {
		t.Fatalf("Summarise = %+v, want two matched and two growing positions", summary)
	}
	// S1 grew 4 cm and S2 grew 5 cm over the five years.
	close(t, summary.MeanDiameterIncrementCm, 4.5, 1e-12, "the mean diameter increment")

	if _, _, err := Fastest(match); err != nil {
		t.Fatalf("Fastest: %v", err)
	}
	if _, err := BySpecies(match); err != nil {
		t.Fatalf("BySpecies: %v", err)
	}
}
