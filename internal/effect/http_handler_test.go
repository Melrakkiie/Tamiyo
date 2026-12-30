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
	effects []Effect
	err     error
}

func (f fakeForCard) ForCard(context.Context, string) ([]Effect, error) { return f.effects, f.err }

func TestHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const id = "/effects/2445e58b-87ed-4ab2-8209-a5e1f566fba7"

	for name, tc := range map[string]struct {
		service fakeForCard
		path    string
		status  int
		body    string
	}{
		"effects": {fakeForCard{effects: []Effect{
			{Name: "Double les jetons", Slug: "token-doubler", Broader: &Broader{Name: "Synergie jetons", Slug: "synergy-token"}},
			{Name: "Remplace", Slug: "replacement"},
		}}, id,
			http.StatusOK, `{"effects":[{"name":"Double les jetons","slug":"token-doubler","broader":{"name":"Synergie jetons","slug":"synergy-token"}},{"name":"Remplace","slug":"replacement","broader":null}]}`},
		"none":       {fakeForCard{effects: []Effect{}}, id, http.StatusOK, `{"effects":[]}`},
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
