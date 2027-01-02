# Tamiyo

A Magic: The Gathering collection manager: the cards a user owns, where they are stored, and the decks built from them.

## Language

### Copies

**Finish**:
The surface of a copy: regular or foil, among those its printing comes in. A physical fact of the copy: changing it means taking another copy.
_Avoid_: Treatment, foiling

**Foil**:
The shiny finish, Scryfall's etched finish included. Shown as "foil" in the interface.
_Avoid_: Etched (as a finish of its own), holo, shiny

### Card images

**Printing**:
One edition of a card, identified by its Scryfall id.
_Avoid_: Version, edition (for the whole printing)

**Front face**:
The face of a printing shown by default. Shown as "recto" in the interface.
_Avoid_: Front side, recto (in code and docs)

**Back face**:
The second face of a double-faced or reversible printing; for a meld card, the melded card it forms, which is a printing of its own. Shown as "verso" in the interface.
_Avoid_: Back side, verso (in code and docs), reverse

**Flipped card**:
A card the interface currently shows on its back face.
_Avoid_: Turned card, reversed card

### Storages

**Storage**:
A physical place where a user keeps copies: a binder, a box or a deckbox. A copy is in at most one storage. Shown as "rangement" in the interface.
_Avoid_: Location, container, folder

**Locked storage**:
A storage whose copies only the decks it allows can use; locking hides the copies, it does not move them. Shown as "verrouillé" in the interface.
_Avoid_: Private storage, reserved storage

**Transfer**:
Moving every copy of one storage into another, which leaves the first storage empty but kept. The copies stay in their decks.
_Avoid_: Merge, move (for a whole storage)

### Decks

**Deck art**:
The art of one face of one printing, chosen to represent a deck; the commander's front face when the owner chose none.
_Avoid_: Deck image, background, cover

**Board**:
One of the three parts of a deck: the main board, the sideboard and the cards being considered. Each card of a deck is on exactly one board.
_Avoid_: Zone, section

**Deck entry**:
The copies of one printing, with the same finish and proxy status, on one board of a deck, shown as a single pile.
_Avoid_: Pile, stack, line

**Main board**:
The cards of a deck outside the sideboard and the cards being considered, commander and partner included.
_Avoid_: Main deck, mainboard, maindeck

**Card count**:
The number of copies in a deck's main board, owned or pending, proxies and commanders included.
_Avoid_: Deck size, total cards

**Library**:
The cards of a deck a player draws from: the copies in its main board, owned or pending, proxies included, without the commander and partner. Shown as "Bibliothèque" in the interface.
_Avoid_: Draw pile, deck (for the cards drawn from)

**Shared deck**:
Another user's deck as a viewer sees it, read-only, whether it is public or unlisted. Viewers may be signed out.
_Avoid_: Public deck (for an unlisted one), foreign deck

**Token**:
A token that a card of a deck's main board mentions, as listed by Scryfall; the printings of one token count as one. Mentioning is not creating: a card that only sacrifices Treasures lists the Treasure token. Shown as "Jeton" in the interface.
_Avoid_: Generated token, pawn, marker

### Similar cards

**Effect**:
Something a card does in play, such as doubling tokens or destroying a creature, as catalogued by the Scryfall Tagger community. A card can have several; an effect can be a narrower form of another. Not chosen by the user, unlike a deck's tags. Shown as "Effet" in the interface.
_Avoid_: Tag, role, ability, theme

**Similar card**:
For a card of a deck, another card that has every effect the user selected among that card's own, legal in the deck's format and playable with its commander when it has one. Shown as "Carte similaire" in the interface.
_Avoid_: Replacement, alternative, recommendation

### Deck statistics

**Total mana value**:
The sum of the mana values of the main board's nonland cards, each counted once per copy. Shown as "Coût de mana total" in the interface.
_Avoid_: Total mana cost, total CMC

**Combo**:
A set of cards that together produce a notable result (an infinite loop, a win), as listed by Commander Spellbook. A deck has a combo only when every one of its cards is in the main board, with any card the combo needs as commander set as the deck's commander.
_Avoid_: Synergy, interaction, almost-combo

**Game changer**:
A card on Wizards of the Coast's Commander list of cards that strongly raise a deck's power, as flagged by Scryfall. Counted in a commander deck's statistics, once per distinct card in the main board. Shown as "Game changer" in the interface.
_Avoid_: Staple, power card, banned-list card

### Deck history

**Deck history**:
The day-by-day record of the cards added to and removed from each board of a deck, counted by card name: changing a card's printing, finish or proxy status, or committing a pending card, changes nothing. Starts when the deck is created; seen by whoever can see the deck. Shown as "Historique" in the interface.
_Avoid_: Changelog, log, revisions

**Addition**:
A card name whose number of copies on a board grew over a day, by that many copies; a move between boards is a removal from one and an addition to the other. The line remembers the printing and finish of one of its added copies. Shown as "Ajout" in the interface.
_Avoid_: Entry (a deck entry is a pile), in

**Removal**:
A card name whose number of copies on a board shrank over a day, by that many copies. The line remembers the printing and finish of one of its removed copies. Shown as "Retrait" in the interface.
_Avoid_: Exit, out, cut

### Accounts

**Session**:
One device's sign-in to a user's account, from signing in until signing out or expiry, lasting across renewals. Signing out ends the current session only; changing or resetting the password ends them all.
_Avoid_: Connection, token family, device

### Languages

**Interface language**:
The language a user reads Tamiyo in, chosen by the user; it also sets how numbers and dates are written and how names are sorted.
_Avoid_: Locale, app language, site language

**Card text language**:
The language a card's printed name and rules text are shown in: the interface language unless the user picks the other one for that card.
_Avoid_: Card language, translation
