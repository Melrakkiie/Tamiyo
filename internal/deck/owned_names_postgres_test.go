//go:build integration

package deck

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (f contentFixture) ownedNames(t *testing.T, names ...string) []OwnedName {
	t.Helper()
	owned, err := f.service.FindOwnedNames(context.Background(), f.userID, contentDeckID, names)
	require.NoError(t, err)
	return owned
}

func TestFindOwnedNames_ReturnsOwnedNamesOnlyWhateverThePrinting(t *testing.T) {
	f := newContentFixture(t)
	boltCopy := f.collectionCopy(t, collectionCopy{printing: bolt, foil: true})
	splitCopy := f.collectionCopy(t, collectionCopy{printing: fireIceUK})

	owned := f.ownedNames(t, "lightning  BOLT", "Island", "Fire / Ice")

	assert.Equal(t, []OwnedName{
		{Name: "lightning  BOLT", CardID: &boltCopy},
		{Name: "Fire / Ice", CardID: &splitCopy},
	}, owned)
}

func TestFindOwnedNames_PrefersACopyInNoDeckToOneInAnotherDeck(t *testing.T) {
	f := newContentFixture(t)
	elsewhere := f.collectionCopy(t, collectionCopy{printing: bolt})
	f.putInDeck(t, elsewhere, otherDeckID)
	free := f.collectionCopy(t, collectionCopy{printing: bolt, foil: true})
	borrowed := f.collectionCopy(t, collectionCopy{printing: island})
	f.putInDeck(t, borrowed, otherDeckID)

	owned := f.ownedNames(t, bolt.name, island.name)

	assert.Equal(t, []OwnedName{{Name: bolt.name, CardID: &free}, {Name: island.name, CardID: &borrowed}}, owned)
}

func TestFindOwnedNames_GivesNoCopyWhenEveryCopyIsAlreadyInTheDeck(t *testing.T) {
	f := newContentFixture(t)
	mainCopy := f.collectionCopy(t, collectionCopy{printing: bolt})
	f.putInDeck(t, mainCopy, contentDeckID)
	considered := f.collectionCopy(t, collectionCopy{printing: bolt})
	f.putInDeck(t, considered, otherDeckID)
	_, err := f.db.Exec(`INSERT INTO tamiyo.card_deck (card_id, deck_id, board) VALUES ($1, $2, 'considering')`, considered, contentDeckID)
	require.NoError(t, err)

	assert.Equal(t, []OwnedName{{Name: bolt.name}}, f.ownedNames(t, bolt.name))
}

func TestFindOwnedNames_AnswersEachNameOfTheSameCopyOnItsOwn(t *testing.T) {
	f := newContentFixture(t)
	splitCopy := f.collectionCopy(t, collectionCopy{printing: fireIceUK})

	assert.Equal(t, []OwnedName{
		{Name: "Fire", CardID: &splitCopy},
		{Name: "Fire // Ice", CardID: &splitCopy},
	}, f.ownedNames(t, "Fire", "Fire // Ice"))
}

func TestFindOwnedNames_LeavesOutCopiesLockedAgainstTheDeck(t *testing.T) {
	f := newContentFixture(t)
	f.collectionCopy(t, collectionCopy{printing: bolt, storageID: f.storage(t, "Trades", true, otherDeckID)})
	allowed := f.collectionCopy(t, collectionCopy{printing: island, storageID: f.storage(t, "Cube", true, contentDeckID)})

	assert.Equal(t, []OwnedName{{Name: island.name, CardID: &allowed}}, f.ownedNames(t, bolt.name, island.name))
}

func TestFindOwnedNames_IgnoresAnotherUsersCards(t *testing.T) {
	f := newContentFixture(t)
	other := contentFixture{db: f.db, repo: f.repo, service: f.service, userID: seedUser(t, f.db, "bob@example.com")}
	other.collectionCopy(t, collectionCopy{printing: bolt})

	assert.Empty(t, f.ownedNames(t, bolt.name))

	_, err := f.service.FindOwnedNames(context.Background(), other.userID, contentDeckID, []string{bolt.name})
	assert.ErrorIs(t, err, ErrNotFound)
}
