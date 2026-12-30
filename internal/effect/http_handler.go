package effect

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"

	"Melrakkiie/Tamiyo/internal/apierr"
)

var oracleIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type cardEffects interface {
	ForCard(ctx context.Context, oracleID string) (Card, error)
}

type Handler struct {
	service cardEffects
}

func NewHandler(service cardEffects) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(router gin.IRoutes) {
	router.GET("/effects/:oracle_id", h.get)
}

type effectResponse struct {
	Name    string           `json:"name"`
	Slug    string           `json:"slug"`
	Broader *broaderResponse `json:"broader"`
}

type broaderResponse struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type response struct {
	Raw     bool             `json:"raw"`
	Effects []effectResponse `json:"effects"`
}

func (h *Handler) get(ctx *gin.Context) {
	oracleID := strings.ToLower(ctx.Param("oracle_id"))
	if !oracleIDPattern.MatchString(oracleID) {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid oracle id"})
		return
	}
	card, err := h.service.ForCard(ctx.Request.Context(), oracleID)
	if err != nil {
		apierr.Respond(ctx, err, apierr.Mapping{Err: ErrNotLoaded, Status: http.StatusServiceUnavailable})
		return
	}
	body := response{Raw: card.Raw, Effects: make([]effectResponse, len(card.Effects))}
	for i, e := range card.Effects {
		body.Effects[i] = effectResponse{Name: e.Name, Slug: e.Slug, Broader: (*broaderResponse)(e.Broader)}
	}
	ctx.JSON(http.StatusOK, body)
}
