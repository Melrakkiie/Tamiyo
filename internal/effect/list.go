package effect

import (
	_ "embed"
	"encoding/json"
)

// effects.json is the reviewed list (ADR 0016): the effects, and the tags that
// never come out, being about something else than play or disabled.
//
//go:embed effects.json
var reviewedJSON []byte

type Listed struct {
	Name string
	Main bool
}

type Exclusion struct {
	// Descendants also leaves out every descendant, the ones Tagger adds later too.
	Descendants bool
}

// List is the reviewed list, keyed by Tagger's tag id.
type List struct {
	Effects map[string]Listed
	// Excluded holds the tags that never come out, listed effects included.
	Excluded map[string]Exclusion
}

func ReviewedList() List {
	var file struct {
		Effects []struct {
			ID       string `json:"id"`
			NameFR   string `json:"name_fr"`
			Priority string `json:"priority"`
		} `json:"effects"`
		ExcludedTags []struct {
			ID          string `json:"id"`
			Descendants bool   `json:"descendants"`
		} `json:"excluded_tags"`
	}
	if err := json.Unmarshal(reviewedJSON, &file); err != nil {
		panic("effect list: " + err.Error()) // embedded at build time, covered by TestEmbeddedList
	}
	list := List{
		Effects:  make(map[string]Listed, len(file.Effects)),
		Excluded: make(map[string]Exclusion, len(file.ExcludedTags)),
	}
	for _, e := range file.Effects {
		list.Effects[e.ID] = Listed{Name: e.NameFR, Main: e.Priority == "main"}
	}
	for _, t := range file.ExcludedTags {
		list.Excluded[t.ID] = Exclusion{Descendants: t.Descendants}
	}
	return list
}
