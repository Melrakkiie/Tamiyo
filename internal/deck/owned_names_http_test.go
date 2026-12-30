package deck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func (f *fakeService) FindOwnedNames(ctx context.Context, userID string, deckID string, names []string) ([]OwnedName, error) {
	f.lastUserID = userID
	return f.ownedNames, f.ownedNamesErr
}

func postOwnedCards(service deckService, deckID, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/deck/"+deckID+"/owned-cards", strings.NewReader(body))
	w := httptest.NewRecorder()
	setupRouter(service).ServeHTTP(w, req)
	return w
}

func TestHandler_FindOwnedCards_ReturnsEachOwnedNameWithItsCopy(t *testing.T) {
	cardID := 12
	service := &fakeService{ownedNames: []OwnedName{{Name: "Sol Ring", CardID: &cardID}, {Name: "Opt"}}}

	w := postOwnedCards(service, "00000000-0000-0000-0000-000000000001", `{"names":["Sol Ring","Opt"]}`)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, testUserID, service.lastUserID)
	assert.JSONEq(t, `{"cards":[{"name":"Sol Ring","card_id":12},{"name":"Opt","card_id":null}]}`, w.Body.String())
}

func TestHandler_FindOwnedCards_RejectsBadRequestsAndUnknownDecks(t *testing.T) {
	deckID := "00000000-0000-0000-0000-000000000001"
	tooMany := `{"names":[` + strings.Repeat(`"Opt",`, 175) + `"Opt"]}`
	cases := []struct {
		name, deckID, body string
		err                error
		status             int
	}{
		{"bad deck id", "nope", `{"names":["Opt"]}`, nil, http.StatusBadRequest},
		{"no body", deckID, ``, nil, http.StatusBadRequest},
		{"empty list", deckID, `{"names":[]}`, nil, http.StatusBadRequest},
		{"too many names", deckID, tooMany, nil, http.StatusBadRequest},
		{"unknown or someone else's deck", deckID, `{"names":["Opt"]}`, ErrNotFound, http.StatusNotFound},
	}
	for _, c := range cases {
		w := postOwnedCards(&fakeService{ownedNamesErr: c.err}, c.deckID, c.body)
		assert.Equal(t, c.status, w.Code, c.name)
	}
}
