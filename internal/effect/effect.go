// Package effect says what a card does in play, from Scryfall Tagger's tags
// narrowed to a reviewed list (ADR 0016).
package effect

import (
	"cmp"
	"context"
	"errors"
	"slices"
)

const maxEffects = 5

var ErrNotLoaded = errors.New("effects are not available yet")

type Tag struct {
	ID        string
	Slug      string
	Label     string
	ParentIDs []string
	// CardCount counts the cards of the tag and of its descendants.
	CardCount int
	// Direct tells the card has the tag itself, not only through a descendant.
	Direct bool
}

// Card is what a card does: listed effects, or its raw Tagger tags when it has
// no listed effect.
type Card struct {
	Raw     bool
	Effects []Effect
}

type Effect struct {
	Name string
	Slug string
	// Broader is the effect this one can widen to, nil when there is none.
	Broader *Broader
}

type Broader struct {
	Name string
	Slug string
}

type tagReader interface {
	// CardTags returns the card's tags and every ancestor of theirs.
	CardTags(ctx context.Context, oracleID string) ([]Tag, error)
	// Loaded tells whether the tags have ever been stored.
	Loaded(ctx context.Context) (bool, error)
}

type Service struct {
	tags tagReader
	list map[string]Listed
}

func NewService(tags tagReader, list map[string]Listed) *Service {
	return &Service{tags: tags, list: list}
}

// ForCard returns at most five effects, the most telling first.
func (s *Service) ForCard(ctx context.Context, oracleID string) (Card, error) {
	tags, err := s.tags.CardTags(ctx, oracleID)
	if err != nil {
		return Card{}, err
	}
	if len(tags) == 0 {
		loaded, err := s.tags.Loaded(ctx)
		if err != nil {
			return Card{}, err
		}
		if !loaded {
			return Card{}, ErrNotLoaded
		}
	}

	parents := make(map[string][]string, len(tags))
	for _, t := range tags {
		parents[t.ID] = t.ParentIDs
	}
	candidates := map[string]Tag{}
	hidden := map[string]bool{}
	for _, t := range tags {
		if _, listed := s.list[t.ID]; listed {
			candidates[t.ID] = t
			for id := range ancestors(t.ID, parents) {
				hidden[id] = true
			}
		}
	}

	if len(candidates) == 0 {
		return rawTags(tags), nil
	}

	var kept []Tag
	for _, t := range candidates {
		if !hidden[t.ID] {
			kept = append(kept, t)
		}
	}
	slices.SortFunc(kept, func(a, b Tag) int {
		if am, bm := s.list[a.ID].Main, s.list[b.ID].Main; am != bm {
			if am {
				return -1
			}
			return 1
		}
		return fewestCards(a, b)
	})

	effects := make([]Effect, 0, maxEffects)
	for _, t := range kept[:min(len(kept), maxEffects)] {
		effect := Effect{Name: s.list[t.ID].Name, Slug: t.Slug}
		var wider []Tag
		for id := range ancestors(t.ID, parents) {
			if a, ok := candidates[id]; ok {
				wider = append(wider, a)
			}
		}
		if len(wider) > 0 {
			b := slices.MinFunc(wider, fewestCards)
			effect.Broader = &Broader{Name: s.list[b.ID].Name, Slug: b.Slug}
		}
		effects = append(effects, effect)
	}
	return Card{Effects: effects}, nil
}

// rawTags keeps the card's own tags, the rarest first, so that a card with no
// listed effect still has something to search for.
func rawTags(tags []Tag) Card {
	var own []Tag
	for _, t := range tags {
		if t.Direct {
			own = append(own, t)
		}
	}
	slices.SortFunc(own, fewestCards)

	effects := make([]Effect, 0, maxEffects)
	for _, t := range own[:min(len(own), maxEffects)] {
		effects = append(effects, Effect{Name: t.Label, Slug: t.Slug})
	}
	return Card{Raw: len(effects) > 0, Effects: effects}
}

func fewestCards(a, b Tag) int {
	return cmp.Or(cmp.Compare(a.CardCount, b.CardCount), cmp.Compare(a.Slug, b.Slug))
}

// ancestors walks every parent once, so a cycle in Tagger's data ends. A tag
// is never its own ancestor.
func ancestors(id string, parents map[string][]string) map[string]bool {
	seen := map[string]bool{id: true}
	queue := []string{id}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		for _, p := range parents[next] {
			if !seen[p] {
				seen[p] = true
				queue = append(queue, p)
			}
		}
	}
	delete(seen, id)
	return seen
}
