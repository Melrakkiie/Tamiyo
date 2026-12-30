package deck

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"Melrakkiie/Tamiyo/internal/apierr"
	"Melrakkiie/Tamiyo/internal/auth"
)

const (
	defaultPage  = 1
	defaultLimit = 25
	maxLimit     = 100
)

type deckResponse struct {
	ID                   string  `json:"id"`
	Name                 string  `json:"name"`
	Format               string  `json:"format"`
	CommanderID          *int    `json:"commander_id"`
	CommanderPendingID   *int    `json:"commander_pending_id"`
	PartnerID            *int    `json:"partner_id"`
	PartnerPendingID     *int    `json:"partner_pending_id"`
	BackgroundScryfallID *string `json:"background_scryfall_id"`
	BackgroundFace       string  `json:"background_face"`
	CommanderScryfallID  *string `json:"commander_scryfall_id"`
	PartnerScryfallID    *string `json:"partner_scryfall_id"`
	ColorIdentity        *string `json:"color_identity"`
	Visibility           string  `json:"visibility"`
	Bracket              *int    `json:"bracket"`
	CardCount            int     `json:"card_count"`
	PendingCount         int     `json:"pending_count"`
	LikesCount           int     `json:"likes_count"`
	FolderID             *int    `json:"folder_id"`
	Favorite             bool    `json:"favorite"`
	Added                string  `json:"added"`
	Updated              string  `json:"updated"`
}

func toResponse(d Deck) deckResponse {
	return deckResponse{
		ID:                   d.ID,
		Name:                 d.Name,
		Format:               d.Format,
		CommanderID:          d.CommanderID,
		CommanderPendingID:   d.CommanderPendingID,
		PartnerID:            d.PartnerID,
		PartnerPendingID:     d.PartnerPendingID,
		BackgroundScryfallID: d.BackgroundScryfallID,
		BackgroundFace:       d.BackgroundFace,
		CommanderScryfallID:  d.CommanderScryfallID,
		PartnerScryfallID:    d.PartnerScryfallID,
		ColorIdentity:        d.ColorIdentity,
		Visibility:           d.Visibility,
		Bracket:              d.Bracket,
		CardCount:            d.CardCount,
		PendingCount:         d.PendingCount,
		LikesCount:           d.LikesCount,
		FolderID:             d.FolderID,
		Favorite:             d.Favorite,
		Added:                d.Added.Format("2006-01-02 15:04:05"),
		Updated:              d.Updated.Format("2006-01-02 15:04:05"),
	}
}

type paginatedDecksResponse struct {
	Data       []deckResponse `json:"data"`
	Page       int            `json:"page"`
	Limit      int            `json:"limit"`
	Total      int            `json:"total"`
	TotalPages int            `json:"total_pages"`
}

type createDeckRequest struct {
	Name                 string  `json:"name" binding:"required"`
	Format               string  `json:"format" binding:"required"`
	CommanderID          *int    `json:"commander_id" binding:"omitempty,gt=0"`
	BackgroundScryfallID *string `json:"background_scryfall_id" binding:"omitempty,uuid"`
	Visibility           string  `json:"visibility" binding:"omitempty,oneof=public unlisted private"`
	Bracket              *int    `json:"bracket" binding:"omitempty,min=1,max=5"`
	FolderID             *int    `json:"folder_id" binding:"omitempty,gt=0"`
}

func (r createDeckRequest) toDomain() Deck {
	visibility := r.Visibility
	if visibility == "" {
		visibility = VisibilityUnlisted
	}
	return Deck{
		Name:                 r.Name,
		Format:               r.Format,
		CommanderID:          r.CommanderID,
		BackgroundScryfallID: r.BackgroundScryfallID,
		Visibility:           visibility,
		Bracket:              r.Bracket,
		FolderID:             r.FolderID,
	}
}

