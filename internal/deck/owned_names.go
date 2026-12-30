package deck

import "context"

// OwnedName is a card name the user owns. CardID is the copy to add to the
// deck, nil when every usable copy is already in it.
type OwnedName struct {
	Name   string
	CardID *int
}

// FindOwnedNames tells which of the names the user owns for the deck, in any
// printing, and picks each one's copy as a deck import does. Copies in storages
// locked against the deck don't count.
func (s *Service) FindOwnedNames(ctx context.Context, userID string, deckID string, names []string) ([]OwnedName, error) {
	if _, err := s.repo.FindByID(ctx, userID, deckID); err != nil {
		return nil, err
	}
	copies, err := findOwnedCopies(ctx, s.repo, userID, deckID, CopiesWanted{Names: names})
	if err != nil {
		return nil, err
	}
	picker := newCopyPicker(copies, false)
	seen := make(map[string]bool, len(names))
	var owned []OwnedName
	for _, name := range names {
		key := CardNameKey(name)
		if seen[key] || len(picker.byName[key]) == 0 {
			continue
		}
		seen[key] = true
		card := OwnedName{Name: name}
		if ids := picker.take(PlacementLine{Printing: Printing{Name: name}, AnyPrinting: true, Quantity: 1}); len(ids) > 0 {
			card.CardID = &ids[0]
		}
		owned = append(owned, card)
	}
	return owned, nil
}
