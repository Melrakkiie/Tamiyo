package effect

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeTags answers with the closure of a card: its tags and their ancestors.
type fakeTags struct {
	cards  map[string][]Tag
	loaded bool
}

func (f fakeTags) CardTags(_ context.Context, oracleID string) ([]Tag, error) {
	return f.cards[oracleID], nil
}

func (f fakeTags) Loaded(context.Context) (bool, error) { return f.loaded, nil }

var testList = List{
	Effects: map[string]Listed{
		"tokens":   {Name: "Synergie jetons", Main: true},
		"doubler":  {Name: "Double les jetons", Main: true},
		"counters": {Name: "Double les marqueurs", Main: true},
		"replace":  {Name: "Remplace", Main: false},
	},
	// true also leaves out the descendants
	Excluded: map[string]bool{"cycle": true, "errata": false, "counters-off": false},
}

func cardOf(t *testing.T, list List, tags ...Tag) Card {
	t.Helper()
	service := NewService(fakeTags{loaded: true, cards: map[string][]Tag{"card": tags}}, list)
	card, err := service.ForCard(context.Background(), "card")
	require.NoError(t, err)
	return card
}

func effectsOf(t *testing.T, list List, tags ...Tag) []Effect {
	t.Helper()
	return cardOf(t, list, tags...).Effects
}

func TestService_ExcludedTagsNeverComeOutRaw(t *testing.T) {
	effects := effectsOf(t, testList,
		Tag{ID: "errata", Slug: "type-errata", Direct: true},
		Tag{ID: "new-cycle", Slug: "cycle-of-next-set", Direct: true, ParentIDs: []string{"cycle"}},
		Tag{ID: "under-errata", Slug: "kept", Direct: true, ParentIDs: []string{"errata"}},
	)

	assert.Equal(t, []string{"kept"}, slugs(effects))
}

func TestService_AListedEffectCanBeExcluded(t *testing.T) {
	list := List{Effects: testList.Effects, Excluded: map[string]bool{"tokens": false}}
	effects := effectsOf(t, list,
		Tag{ID: "tokens", Slug: "synergy-token", Direct: true},
		Tag{ID: "doubler", Slug: "token-doubler", Direct: true, ParentIDs: []string{"tokens"}},
	)

	assert.Equal(t, []Effect{{Name: "Double les jetons", Slug: "token-doubler"}}, effects)

	assert.Empty(t, effectsOf(t, list, Tag{ID: "tokens", Slug: "synergy-token", Direct: true}))
}

func TestService_ACardWithOnlyExcludedTagsHasNoEffect(t *testing.T) {
	card := cardOf(t, testList, Tag{ID: "errata", Slug: "type-errata", Direct: true})

	assert.Equal(t, Card{Effects: []Effect{}}, card)
}

func TestService_NoListedEffectGivesTheCardsOwnTags(t *testing.T) {
	card := cardOf(t, testList,
		Tag{ID: "a", Slug: "ornithopter-like", Label: "ornithopter like", Direct: true, CardCount: 7, ParentIDs: []string{"p"}},
		Tag{ID: "p", Slug: "parent", Label: "parent", CardCount: 1},
	)

	assert.Equal(t, Card{Raw: true, Effects: []Effect{{Name: "ornithopter like", Slug: "ornithopter-like"}}}, card)
}

func TestService_RawTagsFewestCardsFirstThenSlugFiveAtMost(t *testing.T) {
	var tags []Tag
	for slug, count := range map[string]int{"f": 9, "b": 2, "a": 2, "e": 5, "d": 4, "c": 3} {
		tags = append(tags, Tag{ID: slug, Slug: slug, CardCount: count, Direct: true})
	}

	assert.Equal(t, []string{"a", "b", "c", "d", "e"}, slugs(effectsOf(t, testList, tags...)))
}

func TestService_ListedEffectsAreNotRaw(t *testing.T) {
	card := cardOf(t, testList,
		Tag{ID: "doubler", Slug: "token-doubler", Direct: true},
		Tag{ID: "a", Slug: "a", Direct: true},
	)

	assert.False(t, card.Raw)
	assert.Equal(t, []string{"token-doubler"}, slugs(card.Effects))
}

func TestService_AnAncestorOfAnotherEffectIsHidden(t *testing.T) {
	effects := effectsOf(t, testList,
		Tag{ID: "doubler", Slug: "token-doubler", CardCount: 40, ParentIDs: []string{"unlisted"}},
		Tag{ID: "unlisted", Slug: "doubling", CardCount: 60, ParentIDs: []string{"tokens"}},
		Tag{ID: "tokens", Slug: "synergy-token", CardCount: 900},
	)

	assert.Equal(t, []string{"token-doubler"}, slugs(effects))
}

