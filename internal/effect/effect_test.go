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

var testList = map[string]Listed{
	"tokens":   {Name: "Synergie jetons", Main: true},
	"doubler":  {Name: "Double les jetons", Main: true},
	"counters": {Name: "Double les marqueurs", Main: true},
	"replace":  {Name: "Remplace", Main: false},
}

func effectsOf(t *testing.T, list map[string]Listed, tags ...Tag) []Effect {
	t.Helper()
	service := NewService(fakeTags{loaded: true, cards: map[string][]Tag{"card": tags}}, list)
	effects, err := service.ForCard(context.Background(), "card")
	require.NoError(t, err)
	return effects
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

	assert.Equal(t, []string{"a", "b", "c", "d", "e"}, slugs(effectsOf(t, list, tags...)))
}

func TestService_ACycleDoesNotHang(t *testing.T) {
	effects := effectsOf(t, testList,
		Tag{ID: "doubler", Slug: "token-doubler", ParentIDs: []string{"a"}},
		Tag{ID: "a", Slug: "a", ParentIDs: []string{"b"}},
		Tag{ID: "b", Slug: "b", ParentIDs: []string{"a"}},
	)

	assert.Equal(t, []string{"token-doubler"}, slugs(effects))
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
	effects, err := NewService(fakeTags{loaded: true}, testList).ForCard(context.Background(), "unknown")

	require.NoError(t, err)
	assert.Equal(t, []Effect{}, effects)
}

func TestService_NothingLoadedYetIsAnError(t *testing.T) {
	_, err := NewService(fakeTags{}, testList).ForCard(context.Background(), "card")

	assert.ErrorIs(t, err, ErrNotLoaded)
}

func TestEmbeddedList(t *testing.T) {
	list := ReviewedList()

	assert.Len(t, list, 600)
	assert.Equal(t, Listed{Name: "Double les jetons", Main: true}, list["555bae1d-4eeb-4310-9ed5-cf66378f264f"])
}

func slugs(effects []Effect) []string {
	var out []string
	for _, e := range effects {
		out = append(out, e.Slug)
	}
	return out
}