type updateDeckRequest struct {
	Name                 *string `json:"name" binding:"omitempty"`
	Format               *string `json:"format" binding:"omitempty"`
	CommanderID          *int    `json:"commander_id" binding:"omitempty,gt=0"`
	CommanderPendingID   *int    `json:"commander_pending_id" binding:"omitempty,gt=0"`
	ClearCommanderID     bool    `json:"clear_commander_id"`
	PartnerID            *int    `json:"partner_id" binding:"omitempty,gt=0"`
	PartnerPendingID     *int    `json:"partner_pending_id" binding:"omitempty,gt=0"`
	ClearPartnerID       bool    `json:"clear_partner_id"`
	BackgroundScryfallID *string `json:"background_scryfall_id" binding:"omitempty,uuid"`
	BackgroundFace       *string `json:"background_face" binding:"omitempty,oneof=front back"`
	ClearBackground      bool    `json:"clear_background_scryfall_id"`
	Visibility           *string `json:"visibility" binding:"omitempty,oneof=public unlisted private"`
	Bracket              *int    `json:"bracket" binding:"omitempty,min=1,max=5"`
	ClearBracket         bool    `json:"clear_bracket"`
}

func (r updateDeckRequest) applyTo(d Deck) Deck {
	if r.Name != nil {
		d.Name = *r.Name
	}
	if r.Format != nil {
		d.Format = *r.Format
	}
	if r.ClearPartnerID {
		d.setSlot(SlotPartner, nil, nil)
	} else if r.PartnerID != nil {
		d.setSlot(SlotPartner, r.PartnerID, nil)
	} else if r.PartnerPendingID != nil {
		d.setSlot(SlotPartner, nil, r.PartnerPendingID)
	}
	if r.ClearCommanderID {
		d.clearSlot(SlotCommander)
	} else if r.CommanderID != nil {
		d.setSlot(SlotCommander, r.CommanderID, nil)
	} else if r.CommanderPendingID != nil {
		d.setSlot(SlotCommander, nil, r.CommanderPendingID)
	}
	if r.ClearBackground {
		d.BackgroundScryfallID = nil
		d.BackgroundFace = FaceFront
	} else if r.BackgroundScryfallID != nil {
		d.BackgroundScryfallID = r.BackgroundScryfallID
		d.BackgroundFace = FaceFront
		if r.BackgroundFace != nil {
			d.BackgroundFace = *r.BackgroundFace
		}
	}
	if r.Visibility != nil {
		d.Visibility = *r.Visibility
	}
	if r.ClearBracket {
		d.Bracket = nil
	} else if r.Bracket != nil {
		d.Bracket = r.Bracket
	}
	return d
}

func (r updateDeckRequest) pendingIDs() []int {
	var ids []int
	if r.CommanderPendingID != nil && !r.ClearCommanderID && r.CommanderID == nil {
		ids = append(ids, *r.CommanderPendingID)
	}
	if r.PartnerPendingID != nil && !r.ClearPartnerID && r.PartnerID == nil {
		ids = append(ids, *r.PartnerPendingID)
	}
	return ids
}

type deckCardResponse struct {
	ID              int      `json:"id"`
	Name            string   `json:"name"`
	ScryfallID      string   `json:"scryfall_id"`
	SetCode         string   `json:"set_code"`
	CollectorNumber string   `json:"collector_number"`
	Foil            bool     `json:"foil"`
	Proxy           bool     `json:"proxy"`
	StorageID       *int     `json:"storage_id"`
	ManaValue       float64  `json:"mana_value"`
	Colors          *string  `json:"colors"`
	CardType        *string  `json:"card_type"`
	ColorIdentity   *string  `json:"color_identity"`
	Board           string   `json:"board"`
	Price           *float64 `json:"price"`
	GameChanger     bool     `json:"game_changer"`
	Added           string   `json:"added"`
	Updated         string   `json:"updated"`
}

