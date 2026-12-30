package effect

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

type fakeForCard struct {
	card Card
	err  error
}

func (f fakeForCard) ForCard(context.Context, string) (Card, error) { return f.card, f.err }

func TestHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const id = "/effects/2445e58b-87ed-4ab2-8209-a5e1f566fba7"

	for name, tc := range map[string]struct {
		service fakeForCard
		path    string
		status  int
		body    string
	}{
		"effects": {fakeForCard{card: Card{Effects: []Effect{
			{Name: "Double les jetons", Slug: "token-doubler", Broader: &Broader{Name: "Synergie jetons", Slug: "synergy-token"}},
			{Name: "Remplace", Slug: "replacement"},
		}}}, id,
			http.StatusOK, `{"raw":false,"effects":[{"name":"Double les jetons","slug":"token-doubler","broader":{"name":"Synergie jetons","slug":"synergy-token"}},{"name":"Remplace","slug":"replacement","broader":null}]}`},
		"raw": {fakeForCard{card: Card{Raw: true, Effects: []Effect{{Name: "a b", Slug: "a-b"}}}}, id,
			http.StatusOK, `{"raw":true,"effects":[{"name":"a b","slug":"a-b","broader":null}]}`},
		"none":       {fakeForCard{card: Card{Effects: []Effect{}}}, id, http.StatusOK, `{"raw":false,"effects":[]}`},
		"not loaded": {fakeForCard{err: ErrNotLoaded}, id, http.StatusServiceUnavailable, `{"error":"effects are not available yet"}`},
		"bad id":     {fakeForCard{}, "/effects/nope", http.StatusBadRequest, `{"error":"invalid oracle id"}`},
		"failure":    {fakeForCard{err: errors.New("db")}, id, http.StatusInternalServerError, `{"error":"internal server error"}`},
	} {
		t.Run(name, func(t *testing.T) {
			router := gin.New()
			NewHandler(tc.service).RegisterRoutes(router)
			recorder := httptest.NewRecorder()

			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, tc.path, nil))

			assert.Equal(t, tc.status, recorder.Code)
			assert.JSONEq(t, tc.body, recorder.Body.String())
		})
	}
}
