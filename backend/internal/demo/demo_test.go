package demo

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBundledDemoLoads(t *testing.T) {
	expr, err := Expr()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(expr), "ID\t01A\t") {
		t.Fatalf("unexpected expression header")
	}
	trait, err := Trait()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(trait), "sample\trosette area v2 (14 DAS)") {
		t.Fatalf("unexpected trait header")
	}
	meta, err := Meta()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(meta["sample_info"]), "Brassica napus") {
		t.Fatalf("unexpected sample_info")
	}
}

func TestApplyDefaultsKeepsOtherFilterParams(t *testing.T) {
	draft := map[string]json.RawMessage{
		"filter":  json.RawMessage(`{"data_type":"count","normalize_method":"vst","n_keep":8000}`),
		"network": json.RawMessage(`{"power":6}`),
	}
	if err := ApplyDefaults(draft); err != nil {
		t.Fatal(err)
	}
	var filter map[string]any
	if err := json.Unmarshal(draft["filter"], &filter); err != nil {
		t.Fatal(err)
	}
	if filter["data_type"] != "normalized_count" || filter["normalize_method"] != "raw" {
		t.Fatalf("filter defaults not applied: %v", filter)
	}
	if filter["n_keep"] != float64(8000) {
		t.Fatalf("other filter params lost: %v", filter)
	}
	if string(draft["network"]) != `{"power":6}` {
		t.Fatalf("other steps changed")
	}
}

func TestApplyDefaultsNullFilterDoesNotPanic(t *testing.T) {
	draft := map[string]json.RawMessage{"filter": json.RawMessage(`null`)}
	if err := ApplyDefaults(draft); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(draft["filter"]), `"data_type":"normalized_count"`) {
		t.Fatalf("null filter not replaced: %s", draft["filter"])
	}
}

func TestApplyDefaultsWithoutExistingFilter(t *testing.T) {
	draft := map[string]json.RawMessage{}
	if err := ApplyDefaults(draft); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(draft["filter"]), `"normalize_method":"raw"`) {
		t.Fatalf("filter not created: %s", draft["filter"])
	}
}