func toDeckCardResponse(dc DeckCard) deckCardResponse {
	return deckCardResponse{
		ID:              dc.ID,
		Name:            dc.Name,
		ScryfallID:      dc.ScryfallID,
		SetCode:         dc.SetCode,
		CollectorNumber: dc.CollectorNumber,
		Foil:            dc.Foil,
		Proxy:           dc.Proxy,
		StorageID:       dc.StorageID,
		ManaValue:       dc.ManaValue,
		Colors:          dc.Colors,
		CardType:        dc.CardType,
		ColorIdentity:   dc.ColorIdentity,
		Board:           dc.Board,
		Price:           dc.Price,
		GameChanger:     dc.GameChanger,
		Added:           dc.Added.Format("2006-01-02 15:04:05"),
		Updated:         dc.Updated.Format("2006-01-02 15:04:05"),
	}
}

type deckService interface {
	folderService

	GetAllDecks(ctx context.Context, userID string, filter Filter) ([]Deck, int, error)
	GetDeck(ctx context.Context, userID string, id string) (Deck, error)
	CreateDeck(ctx context.Context, userID string, d Deck) (Deck, error)
	UpdateDeck(ctx context.Context, userID string, id string, req updateDeckRequest) (Deck, error)
	DeleteDeck(ctx context.Context, userID string, id string) error

	GetDeckCards(ctx context.Context, userID string, deckID string, sortField string, sortDesc bool) ([]DeckCard, error)
	PutCardInDeck(ctx context.Context, userID string, deckID string, cardID int, board string) error
	RemoveCardFromDeck(ctx context.Context, userID string, deckID string, cardID int) error

	GetPendingCards(ctx context.Context, userID string, deckID string) ([]PendingCard, error)
	AddPendingCard(ctx context.Context, userID string, deckID string, p PendingCard) (PendingCard, error)
	RemovePendingCard(ctx context.Context, userID string, deckID string, id int) error
	UpdatePendingCard(ctx context.Context, userID string, deckID string, id int, quantity *int, board *string) (PendingCard, error)
	CommitPendingCards(ctx context.Context, userID string, deckID string, req PendingCommit) (PendingCommitSummary, error)
	switchService

	FindOwnedNames(ctx context.Context, userID string, deckID string, names []string) ([]OwnedName, error)

	GetCardTags(ctx context.Context, userID string, deckID string) (DeckTags, error)
	SetCardTags(ctx context.Context, userID string, deckID string, cardName string, tags []string) (TaggedCard, error)
	CreateTag(ctx context.Context, userID string, deckID string, tag string) (string, error)
	RenameTag(ctx context.Context, userID string, deckID string, from string, to string) error
	DeleteTag(ctx context.Context, userID string, deckID string, tag string) error

	GetView(ctx context.Context, userID string, deckID string) (View, error)
	SetView(ctx context.Context, userID string, deckID string, v View) (View, error)
}

type Handler struct {
	service deckService
}

func NewHandler(service deckService) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(router gin.IRoutes) {
	router.GET("/deck", h.getDecks)
	router.GET("/users/:id/decks", h.getUserPublicDecks)
	router.GET("/deck/:id", h.getDeck)
	router.POST("/deck", h.createDeck)
	router.PATCH("/deck/:id", h.updateDeck)
	router.DELETE("/deck/:id", h.deleteDeck)

	router.GET("/deck/:id/cards", h.getDeckCards)
	router.PUT("/deck/:id/cards/:card_id", h.putCardInDeck)
	router.DELETE("/deck/:id/cards/:card_id", h.removeCardFromDeck)
	router.POST("/deck/:id/owned-cards", h.findOwnedCards)

	router.GET("/deck/:id/pending", h.getPendingCards)
	router.POST("/deck/:id/pending", h.addPendingCard)
	router.PATCH("/deck/:id/pending/:pending_id", h.updatePendingCard)
	router.DELETE("/deck/:id/pending/:pending_id", h.removePendingCard)
	router.POST("/deck/:id/pending/commit", h.commitPendingCards)

	h.registerSwitchRoutes(router)
	h.registerTagRoutes(router)
	h.registerViewRoutes(router)
	h.registerFolderRoutes(router)
}

