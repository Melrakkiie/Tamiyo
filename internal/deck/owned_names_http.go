package deck

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"Melrakkiie/Tamiyo/internal/apierr"
	"Melrakkiie/Tamiyo/internal/auth"
)

// ownedCardsRequest takes one page of Scryfall search results at most.
type ownedCardsRequest struct {
	Names []string `json:"names" binding:"required,min=1,max=175"`
}

type ownedCardResponse struct {
	Name   string `json:"name"`
	CardID *int   `json:"card_id"`
}

func (h *Handler) findOwnedCards(ctx *gin.Context) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
		return
	}
	deckID, valid := ParseID(ctx.Param("id"))
	if !valid {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	var req ownedCardsRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "names must list 1 to 175 card names"})
		return
	}

	owned, err := h.service.FindOwnedNames(ctx.Request.Context(), userID, deckID, req.Names)
	if err != nil {
		apierr.Respond(ctx, err, apierr.Mapping{Err: ErrNotFound, Status: http.StatusNotFound, Message: "deck not found"})
		return
	}

	cards := make([]ownedCardResponse, 0, len(owned))
	for _, o := range owned {
		cards = append(cards, ownedCardResponse(o))
	}
	ctx.JSON(http.StatusOK, gin.H{"cards": cards})
}
