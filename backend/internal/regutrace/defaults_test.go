package regutrace

import "testing"

// The ReguTrace default promoter window is TSS -500/+100 (PlantRegMap style)
// for the 500+100 default relations table and the dashboard job defaults.
func TestDefaultPromoterWindow(t *testing.T) {
	if DefaultPromoterUpstream != 500 || DefaultPromoterDownstream != 100 {
		t.Fatalf("default window constants = %d/%d", DefaultPromoterUpstream, DefaultPromoterDownstream)
	}
	p := defaultParams()
	if p.PromoterLen != 500 || p.Downstream != 100 {
		t.Fatalf("defaultParams window = %d/%d, want 500/100", p.PromoterLen, p.Downstream)
	}
	// An omitted promoter_len is filled with the new default; downstream is
	// left untouched because explicit 0 is a valid advanced override (the API
	// decoder fills 100 only when the field is omitted).
	got, err := normalizeParams(Params{})
	if err != nil {
		t.Fatal(err)
	}
	if got.PromoterLen != 500 || got.Downstream != 0 {
		t.Fatalf("normalize empty window = %d/%d", got.PromoterLen, got.Downstream)
	}
	got, err = normalizeParams(Params{PromoterLen: 1000, Downstream: 0})
	if err != nil {
		t.Fatal(err)
	}
	if got.PromoterLen != 1000 || got.Downstream != 0 {
		t.Fatalf("explicit 1000/0 override lost: %d/%d", got.PromoterLen, got.Downstream)
	}
	got, err = normalizeParams(Params{PromoterLen: 500, Downstream: 100})
	if err != nil {
		t.Fatal(err)
	}
	if got.PromoterLen != 500 || got.Downstream != 100 {
		t.Fatalf("explicit 500/100 override lost: %d/%d", got.PromoterLen, got.Downstream)
	}
}