func (h *Handler) getDecks(ctx *gin.Context) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
		return
	}

	filter, ok := parseDeckListQuery(ctx)
	if !ok {
		return
	}
	filter.Format = ctx.Query("format")

	h.respondWithDecks(ctx, userID, filter)
}

func (h *Handler) getUserPublicDecks(ctx *gin.Context) {
	ownerID := strings.ToLower(ctx.Param("id"))
	if !userIDPattern.MatchString(ownerID) {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}

	filter, ok := parseDeckListQuery(ctx)
	if !ok {
		return
	}
	filter.Visibility = VisibilityPublic
	filter.ViewerID, _ = auth.UserIDFromContext(ctx)

	h.respondWithDecks(ctx, ownerID, filter)
}

var userIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func parseDeckListQuery(ctx *gin.Context) (Filter, bool) {
	page := defaultPage
	if raw := ctx.Query("page"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "page must be a positive integer"})
			return Filter{}, false
		}
		page = parsed
	}

	limit := defaultLimit
	if raw := ctx.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxLimit {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("limit must be an integer between 1 and %d", maxLimit)})
			return Filter{}, false
		}
		limit = parsed
	}

	sortField := "updated"
	sortDesc := true
	if raw := ctx.Query("sort"); raw != "" {
		field := raw
		desc := false
		if strings.HasPrefix(raw, "-") {
			desc = true
			field = raw[1:]
		}
		switch field {
		case "name", "added", "updated":
			sortField = field
			sortDesc = desc
		default:
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "sort must be one of: name, -name, added, -added, updated, -updated"})
			return Filter{}, false
		}
	}

	return Filter{SortField: sortField, SortDesc: sortDesc, Page: page, Limit: limit}, true
}

func (h *Handler) respondWithDecks(ctx *gin.Context, userID string, filter Filter) {
	decks, total, err := h.service.GetAllDecks(ctx.Request.Context(), userID, filter)
	if err != nil {
		apierr.Respond(ctx, err)
		return
	}

	response := make([]deckResponse, 0, len(decks))
	for _, d := range decks {
		response = append(response, toResponse(d))
	}

	totalPages := 0
	if total > 0 {
		totalPages = (total + filter.Limit - 1) / filter.Limit
	}

	ctx.IndentedJSON(http.StatusOK, paginatedDecksResponse{
		Data:       response,
		Page:       filter.Page,
		Limit:      filter.Limit,
		Total:      total,
		TotalPages: totalPages,
	})
}

func (h *Handler) getDeck(ctx *gin.Context) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
		return
	}

	id, valid := ParseID(ctx.Param("id"))
	if !valid {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	deck, err := h.service.GetDeck(ctx.Request.Context(), userID, id)
	if err != nil {
		apierr.Respond(ctx, err, apierr.Mapping{Err: ErrNotFound, Status: http.StatusNotFound, Message: "deck not found"})
		return
	}

	ctx.IndentedJSON(http.StatusOK, toResponse(deck))
}

func (h *Handler) createDeck(ctx *gin.Context) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
		return
	}

	var req createDeckRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	created, err := h.service.CreateDeck(ctx.Request.Context(), userID, req.toDomain())
	if err != nil {
		apierr.Respond(ctx, err,
			apierr.Mapping{Err: ErrCommanderNotFound, Status: http.StatusBadRequest, Message: "commander_id does not reference an existing card"},
			apierr.Mapping{Err: ErrTargetFolderNotFound, Status: http.StatusBadRequest},
		)
		return
	}

	ctx.IndentedJSON(http.StatusCreated, toResponse(created))
}

