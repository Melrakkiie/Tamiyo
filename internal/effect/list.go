package effect

import (
	_ "embed"
	"encoding/json"
)

// effects.json is the reviewed list (ADR 0016). Its not_about_play_draft key is
// not read yet: it is kept for the raw tag fallback.
//
//go:embed effects.json
var reviewedJSON []byte

type Listed struct {
	Name string
	Main bool
}

// ReviewedList is the embedded list, keyed by Tagger's tag id.
func ReviewedList() map[string]Listed {
	var file struct {
		Effects []struct {
			ID       string `json:"id"`
			NameFR   string `json:"name_fr"`
			Priority string `json:"priority"`
		} `json:"effects"`
	}
	if err := json.Unmarshal(reviewedJSON, &file); err != nil {
		panic("effect list: " + err.Error()) // embedded at build time, covered by TestEmbeddedList
	}
	list := make(map[string]Listed, len(file.Effects))
	for _, e := range file.Effects {
		list[e.ID] = Listed{Name: e.NameFR, Main: e.Priority == "main"}
	}
	return list
}
