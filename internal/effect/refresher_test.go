package effect

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"Melrakkiie/Tamiyo/internal/scryfall"
)

type fakeStore struct {
	tags     []Tag
	taggings []Tagging
	replaced int
}

func (f *fakeStore) Replace(_ context.Context, tags []Tag, taggings []Tagging) error {
	f.tags, f.taggings = tags, taggings
	f.replaced++
	return nil
}

type fakeSource struct {
	tags     []scryfall.OracleTag
	failures int
	calls    chan struct{}
}

func (f *fakeSource) OracleTags(context.Context) ([]scryfall.OracleTag, error) {
	if f.calls != nil {
		f.calls <- struct{}{}
	}
	if f.failures > 0 {
		f.failures--
		return nil, errors.New("down")
	}
	return f.tags, nil
}

var hierarchy = []scryfall.OracleTag{
	{ID: "root", Slug: "root", Label: "root", OracleIDs: []string{"card-1"}},
	{ID: "left", Slug: "left", Label: "left", ParentIDs: []string{"root"}, OracleIDs: []string{"card-1", "card-2"}},
	{ID: "right", Slug: "right", Label: "right", ParentIDs: []string{"root"}},
	{ID: "leaf", Slug: "leaf", Label: "leaf", ParentIDs: []string{"left", "right"}, OracleIDs: []string{"card-2", "card-3"}},
}

func TestRefresher_StoresTagsWithTheCardsOfTheirDescendants(t *testing.T) {
	store := &fakeStore{}

	require.NoError(t, NewRefresher(store, &fakeSource{tags: hierarchy}, zap.NewNop()).Refresh(context.Background()))

	counts := map[string]int{}
	for _, tag := range store.tags {
		counts[tag.ID] = tag.CardCount
	}
	assert.Equal(t, map[string]int{"root": 3, "left": 3, "right": 2, "leaf": 2}, counts)
	assert.Equal(t, []string{"left", "right"}, store.tags[3].ParentIDs)
	assert.ElementsMatch(t, []Tagging{
		{OracleID: "card-1", TagID: "root"},
		{OracleID: "card-1", TagID: "left"},
		{OracleID: "card-2", TagID: "left"},
		{OracleID: "card-2", TagID: "leaf"},
		{OracleID: "card-3", TagID: "leaf"},
	}, store.taggings)
}

func TestRefresher_KeepsThePreviousDataOnAFailedOrEmptyFile(t *testing.T) {
	for name, source := range map[string]*fakeSource{
		"failed":      {failures: 1},
		"empty":       {},
		"no taggings": {tags: []scryfall.OracleTag{{ID: "root", Slug: "root"}}},
	} {
		t.Run(name, func(t *testing.T) {
			store := &fakeStore{}

			err := NewRefresher(store, source, zap.NewNop()).Refresh(context.Background())

			require.Error(t, err)
			assert.Zero(t, store.replaced)
		})
	}
}

func TestRefresher_RunRetriesSoonAfterAFailureAndStopsWithItsContext(t *testing.T) {
	source := &fakeSource{tags: hierarchy, failures: 1, calls: make(chan struct{}, 2)}
	refresher := NewRefresher(&fakeStore{}, source, zap.NewNop())
	refresher.refreshInterval, refresher.retryInterval = time.Hour, time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		refresher.Run(ctx)
		close(done)
	}()

	for range 2 {
		select {
		case <-source.calls:
		case <-time.After(2 * time.Second):
			t.Fatal("no retry")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("did not stop")
	}
}