func (h *Handler) updateDeck(ctx *gin.Context) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
		return
	}

	id, valid := ParseID(ctx.Param("id"))
	if !valid {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	var req updateDeckRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	updated, err := h.service.UpdateDeck(ctx.Request.Context(), userID, id, req)
	if err != nil {
		apierr.Respond(ctx, err,
			apierr.Mapping{Err: ErrNotFound, Status: http.StatusNotFound, Message: "deck not found"},
			apierr.Mapping{Err: ErrCommanderNotFound, Status: http.StatusBadRequest, Message: "commander_id does not reference an existing card"},
			apierr.Mapping{Err: ErrPartnerWithoutCommander, Status: http.StatusBadRequest},
			apierr.Mapping{Err: ErrBackgroundFaceWithoutPrinting, Status: http.StatusBadRequest},
			apierr.Mapping{Err: ErrSameCommanders, Status: http.StatusBadRequest},
		)
		return
	}

	ctx.IndentedJSON(http.StatusOK, toResponse(updated))
}

func (h *Handler) deleteDeck(ctx *gin.Context) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
		return
	}

	id, valid := ParseID(ctx.Param("id"))
	if !valid {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	if err := h.service.DeleteDeck(ctx.Request.Context(), userID, id); err != nil {
		apierr.Respond(ctx, err, apierr.Mapping{Err: ErrNotFound, Status: http.StatusNotFound, Message: "deck not found"})
		return
	}

	ctx.Status(http.StatusNoContent)
}

func (h *Handler) getDeckCards(ctx *gin.Context) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
		return
	}

	id, valid := ParseID(ctx.Param("id"))
	if !valid {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	sortField := "updated"
	sortDesc := true
	if raw := ctx.Query("sort"); raw != "" {
		field := raw
		desc := false
		if strings.HasPrefix(raw, "-") {
			desc = true
			field = raw[1:]
		}
		switch field {
		case "name", "added", "updated", "mana_value", "price":
			sortField = field
			sortDesc = desc
		default:
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "sort must be one of: name, -name, added, -added, updated, -updated, mana_value, -mana_value, price, -price"})
			return
		}
	}

	deckCards, err := h.service.GetDeckCards(ctx.Request.Context(), userID, id, sortField, sortDesc)
	if err != nil {
		apierr.Respond(ctx, err, apierr.Mapping{Err: ErrNotFound, Status: http.StatusNotFound, Message: "deck not found"})
		return
	}

	response := make([]deckCardResponse, 0, len(deckCards))
	for _, dc := range deckCards {
		response = append(response, toDeckCardResponse(dc))
	}
	ctx.IndentedJSON(http.StatusOK, response)
}

type putCardInDeckRequest struct {
	Board string `json:"board" binding:"omitempty,oneof=main sideboard considering"`
}

func (h *Handler) putCardInDeck(ctx *gin.Context) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
		return
	}

	deckID, valid := ParseID(ctx.Param("id"))
	if !valid {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid deck_id"})
		return
	}

	cardID, err := strconv.Atoi(ctx.Param("card_id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid card_id"})
		return
	}

	var req putCardInDeckRequest
	if err := ctx.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Board == "" {
		req.Board = BoardMain
	}

	if err := h.service.PutCardInDeck(ctx.Request.Context(), userID, deckID, cardID, req.Board); err != nil {
		apierr.Respond(ctx, err,
			apierr.Mapping{Err: ErrNotFound, Status: http.StatusNotFound, Message: "deck not found"},
			apierr.Mapping{Err: ErrCardNotFound, Status: http.StatusNotFound, Message: "card not found"},
			apierr.Mapping{Err: ErrCommanderBoard, Status: http.StatusConflict, Message: "the commander stays in the main deck"},
		)
		return
	}

	ctx.Status(http.StatusNoContent)
}

func (h *Handler) removeCardFromDeck(ctx *gin.Context) {
	userID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
		return
	}

	deckID, valid := ParseID(ctx.Param("id"))
	if !valid {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid deck_id"})
		return
	}

	cardID, err := strconv.Atoi(ctx.Param("card_id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid card_id"})
		return
	}

	if err := h.service.RemoveCardFromDeck(ctx.Request.Context(), userID, deckID, cardID); err != nil {
		apierr.Respond(ctx, err, apierr.Mapping{Err: ErrNotFound, Status: http.StatusNotFound, Message: "deck not found"})
		return
	}

	ctx.Status(http.StatusNoContent)
}
