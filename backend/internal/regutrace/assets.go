package regutrace

import _ "embed"

// JASPAR 2024 CORE non-redundant PFM collection for plants. ReguTrace is scoped
// to plant genomes; other taxa are not bundled.
//
//go:embed assets/JASPAR2024_CORE_plants_non-redundant_pfms_jaspar.txt
var jasparPlants []byte

// BuiltinLibrary is one bundled JASPAR taxon collection.
type BuiltinLibrary struct {
	Key   string
	Name  string
	Data  []byte
	Count int
}

// DefaultMotifLibrary is used when no library key is supplied by an older
// client.
const DefaultMotifLibrary = "plants"

// BuiltinLibraries lists the bundled motif libraries. Plants only.
var BuiltinLibraries = []*BuiltinLibrary{
	{Key: "plants", Name: "JASPAR 2024 CORE plants (non-redundant)", Data: jasparPlants},
}

func builtinLibrary(key string) (*BuiltinLibrary, bool) {
	for _, lib := range BuiltinLibraries {
		if lib.Key == key {
			return lib, true
		}
	}
	return nil, false
}