func TestService_MainComesBeforeSecondaryThenFewestCards(t *testing.T) {
	effects := effectsOf(t, testList,
		Tag{ID: "replace", Slug: "replacement", CardCount: 2},
		Tag{ID: "tokens", Slug: "synergy-token", CardCount: 900},
		Tag{ID: "counters", Slug: "counter-doubler", CardCount: 30},
		Tag{ID: "doubler", Slug: "token-doubler", CardCount: 30},
	)

	assert.Equal(t, []string{"counter-doubler", "token-doubler", "synergy-token", "replacement"}, slugs(effects))
}

func TestService_AtMostFiveEffectsNoneDroppedForBeingRare(t *testing.T) {
	list := map[string]Listed{}
	var tags []Tag
	for i, id := range []string{"a", "b", "c", "d", "e", "f"} {
		list[id] = Listed{Name: id, Main: true}
		tags = append(tags, Tag{ID: id, Slug: id, CardCount: 1 + i*100})
	}

	assert.Equal(t, []string{"a", "b", "c", "d", "e"}, slugs(effectsOf(t, List{Effects: list}, tags...)))
}

func TestService_ACycleDoesNotHang(t *testing.T) {
	effects := effectsOf(t, testList,
		Tag{ID: "doubler", Slug: "token-doubler", ParentIDs: []string{"a"}},
		Tag{ID: "a", Slug: "a", ParentIDs: []string{"b"}},
		Tag{ID: "b", Slug: "b", ParentIDs: []string{"a"}},
	)

	assert.Equal(t, []string{"token-doubler"}, slugs(effects))
}

func TestService_TagsThatAreEachOthersParentAreBothKept(t *testing.T) {
	effects := effectsOf(t, testList,
		Tag{ID: "doubler", Slug: "token-doubler", CardCount: 1, ParentIDs: []string{"counters"}},
		Tag{ID: "counters", Slug: "counter-doubler", CardCount: 2, ParentIDs: []string{"doubler"}},
	)

	assert.Equal(t, []Effect{
		{Name: "Double les jetons", Slug: "token-doubler"},
		{Name: "Double les marqueurs", Slug: "counter-doubler"},
	}, effects)
}

func TestService_BroaderIsTheListedAncestorWithFewestCards(t *testing.T) {
	effects := effectsOf(t, testList,
		Tag{ID: "doubler", Slug: "token-doubler", CardCount: 40, ParentIDs: []string{"tokens", "unlisted"}},
		Tag{ID: "tokens", Slug: "synergy-token", CardCount: 900},
		Tag{ID: "unlisted", Slug: "doubling", CardCount: 60, ParentIDs: []string{"counters"}},
		Tag{ID: "counters", Slug: "counter-doubler", CardCount: 100},
	)

	assert.Equal(t, []Effect{
		{Name: "Double les jetons", Slug: "token-doubler", Broader: &Broader{Name: "Double les marqueurs", Slug: "counter-doubler"}},
	}, effects)
}

func TestService_NoListedAncestorNoBroader(t *testing.T) {
	effects := effectsOf(t, testList,
		Tag{ID: "doubler", Slug: "token-doubler", ParentIDs: []string{"unlisted"}},
		Tag{ID: "unlisted", Slug: "doubling"},
	)

	assert.Equal(t, []Effect{{Name: "Double les jetons", Slug: "token-doubler"}}, effects)
}

func TestService_UnknownCardHasNoEffect(t *testing.T) {
	card, err := NewService(fakeTags{loaded: true}, testList).ForCard(context.Background(), "unknown")

	require.NoError(t, err)
	assert.Equal(t, Card{Effects: []Effect{}}, card)
}

func TestService_NothingLoadedYetIsAnError(t *testing.T) {
	_, err := NewService(fakeTags{}, testList).ForCard(context.Background(), "card")

	assert.ErrorIs(t, err, ErrNotLoaded)
}

func TestEmbeddedList(t *testing.T) {
	list := ReviewedList()

	assert.Len(t, list.Effects, 600)
	assert.Equal(t, Listed{Name: "Double les jetons", Main: true}, list.Effects["555bae1d-4eeb-4310-9ed5-cf66378f264f"])
	// a printed cycle and its whole family, and one card name tag
	assert.True(t, list.Excluded["1adda1a4-e23d-4212-a4da-58303a20e00c"])
	assert.Contains(t, list.Excluded, "001b5d5f-2ce6-4377-9f51-a8dfd91835ae")
}

func slugs(effects []Effect) []string {
	var out []string
	for _, e := range effects {
		out = append(out, e.Slug)
	}
	return out
}
