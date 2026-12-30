//go:build integration

package effect

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"Melrakkiie/Tamiyo/internal/testdb"
)

var testDB *sqlx.DB

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m, &testDB))
}

const (
	rootID = "00000000-0000-0000-0000-000000000001"
	leftID = "00000000-0000-0000-0000-000000000002"
	leafID = "00000000-0000-0000-0000-000000000003"
	sideID = "00000000-0000-0000-0000-000000000004"
	cardID = "00000000-0000-0000-0000-0000000000c1"
)

func TestPostgresRepository_ReplaceAndReadCardTags(t *testing.T) {
	repo := NewPostgresRepository(testDB)
	ctx := context.Background()

	loaded, err := repo.Loaded(ctx)
	require.NoError(t, err)
	assert.False(t, loaded)

	// leaf has two parents, root and left form a cycle, one parent is missing
	// from the file and one tagging is listed twice.
	require.NoError(t, repo.Replace(ctx, []Tag{
		{ID: rootID, Slug: "root", Label: "Root", ParentIDs: []string{leftID}, CardCount: 3},
		{ID: leftID, Slug: "left", Label: "Left", ParentIDs: []string{rootID}, CardCount: 2},
		{ID: sideID, Slug: "side", Label: "Side", ParentIDs: []string{cardID}},
		{ID: leafID, Slug: "leaf", Label: "Leaf", ParentIDs: []string{leftID, sideID}, CardCount: 1},
	}, []Tagging{{OracleID: cardID, TagID: leafID}, {OracleID: cardID, TagID: leafID}}))

	loaded, err = repo.Loaded(ctx)
	require.NoError(t, err)
	assert.True(t, loaded)

	tags, err := repo.CardTags(ctx, cardID)
	require.NoError(t, err)
	assert.ElementsMatch(t, []Tag{
		{ID: rootID, Slug: "root", Label: "Root", ParentIDs: []string{leftID}, CardCount: 3},
		{ID: leftID, Slug: "left", Label: "Left", ParentIDs: []string{rootID}, CardCount: 2},
		{ID: sideID, Slug: "side", Label: "Side", ParentIDs: []string{cardID}},
		{ID: leafID, Slug: "leaf", Label: "Leaf", ParentIDs: []string{leftID, sideID}, CardCount: 1, Direct: true},
	}, sortedParents(tags))

	require.Error(t, repo.Replace(ctx, []Tag{{ID: rootID, Slug: "new"}, {ID: rootID, Slug: "new"}}, nil))
	tags, err = repo.CardTags(ctx, cardID)
	require.NoError(t, err)
	assert.Len(t, tags, 4, "a failed replacement keeps the previous data")

	require.NoError(t, repo.Replace(ctx, []Tag{{ID: rootID, Slug: "renamed", Label: "Root"}}, []Tagging{{OracleID: cardID, TagID: rootID}}))
	tags, err = repo.CardTags(ctx, cardID)
	require.NoError(t, err)
	assert.Equal(t, []Tag{{ID: rootID, Slug: "renamed", Label: "Root", ParentIDs: []string{}, Direct: true}}, tags)

	tags, err = repo.CardTags(ctx, rootID)
	require.NoError(t, err)
	assert.Empty(t, tags)
}

func sortedParents(tags []Tag) []Tag {
	for _, tag := range tags {
		slices.Sort(tag.ParentIDs)
	}
	return tags
}
