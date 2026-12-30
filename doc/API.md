# Tamiyo API Documentation

Tamiyo is a REST API for managing a Magic: The Gathering card collection — cards, physical storage (binders, boxes, deckboxes), and decks.

**Base URL (local dev):** `http://localhost:8080`
**Content-Type:** `application/json` for all request and response bodies.

---

## Table of Contents

- [Authentication](#authentication)
- [Conventions](#conventions)
- [Cards](#cards)
- [Storage](#storage)
- [Decks](#decks)
- [Profiles](#profiles)
- [Deck folders](#deck-folders)
- [Deck ↔ Card relationship](#deck--card-relationship)
- [Deck Insights](#deck-insights)
- [Shared decks](#shared-decks)
- [Bulk Import](#bulk-import)
- [Bulk Export](#bulk-export)
- [Error reference](#error-reference)

---

## Authentication

Tamiyo is multi-tenant. `/health`, `/auth/register`, `/auth/login`, `/auth/refresh`, `/auth/logout` and the [shared deck](#shared-decks) routes are public; every other endpoint — including `/auth/password` — requires a Bearer token and is scoped to the authenticated account. You only ever see or modify your own cards, storages, and decks.

1. **Register** an account:
```bash
   curl -X POST localhost:8080/auth/register \
     -H "Content-Type: application/json" \
     -d '{"email": "you@example.com", "password": "at-least-8-chars", "display_name": "Tamiyo"}'
```
   `display_name` is optional (trimmed, at most 32 characters, see [`PATCH /auth/me`](#patch-authme)); a longer one is rejected with `400`.
2. **Log in** (or reuse the pair from registration):
```bash
   curl -X POST localhost:8080/auth/login \
     -H "Content-Type: application/json" \
     -d '{"email": "you@example.com", "password": "at-least-8-chars"}'
```
   Both return `{"token": "...", "refresh_token": "..."}`.
3. Send the access token on every other request:
```bash
   curl localhost:8080/cards -H "Authorization: Bearer <token>"
```
4. Access tokens are short-lived (15 minutes by default). Use the refresh token to get a new pair without logging in again:
```bash
   curl -X POST localhost:8080/auth/refresh \
     -H "Content-Type: application/json" \
     -d '{"refresh_token": "<refresh_token>"}'
```

`/health`, `/auth/register`, `/auth/login`, `/auth/refresh`, `/auth/logout`, `/auth/forgot-password`, `/auth/reset-password`, `/auth/confirm-email`, and `/auth/verify-email` are the only public routes — everything else (`/cards`, `/storage`, `/deck`, `/auth/password`, `/auth/email`, `/auth/me`) requires a valid Bearer token and only ever returns or modifies that account's own data.

Email addresses are case-insensitive: every email the API receives (register, login, forgot password, email change, email verification) is trimmed and lowercased, stored lowercased, and returned lowercased by `/auth/me`. `Bob@Mail.fr` and `bob@mail.fr` are the same account, so registering or changing to a case variant of a taken address gives `409`.

A new password (`/auth/register`, `/auth/password`, `/auth/reset-password`) is 8 to 72 bytes long, counted as UTF-8 bytes, so an accented character counts for 2. A longer one gets `400`. Login and `current_password` are not limited.

`/auth/register` and `/auth/login` are rate-limited per client IP (5 requests/minute by default, one sign-in budget shared with the password-checking routes `POST /auth/password`, `DELETE /auth/me` and `POST /auth/email`, see [rate limiting](#rate-limiting)) to blunt brute-force attempts.

### Forgotten password

```bash
curl -X POST localhost:8080/auth/forgot-password \
  -H "Content-Type: application/json" \
  -d '{"email": "you@example.com"}'
```

Without an `SMTP_HOST` configured, the reset email is logged to stdout instead of sent — the token is right there in the container logs, no real mail server needed for local development. See [`openapi.yaml`](./doc/openapi.yaml) for every auth-related environment variable (`JWT_*`, `AUTH_RATE_LIMIT_*`, `PASSWORD_RESET_*`, `EMAIL_CHANGE_*`, `SMTP_*`).

---

### `POST /auth/login`

Exchange credentials for a token pair.

**Body**

| Field | Type | Required |
|---|---|---|
| `email` | string | Yes |
| `password` | string | Yes |

**Response `200 OK`**
```json
{
  "token": "eyJhbGciOi...",
  "refresh_token": "Z3f8K1m..."
}
```

**Errors:** `400` missing/invalid field · `401` invalid email or password · `429` too many requests (see [rate limiting](#rate-limiting))

> The same error is returned for "no such account" and "wrong password", by design — this prevents an attacker from using the endpoint to discover which emails have an account.

### Using the token

Send the access token on every other request:
```
Authorization: Bearer <token>
```
Access tokens are short-lived — 15 minutes by default (`JWT_ACCESS_TOKEN_TTL_MINUTES`). Use the `refresh_token` returned alongside it to get a new pair without logging in again (see below), instead of waiting for it to expire.

### Browser clients: the refresh cookie

`/auth/register`, `/auth/login` and `/auth/refresh` also set the refresh token in a cookie named `tamiyo_refresh_token`: `HttpOnly`, `SameSite=Strict`, `Secure` (unless `REFRESH_COOKIE_SECURE=false`), scoped to `<API_BASE_PATH>/auth` so it is only ever sent to the auth routes. A browser frontend served from the same origin as the API should:

- keep the access token in memory only (never `localStorage`),
- call `/auth/refresh` and `/auth/logout` with no body: the browser sends the cookie on its own, and the token is read from it,
- send `X-Refresh-Token-Transport: cookie` on `/auth/register`, `/auth/login` and `/auth/refresh`: `refresh_token` is then left out of the JSON responses.

JavaScript can't read an `HttpOnly` cookie, and with that header the token never appears in a response body either, so an XSS bug can't steal the long-lived refresh token. API clients (curl, scripts) are unaffected: they keep sending `refresh_token` in the body, which takes precedence over the cookie.

### `POST /auth/refresh`

Exchange a refresh token for a brand-new token pair.

**Body**

| Field | Type | Required |
|---|---|---|
| `refresh_token` | string | No — falls back to the `tamiyo_refresh_token` cookie |

The new refresh token is also set in the cookie (see [the refresh cookie](#browser-clients-the-refresh-cookie)).

**Response `200 OK`**
```json
{
  "token": "eyJhbGciOi...",
  "refresh_token": "N9pQ2x..."
}
```

**Errors:** `400` refresh token in neither the body nor the cookie, or malformed body · `401` invalid, expired, or already-used refresh token (the cookie is cleared)

> Refresh tokens are **single-use**: a successful call revokes the one you sent and returns a new one (token rotation). Submitting an already-used refresh token is treated as a possible theft — it revokes that token and every token that replaced it, ending only that session (the account's other sessions, on other devices, keep working). Replaying a token revoked by a logout is simply refused. One exception: a token rotated out less than 10 seconds ago is accepted once more (the client most likely never received the response, e.g. a page reloaded mid-refresh), as long as the token that replaced it is still valid.

Refresh tokens are valid for 30 days by default (`JWT_REFRESH_TOKEN_TTL_DAYS`) unless revoked sooner by a refresh, a logout, a password change, or reuse detection.

---

### `POST /auth/logout`

Revoke a refresh token, ending that session. The refresh cookie is always cleared.

**Body**

| Field | Type | Required |
|---|---|---|
| `refresh_token` | string | No — falls back to the `tamiyo_refresh_token` cookie |

**Response `204 No Content`**

**Errors:** `400` refresh token in neither the body nor the cookie, or malformed body

> Idempotent — logging out with an unknown or already-revoked refresh token still returns `204`. This only revokes the refresh token: an access token already issued remains valid until it naturally expires (JWTs are stateless), which is exactly why the access token's lifetime is kept short.

---

### `POST /auth/password`

Change the authenticated account's password. **Requires `Authorization: Bearer <token>`.**

**Body**

| Field | Type | Required | Notes |
|---|---|---|---|
| `current_password` | string | Yes | Must match the account's current password. |
| `new_password` | string | Yes | Minimum 8 characters, maximum 72 bytes (UTF-8: accented characters count for 2). |

**Response `204 No Content`**

**Errors:** `400` missing field / `new_password` too short or over 72 bytes · `401` missing/invalid token, or `current_password` is incorrect · `404` account no longer exists · `429` too many requests (see [rate limiting](#rate-limiting))

> On success, **every** refresh token belonging to the account is revoked — all other sessions (and this one, once its current access token expires) must log in again.

### `GET /auth/me`

The authenticated account. **Requires `Authorization: Bearer <token>`.**

**Response `200 OK`**
```json
{ "id": "4b8a0a9e-2f1c-4c8e-9d3a-1e2f3a4b5c6d", "email": "you@example.com", "display_name": "Tamiyo", "avatar_scryfall_id": "0000579f-7b35-4ed3-b44c-db2a538066fe", "email_verified": true }
```
`email_verified` is `true` once the owner followed the link emailed at registration (see [`POST /auth/verify-email`](#post-authverify-email)); accounts that existed before email verification count as verified.

`display_name` and `avatar_scryfall_id` are `null` until the user picks them. The avatar is the art crop of that Scryfall card: clients fetch the image from Scryfall and credit its artist, Tamiyo only stores the id.

**Errors:** `401` missing/invalid token · `404` account no longer exists

---

### `PATCH /auth/me`

Set or clear the account's profile: its display name, a purely cosmetic name the app shows instead of the email, and its avatar. **Requires `Authorization: Bearer <token>`.** Display names aren't unique and never identify an account. Only the fields present in the body change; at least one is required.

**Body**

| Field | Type | Required | Notes |
|---|---|---|---|
| `display_name` | string \| null | No | Trimmed; at most 32 characters. `null` or a blank string clears it. |
| `avatar_scryfall_id` | string \| null | No | A Scryfall card id (UUID); its art crop becomes the avatar. Not checked against Scryfall. `null` or a blank string clears it. |

**Response `200 OK`** — same body as `GET /auth/me`.

**Errors:** `400` no field given, a field that isn't a string, `display_name` longer than 32 characters, or `avatar_scryfall_id` not a UUID (nothing is changed then) · `401` missing/invalid token · `404` account no longer exists

---

### `DELETE /auth/me`

Delete the authenticated account and everything it owns. **Requires `Authorization: Bearer <token>`.** The password is asked again so a stolen access token isn't enough.

**Body**

| Field | Type | Required | Notes |
|---|---|---|---|
| `password` | string | Yes | Must match the account's current password. |

**Response `204 No Content`** — the refresh cookie is cleared.

**Errors:** `400` missing body or `password` · `401` missing/invalid token, or `password` is incorrect · `404` account no longer exists · `429` too many requests (see [rate limiting](#rate-limiting))

> This can't be undone. The collection, storages, decks (with their pending cards, tags, folders and share links), likes given and received on those decks, follows in both directions, preferences and every session are deleted. Export what you want to keep first (see [Bulk Export](#bulk-export)). An access token issued before the deletion keeps passing authentication until it expires, but finds no data: `GET /auth/me` returns `404`.

---

### `GET /auth/me/preferences` · `PATCH /auth/me/preferences`

The account's display preferences, saved so they follow the user from one device to another. **Requires `Authorization: Bearer <token>`.**

```json
{ "show_collection_in_decks": true, "card_display": "images", "card_columns": 6, "show_mana_cost": true, "show_card_details": true, "collection_grouping": null, "collection_sort": "-added", "theme": "auto", "night_starts_at": 22, "night_ends_at": 6, "show_prices": true, "price_currency": "eur", "playtest_zoom": 100 }
```

| Field | Type | Default | Notes |
|---|---|---|---|
| `show_collection_in_decks` | bool | `true` | Whether deck pages show what the collection holds: in the user's own decks, which cards are pending, where each copy is stored; in other people's decks, which cards the user owns (see [`GET /deck/:id/ownership`](#get-deckidownership)). |
| `card_display` | string | `images` | How card lists are shown: `text` (one row per card), `images` (card images), `grid` (card images in overlapping rows, only the top of each row showing) or `stacks` (columns of overlapping cards, only each card's title showing). |
| `card_columns` | int | `6` | Card images, or stacks, per row, `2` to `12`, for every `card_display` but `text`. |
| `show_mana_cost` | bool | `true` | Whether text rows show the mana cost. |
| `show_card_details` | bool | `true` | Whether card images show the card's details below them (name, printing, storage). |
| `collection_grouping` | string | `null` | How the collection and the storages group cards: `type`, `color`, `mana`, `subtype`, or `null` for no grouping. `"clear_collection_grouping": true` sets it back to `null`. |
| `collection_sort` | string | `-added` | How the collection and the storages sort cards, same values as the `sort` of `GET /cards`. |
| `theme` | string | `auto` | Whether the app shows its day or its night colors: `day`, `night`, or `auto` to follow the time of day. |
| `night_starts_at` | int | `22` | With `theme` `auto`, the hour night starts, `0` to `23`, in the user's own time zone. |
| `night_ends_at` | int | `6` | With `theme` `auto`, the hour night ends, `0` to `23`; it must differ from `night_starts_at`. Night may run past midnight (`22` to `6`) or not (`1` to `5`). |
| `show_prices` | bool | `true` | Whether the app shows card prices and the value of the collection, of each storage and of each deck. |
| `price_currency` | string | `eur` | Which prices the app shows: `eur` (Cardmarket, from Scryfall) or `usd` (TCGplayer, from Scryfall). The API always sends both currencies in its [values](#prices-and-values); the client picks the one to show. |
| `playtest_zoom` | int | `100` | The card size a deck playtest opens with, as a percentage of the normal size, `50` to `200`. The front saves it whenever the player zooms in or out. |

The display fields (`card_display` to `show_card_details`) are those of the collection and the storages, and of other people's decks, except `show_card_details`: other people's decks, shared decks and the deck comparison always open with the details hidden. Each of your decks keeps its own display fields in its [display settings](#display-settings-deckidview).

`GET` returns them (the defaults until something is saved); `PATCH` changes the fields present in the body and returns them all.

**Errors:** `400` no known field in the body, a field of the wrong type, `card_display` not `text`, `images`, `grid` or `stacks`, `card_columns` outside `2..12`, an unknown `collection_grouping` or `collection_sort`, `theme` not `day`, `night` or `auto`, a night hour outside `0..23`, night starting and ending at the same hour, `price_currency` not `eur` or `usd`, or `playtest_zoom` outside `50..200` · `401` missing/invalid token

---

### `POST /auth/email`

Ask to change the authenticated account's email. **Requires `Authorization: Bearer <token>`.** The email doesn't change yet: a single-use confirmation token is emailed to the **current** address, so that only the account's owner can approve the change even with a stolen session or password, valid for a day by default (`EMAIL_CHANGE_TOKEN_TTL_MINUTES`), as a link when `EMAIL_CHANGE_URL_TEMPLATE` is set. The account keeps signing in with its current email until the token is sent to `POST /auth/confirm-email`.

**Body**

| Field | Type | Required | Notes |
|---|---|---|---|
| `current_password` | string | Yes | Must match the account's current password. |
| `new_email` | string | Yes | A valid email, different from the current one (case-insensitive, trimmed). |

**Response `202 Accepted`**

**Errors:** `400` missing field, invalid email, or `new_email` is the current email · `401` missing/invalid token, or `current_password` is incorrect · `404` account no longer exists · `409` `new_email` already belongs to an account · `429` too many requests (see [rate limiting](#rate-limiting)) · `500` the confirmation email could not be sent

> Asking again sends a new token; earlier ones stay valid until they expire or one of them is used.

---

### `POST /auth/confirm-email`

Confirm an email change with the token emailed to the current address. Public, so the link works from any device; in the email-link rate-limit budget. This does not switch the email yet: the new address is not proven, so a verification email is sent to it and the account keeps its current email (still used to sign in and to recover the password) and its verified state until the link in that email is followed (`POST /auth/verify-email`). If the verification email cannot be sent, the call fails with `500` and nothing changes.

**Body**

| Field | Type | Required |
|---|---|---|
| `token` | string | Yes |

**Response `204 No Content`**

**Errors:** `400` missing token · `401` invalid, expired, or already-used token · `409` the new email was registered by another account in the meantime · `429` too many requests · `500` the verification email could not be sent

> Sessions stay open. The account signs in with the new email only once it is verified.

---

### `POST /auth/verify-email`

Prove control of an address with the token emailed to it, at registration, on resend or after an email change. Each token carries the address it proves: following it makes that address the account's email and marks it verified, in one step (after an email change, this is the moment the account switches to the new address). (At registration the account is still logged in right away; registering sends exactly one such email, and a failed send is logged without failing the registration). The token is single-use and valid for a day by default (`EMAIL_VERIFICATION_TOKEN_TTL_MINUTES`); the email carries a one-click link when `EMAIL_VERIFICATION_URL_TEMPLATE` is set, the raw token otherwise. Public; in the email-link rate-limit budget.

**Body**

| Field | Type | Required |
|---|---|---|
| `token` | string | Yes |

**Response `204 No Content`**

**Errors:** `400` missing token, or unknown, expired or already-used token · `409` the address was registered by another account in the meantime (the token stays used) · `429` too many requests

---

### `POST /auth/verify-email/resend`

Email a fresh verification link to the account's current address, for a lost email or an expired link. Requires a Bearer token; in the email-link rate-limit budget. No body. The link works like the one sent at registration (see [`POST /auth/verify-email`](#post-authverify-email)).

**Response `204 No Content`**

**Errors:** `401` missing or invalid token · `409` the email is already verified (nothing is sent) · `429` too many requests

---

### `POST /auth/forgot-password`

Request a password reset email.

**Body**

| Field | Type | Required |
|---|---|---|
| `email` | string | Yes |

**Response `204 No Content`**

**Errors:** `400` missing/invalid email · `429` too many requests (see [rate limiting](#rate-limiting))

> Always returns `204`, whether or not the email belongs to an account — this prevents using the endpoint to discover which emails are registered. If the account exists, a single-use reset token is emailed to it, valid for 30 minutes by default (`PASSWORD_RESET_TOKEN_TTL_MINUTES`). Without `SMTP_HOST` configured, the email is logged by the server instead of sent — handy for local development.

---

### `POST /auth/reset-password`

Set a new password using the token from the forgot-password email. A link works once, and a successful reset voids the account's other pending reset links.

**Body**

| Field | Type | Required | Notes |
|---|---|---|---|
| `token` | string | Yes | From the forgot-password email. |
| `new_password` | string | Yes | Minimum 8 characters, maximum 72 bytes (UTF-8: accented characters count for 2). |

**Response `204 No Content`**

**Errors:** `400` missing field / `new_password` too short or over 72 bytes · `401` invalid, expired, or already-used token

> On success, **every** refresh token belonging to the account is revoked, same as `/auth/password`.

---

### Rate limiting

The auth routes are counted in two separate per-client-IP budgets, so failed sign-ins never block email-link actions and the reverse:

- **sign-in budget:** `POST /auth/register`, `POST /auth/login`, and the routes that check the account's current password, `POST /auth/password`, `DELETE /auth/me` and `POST /auth/email` (counted after authentication: a request without a valid token gets its `401` and does not count; `GET` and `PATCH /auth/me` are not limited);
- **email-link budget:** `POST /auth/forgot-password`, `POST /auth/reset-password`, `POST /auth/confirm-email`, `POST /auth/verify-email`, and `POST /auth/verify-email/resend`.

Each budget allows 5 requests per 60-second window by default (`AUTH_RATE_LIMIT_MAX` / `AUTH_RATE_LIMIT_WINDOW_SECONDS`). Exceeding one returns:

**Response `429 Too Many Requests`**
```json
{ "error": "too many requests" }
```
with a `Retry-After` header giving the number of seconds until the window resets.

The public [shared deck](#shared-decks) routes have their own limit, counted separately: 60 requests per 60-second window by default (`SHARE_RATE_LIMIT_MAX` / `SHARE_RATE_LIMIT_WINDOW_SECONDS`).

> The client IP is the request's socket address. The `X-Forwarded-For` header is believed only when the request comes from a proxy listed in `TRUSTED_PROXIES` (the client IP is then the address that proxy appended); `X-Real-IP` is never used.

> The limiter is in-memory and per-instance. Running several replicas behind a load balancer means each instance tracks its own counter — there's no shared global limit without an external store (e.g. Redis).

---

## Conventions

### Timestamps
Every resource carries `added` and `updated` timestamps, generated and maintained by the database — they can never be set or modified through the API. A storage's `updated` also moves when a card is put in it, moved out of it or deleted, and a deck's when a card, owned or pending, is added to it, removed from it, moved to another board or switched to another finish (and when a pending card's quantity changes), so `sort=-updated` lists the most recently active ones first.

### Optional relations
Fields like `storage_id` or `commander_id` are nullable. A card doesn't have to belong to a storage, and a deck doesn't have to have a commander.

### Prices and values

The value of the collection ([`GET /cards/value`](#get-cardsvalue)), of a storage (`value` on [storages](#get-storage)) and of a deck (`value` in [`GET /deck/:id/stats`](#get-deckidstats)) is an object with both currencies, in euros (Cardmarket) and US dollars (TCGplayer) as Scryfall gives them:

```json
{ "eur": 12.34, "usd": 15.6 }
```

Each card counts its printing's price: its foil price when it is foil, its regular price otherwise, and the other one when that price is missing. The foil dollar price falls back to Scryfall's etched price (`usd_etched`), the only price of etched-only printings. A card with no euro price counts its dollar price converted to euros, with the dollar price of its own finish tried before the euro price of the other. A card with no price at all counts `0`. Proxies never count. The collection, storage and deck values use the prices stored with the printings, refreshed in the background once a day: the same prices card lists show.

The `price` sort of the [cards](#get-cards) and of a [deck's cards](#get-deckidcards), and the `price` of deck and pending cards, use the same stored prices and fallbacks for one copy, in the `price_currency` preference only: in dollars, a card with no dollar price has no price (`null`), and proxies have their printing's price.

#### `GET /exchange-rate`

The exchange rate used to convert dollars to euros: the European Central Bank's reference rate, in US dollars per euro, refreshed in the background every 6 hours (the bank publishes it once a working day). It is read from the ECB's daily feed, or from [Frankfurter](https://frankfurter.dev), which republishes the same rates, when the ECB cannot be reached. A failed refresh keeps the last rate and is retried after 5 minutes. Works without authentication, so that a client can convert the prices it reads from Scryfall the same way. Until a first rate has been fetched, both fields are `null` and dollar prices are not converted.

**Response `200 OK`**
```json
{ "usd_per_eur": 1.0876, "date": "2026-10-13" }
```

### Request size
Every request body is capped at 10 MB. A request declaring a larger body is refused with `413` and `{"error": "request body too large"}` before any handler runs; a body that does not declare its size is cut off at 10 MB. Multipart uploads are the exception: they are never refused on their declared size alone, and an upload over 10 MB gets the upload routes' own `413` message. See the [error reference](#error-reference).

### Partial updates
All `PATCH` endpoints accept a partial body — only the fields you include are modified. Omitted fields are left untouched.

### Idempotent linking
`PUT /deck/:id/cards/:card_id` and `DELETE /deck/:id/cards/:card_id` are idempotent: calling them multiple times with the same parameters always converges to the same state, without erroring on repeat calls.

---

## Cards

> All endpoints below require `Authorization: Bearer <token>` and only ever operate on the authenticated account's own cards.

### `GET /cards`

List cards, with optional filtering, sorting, and pagination.

**Query parameters**

| Param | Type | Required | Description |
|---|---|---|---|
| `storage_id` | int | No | Only return cards belonging to this storage. |
| `scryfall_id` | uuid | No | Only copies of this printing, whatever name they were saved with (an imported card can keep a localized name). Case-insensitive. |
| `name` | string | No | Case-insensitive partial match on the card name. |
| `q` | string | No | A search in [Scryfall syntax](#search-syntax-q), evaluated on your own cards. At most 500 characters and 50 terms. |
| `color_identity` | string | No | Only cards whose color identity fits inside these WUBRG letters (any order), e.g. a commander's identity. Empty (`color_identity=`) keeps colorless cards only. Cards whose identity isn't known yet are left out. |
| `page` | int | No | 1-based page number. Defaults to `1`. |
| `limit` | int | No | Cards per page, max `100`. Defaults to `25`. |
| `stack` | bool | No | `true` returns one entry per stack of identical copies (same printing, foil, proxy and storage) instead of one per card: the stack's lowest-id copy, plus `quantity` and `copy_ids` (lowest first). `total`, `page` and `limit` then count stacks; `added` is the oldest copy's and `updated` the most recent one's. Defaults to `false`. |
| `sort` | string | No | One of `name`, `-name`, `added`, `-added`, `updated`, `-updated`, `mana_value`, `-mana_value`, `color`, `-color`, `type`, `-type`, `price`, `-price`. Defaults to `-updated`. A `-` prefix means descending. `color` groups white, blue, black, red, green, multicolor, colorless, lands, then unknown; `type` groups by primary type (creature, planeswalker, battle, instant, sorcery, artifact, enchantment, land, other, unknown); both sort by name within a group. `price` sorts by the price of one copy in the `price_currency` [preference](#get-authmepreferences--patch-authmepreferences), with the fallbacks of the [collection value](#prices-and-values) (proxies included); cards without a known price come last in both directions, then ties go by name. `id` is always used as a stable secondary tie-breaker. |
| `group` | string | No | One of `type`, `color`, `mana`, `subtype`. Orders the cards by that group first (primary type and color groups in the same order as `sort=type` / `sort=color`, mana value rounded down), then by `sort` within each group, so a grouped display keeps the chosen sort. `subtype` returns a card once per subtype of its English type line (every face, after the dash, split on spaces: a `Creature — Human Wizard` is listed under `Human` and under `Wizard`), subtypes in alphabetical order, each entry carrying a `subtype` field; cards with no subtype, or whose printing isn't known yet, come last once, without `subtype`. `total`, `page` and `limit` then count those entries. A subtype of several words (`Time Lord`) is split into one per word. |
| `colors` | string | No | WUBRG letters, read with `color_mode`. Cards whose colors aren't known yet are left out. |
| `color_mode` | string | No | How `colors` is matched: `exact` (default, exactly these colors; an empty `colors=` keeps colorless cards), `include` (at least these colors), `within` (only colors among these, colorless included). |
| `mana_value` | number | No | Compared with `mana_value_op`. |
| `mana_value_op` | string | No | `eq` (default), `lt`, `lte`, `gt`, `gte`. |
| `power` | number | No | Compared with `power_op`, between `-1000000` and `1000000`. A card matches if any of its faces does. Only numeric powers are compared: `*`, `1+*`, `X` never match. Vehicles and other non-creatures with a power count too. |
| `power_op` | string | No | `eq` (default), `lt`, `lte`, `gt`, `gte`. |
| `toughness` | number | No | Same as `power`, for toughness, compared with `toughness_op`. Checked independently of `power`: a double-faced card can match `power` on one face and `toughness` on the other. |
| `toughness_op` | string | No | `eq` (default), `lt`, `lte`, `gt`, `gte`. |
| `type` | string | No | A card type: `Creature`, `Planeswalker`, `Battle`, `Instant`, `Sorcery`, `Artifact`, `Enchantment` or `Land`. Same as the [search](#search-syntax-q) `t:` key: matches anywhere in the printing's full type line, case-insensitive, so `Creature` also returns artifact, enchantment and land creatures, and a double-faced card matches the types of both faces. A card whose printing isn't known yet matches on its primary type. |
| `subtype` | string | No | Part of the subtypes, after the dash of the type line (`elf`, `vehicle`…), case-insensitive. At most 50 characters. |
| `legal_in` | string | No | A Scryfall format (`commander`, `modern`, `pioneer`, `standard`, `pauper`, `legacy`, `vintage`…): only cards legal or restricted in it. |
| `color_count` | int | No | Number of colors, `0` to `5`. |
| `foil` | bool | No | `true` for foil cards only, `false` for non-foil ones. |
| `storage_type` | string | No | Only cards in a storage of this type (`binder`, `box`, `deckbox`…), case-insensitive. |
| `open_to_deck` | uuid | No | Only cards [open to this deck](#storage): in no storage, in an unlocked one, or in a locked one that allows this deck. A deck id that isn't yours is accepted and only keeps the cards of unlocked storages and of none. |

`type` (beyond the primary type), `subtype`, `legal_in`, `power` and `toughness` rely on each printing's type line, legalities, power and toughness, which the API fetches from Scryfall in the background: a newly added printing becomes searchable by them within a few minutes, and legalities are refreshed every day so bans show up.

#### Search syntax (`q`)

`q` accepts the common [Scryfall search syntax](https://scryfall.com/docs/syntax), evaluated in the database against the user's cards rather than sent to Scryfall:

- Terms separated by spaces must all match. `or` (or `OR`) matches either side, `-` negates a term or a group, parentheses group terms: `(t:elf or t:goblin) -c:r`.
- A bare word matches the card name, each word on its own: `llanowar elves` finds names containing both words. Quotes keep spaces in a value (`o:"draw a card"`), and `!"Sol Ring"` matches that exact name (case-insensitive).
- Operators are `:`, `=`, `!=`, `<`, `<=`, `>`, `>=`, where they make sense for the key. `!=` is the negation of `=`.
- Numeric values (`mv`, `pow`, `tou`, `usd`, `eur`, and `cn` compared with `<`, `<=`, `>`, `>=`) are between `-1000000` and `1000000`.

| Key (aliases) | Matches | Operators |
|---|---|---|
| `name` | Part of the name. | `:` `=` `!=` |
| `t` `type` | Part of the type line (`t:elf`, `t:"legendary creature"`). Cards whose printing isn't known yet match on their primary type. | `:` `=` `!=` |
| `o` `oracle` | Part of the oracle text (every face, case-insensitive). `~` stands for the card's own name: `o:"~ deals"`. | `:` `=` `!=` |
| `c` `color` | The card's colors. Values: WUBRG letters in any order, `c`/`colorless`, `m`/`multicolor`, a color name (`green`), a guild, shard or wedge name (`boros`, `esper`, `abzan`…), or a number of colors (`c>=2`). `:` means "at least these colors" (`c:c` means colorless). | all |
| `id` `identity` `ci` | The card's color identity, same values as `c`. `:` means "within these colors", so `id:esper` finds what an Esper commander can play. | all |
| `mv` `cmc` `manavalue` | Mana value, or `even` / `odd`. | all (`:` and `=` for even/odd) |
| `pow` `power`, `tou` `toughness` | Numeric power or toughness of any face, like the `power` and `toughness` parameters. | all |
| `m` `mana` | The mana cost. `2WW` reads as `{2}{W}{W}`; braces allow hybrid and Phyrexian symbols (`{W/U}`). `:` and `>=` mean every symbol appears at least that many times, `=` the exact cost, `>` at least those symbols and something more. | `:` `=` `!=` `>` `>=` |
| `r` `rarity` | `common` (`c`), `uncommon` (`u`), `rare` (`r`), `mythic` (`m`), compared in that order: `r>=rare`. | all |
| `s` `set` `e` `edition` | The set code, case-insensitive. | `:` `=` `!=` |
| `cn` `number` | The collector number; with `<`, `<=`, `>`, `>=`, only numeric collector numbers are compared. | all |
| `f` `format` `legal` | Legal or restricted in this Scryfall format, as `legal_in`. | `:` `=` `!=` |
| `kw` `keyword` | Has this keyword ability (`kw:flying`, `kw:"first strike"`), case-insensitive. | `:` `=` `!=` |
| `is` / `not` | The owned copy is `foil`, `nonfoil` or a `proxy`. | `:` |
| `usd` `eur` | The price of one copy in that currency, with the fallbacks of the [collection value](#prices-and-values). | all |

Type lines, oracle texts, mana costs, rarities, keywords, legalities, power and toughness come from each printing's Scryfall data, fetched in the background: a newly added printing matches the keys that rely on them (`t` beyond the primary type, `o`, `m`, `r`, `f`, `kw`, `pow`, `tou`) within a few minutes. Cards whose colors aren't known yet only match negated color terms.

An unknown key, a value the key doesn't accept, a missing quote or unbalanced parentheses is a `400` whose `error` says what is wrong, prefixed with `q:`, for example `q: unknown keyword "foo"`, `q: "x" is not a color` or `q: missing closing parenthesis`.

**Example**
```
GET /cards?storage_id=1&sort=-added&page=1&limit=25
GET /cards?q=t%3Acreature%20c%3Ag%20mv%3C%3D3&stack=true
```

**Response `200 OK`**
```json
{
  "data": [
    {
      "id": 1,
      "name": "Black Lotus",
      "scryfall_id": "bd8fa327-dd41-4737-8f19-2cf5eb1f7cdd",
      "set_code": "lea",
      "collector_number": 232,
      "foil": false,
      "proxy": false,
      "storage_id": 1,
      "mana_value": 0,
      "added": "2026-01-15 10:30:00",
      "updated": "2026-01-15 10:30:00"
    }
  ],
  "page": 1,
  "limit": 25,
  "total": 1,
  "total_pages": 1
}
```

**Errors:** `400` if `storage_id`, `page`, or `limit` is not a valid integer, `stack` is not a boolean, `sort` is not one of the allowed values, a filter has an invalid value, `q` is not a valid search (see [Search syntax](#search-syntax-q)), `open_to_deck` is not a deck id, or `scryfall_id` is not a Scryfall card id.

---

### `GET /cards/value`

The value of the whole collection, every card but proxies (see [Prices and values](#prices-and-values)).

**Response `200 OK`**
```json
{ "eur": 1234.56, "usd": 1402.1 }
```

---

### `GET /cards/:id`

Fetch a single card by ID.

**Response `200 OK`**
```json
{
  "id": 1,
  "name": "Black Lotus",
  "scryfall_id": "bd8fa327-dd41-4737-8f19-2cf5eb1f7cdd",
  "set_code": "lea",
  "collector_number": 232,
  "foil": false,
  "storage_id": 1,
  "mana_value": 0,
  "added": "2026-01-15 10:30:00",
  "updated": "2026-01-15 10:30:00"
}
```

**Errors:** `400` invalid id · `404` card not found

---

### `POST /cards`

Create a new card.

**Body**

| Field | Type | Required | Notes |
|---|---|---|---|
| `name` | string | Yes | |
| `scryfall_id` | string (uuid) | Yes | Must be a valid UUID. |
| `set_code` | string | Yes | |
| `collector_number` | int | Yes | Must be > 0. |
| `foil` | bool | No | Defaults to `false`. |
| `proxy` | bool | No | `true` for a proxy (a printed stand-in rather than a real copy). Defaults to `false`. |
| `storage_id` | int | No | Must reference an existing storage if provided. |
| `mana_value` | number | No | Converted mana cost (CMC). Must be >= 0 if provided. Defaults to `0`. Not fetched automatically from Scryfall — the client supplies it, same as `name` or `set_code`. |
| `colors` | string | No | The card's colors as WUBRG letters (any case or order, stored in WUBRG order, e.g. `WR`), empty string for colorless. Left unknown (`null`) when omitted. |
| `card_type` | string | No | Primary type: `Creature`, `Planeswalker`, `Battle`, `Instant`, `Sorcery`, `Artifact`, `Enchantment`, `Land` or `Other`. Left unknown (`null`) when omitted. |
| `color_identity` | string | No | Color identity as WUBRG letters, normalized like `colors`. Left unknown (`null`) when omitted. |

**Example**
```json
{
  "name": "Counterspell",
  "scryfall_id": "1b3f2f0c-4a8e-4c3d-9f2a-7e5b6c8d9a1f",
  "set_code": "mh2",
  "collector_number": 267,
  "foil": false,
  "storage_id": 1,
  "mana_value": 2
}
```

**Response `201 Created`** — the created card, including its generated `id`, `added`, and `updated`.

**Errors**
- `400` — missing required field, invalid UUID, invalid `collector_number`, or `storage_id` doesn't reference an existing storage (`"storage_id does not reference an existing storage"`)
- `500` — unexpected server/database error

---

### `PATCH /cards/:id`

Partially update a card. Any subset of the fields below can be sent.

**Body** *(all fields optional)*

| Field | Type | Notes |
|---|---|---|
| `name` | string | Replaced by the English Scryfall name of the card's printing at the next background refresh (within a day). |
| `set_code` | string | |
| `collector_number` | int | Must be > 0 if provided. |
| `foil` | bool | |
| `proxy` | bool | |
| `storage_id` | int or `null` | Must reference an existing storage if provided. `null` removes the card from its storage; leaving the field out keeps the current one. |
| `mana_value` | number | Must be >= 0 if provided. |

> `scryfall_id`, `added`, and `updated` can never be modified after creation.

**Example — move a card to a different storage**
```json
{ "storage_id": 3 }
```

**Response `200 OK`** — the full, updated card.

**Errors:** `400` invalid id / invalid body / `storage_id` doesn't reference an existing storage · `404` card not found

---

### `DELETE /cards/:id`

Delete a card from the collection. The decks it was in keep it as a card to get back:
- Each of those decks gets it in its [pending list](#pending-cards-deckidpending) (one copy, merged with an existing pending entry for the same printing and foil), so it still shows in the deck until it's added to the collection again.
- Its `card_deck` links are removed. A deck whose commander it was keeps it as its pending commander (`commander_pending_id`), and a deck whose second commander it was keeps it as its pending second commander (`partner_pending_id`).

**Response `204 No Content`**

**Errors:** `400` invalid id · `404` card not found

### `POST /cards/refresh-details`

Look up on Scryfall the cards whose `colors`, `card_type` or `color_identity` is still unknown (cards created before those fields existed, or imported while Scryfall was unreachable), and store their colors, primary type, color identity and mana value. Imports and the web frontend fill these in on their own; this is for the backlog.

Scryfall allows one `/cards/collection` call every 500 ms, so a large backlog takes a while. To keep each request short, a call handles at most 750 cards, in id order. While `next_after_id` is not `null`, call again with `?after_id=<next_after_id>`.

| Query param | Description |
|---|---|
| `after_id` | Optional, default `0`: only look at cards with a greater id |

**Response `200 OK`**
```json
{ "updated": 748, "not_found": 2, "remaining": 1630, "next_after_id": 2214 }
```

**Errors:** `400` invalid `after_id`, `502` Scryfall unreachable

### `DELETE /cards?confirm=true`

Delete **every** card of the account at once, with the same clean-up as above (each deck keeps its cards, commander included, in its pending list). Storages and decks themselves are kept, now empty. `confirm=true` is required so the collection can't be wiped by accident.

**Response `200 OK`**
```json
{ "deleted": 128 }
```

**Errors:** `400` `confirm=true` is missing

### `GET /effects/:oracle_id`

What a card does in play, for the card with this Scryfall oracle id: at most five effects, the most telling first. They come from the [oracle tags](https://tagger.scryfall.com) of Scryfall Tagger, narrowed to a reviewed list that gives each one a French name and a priority. A card has its tags and every ancestor of theirs; an effect is left out when a narrower one of the card descends from it. The order is priority (main first), then number of cards with that tag or a descendant (fewest first), then slug. `slug` is the current Tagger slug, for a Scryfall `otag:` search.

The tags are downloaded in the background once a day; a failed or empty download keeps the last ones and is retried after 15 minutes.

`broader` is the effect this one can widen to: among its listed ancestors, the one with the fewest cards (then slug), `null` when it has none.

A card with no listed effect gets its raw Tagger tags instead, and `raw` is `true`: its own direct tags (not their ancestors), fewest cards first, then slug, five at most, with Tagger's English label as `name` and `broader` always `null`.

Tags that are not about play (card names, errata, printed cycles, in-jokes) never come out. They are the `excluded_tags` of [`effects.json`](../internal/effect/effects.json), which also disables a listed effect or a raw tag.

**Response `200 OK`**
```json
{
  "raw": false,
  "effects": [
    { "name": "Double les jetons", "slug": "token-doubler", "broader": null }
  ]
}
```

An unknown card, or one whose tags are all left out, gives `{ "raw": false, "effects": [] }`.

**Errors:** `400` `oracle_id` is not a UUID, `503` the tags have never been downloaded yet (`{"error": "effects are not available yet"}`)

---

## Storage

A **storage** represents a physical place where cards live — a binder, a deckbox, a box, etc.

A storage can be **locked** so that decks stop drawing from it, like a collection binder or a trade box. A locked storage stays open to the decks in its `allowed_deck_ids`, and with none listed it is closed to every deck. A card is **open to a deck** when it is in no storage, in an unlocked storage, or in a locked storage that allows that deck. For a deck, cards closed to it:

- don't count in the `owned_copies` and `owned_same_printing` of its [pending cards](#pending-cards-deckidpending);
- are never put in it by [`POST /deck/:id/import`](#post-deckidimport), [`POST /deck/:id/bulk-edit`](#post-deckidbulk-edit), [`POST /deck/:id/switch-foil`](#post-deckidswitch-foil), [`POST /deck/:id/switch-proxy`](#post-deckidswitch-proxy), [`POST /deck/:id/split-printings`](#post-deckidsplit-printings) or [`POST /deck/:id/duplicate`](#post-deckidduplicate) (a duplicated deck is a new deck that no storage allows yet), unless the import is sent with `include_locked_storages=true`;
- are left out of `GET /cards?open_to_deck=<deck id>`.

Locking only hides: a card of a locked storage can still be put in any deck explicitly, and the cards already in a deck stay there, even when [`POST /deck/:id/store`](#post-deckidstore) or [`POST /storage/:id/transfer`](#post-storageidtransfer) moves them into a locked storage. While a storage is unlocked, its `allowed_deck_ids` are kept but ignored. Deleting a deck removes it from every `allowed_deck_ids`.

> All endpoints below require `Authorization: Bearer <token>` and only ever operate on the authenticated account's own storages.

### `GET /storage`

List all storages, each annotated with its current card count and the [value](#prices-and-values) of its cards (proxies left out). Supports optional filtering and pagination.

**Query parameters**

| Param | Type | Required | Description |
|---|---|---|---|
| `type` | string | No | Only return storages of this type. Exact match, case-insensitive. |
| `page` | int | No | 1-based page number. Defaults to `1`. |
| `limit` | int | No | Storages per page, max `100`. Defaults to `25`. |
| `sort` | string | No | One of `name`, `-name`, `added`, `-added`, `updated`, `-updated`. Defaults to `-updated`. A `-` prefix means descending. `id` is always used as a stable secondary tie-breaker. |

**Example**
```
GET /storage?type=binder&sort=-added&page=1&limit=25
```

**Response `200 OK`**
```json
{
  "data": [
    {
      "id": 1,
      "name": "Vintage Collection",
      "type": "binder",
      "card_count": 3,
      "value": { "eur": 41.5, "usd": 48.25 },
      "added": "2026-01-15 10:30:00",
      "updated": "2026-01-15 10:30:00",
      "locked": true,
      "allowed_deck_ids": ["9b2f6c1e-3d4a-4b5c-8d9e-0f1a2b3c4d5e"]
    }
  ],
  "page": 1,
  "limit": 25,
  "total": 1,
  "total_pages": 1
}
```

**Errors:** `400` if `page` or `limit` is not a valid integer, `limit` is outside `1..100`, or `sort` is not one of the allowed values.

---

### `GET /storage/:id`

Fetch a single storage by ID.

**Response `200 OK`** — same shape as above, single object.

**Errors:** `400` invalid id · `404` storage not found

---

### `POST /storage`

Create a new storage.

**Body**

| Field | Type | Required |
|---|---|---|
| `name` | string | Yes |
| `type` | string | Yes |
| `locked` | bool | No, defaults to `false` |
| `allowed_deck_ids` | array of deck ids | No, defaults to `[]` |

**Example**
```json
{ "name": "Trade Binder", "type": "binder" }
```

**Response `201 Created`**

**Errors:** `400` missing required field, or an `allowed_deck_ids` entry that isn't one of your decks

---

### `PATCH /storage/:id`

Partially update a storage.

**Body** *(all optional)*

| Field | Type |
|---|---|
| `name` | string |
| `type` | string |
| `locked` | bool |
| `allowed_deck_ids` | array of deck ids, replacing the whole list (duplicates are dropped) |

**Example — reserve a box for one deck**
```json
{ "locked": true, "allowed_deck_ids": ["9b2f6c1e-3d4a-4b5c-8d9e-0f1a2b3c4d5e"] }
```

**Response `200 OK`** — the full, updated storage.

**Errors:** `400` invalid id / invalid body / an `allowed_deck_ids` entry that isn't one of your decks · `404` storage not found

---

### `DELETE /storage/:id`

Delete a storage. By default, any card currently in this storage has its `storage_id` set to `null` and stays in the collection.

| Query param | Description |
|---|---|
| `with_cards` | Optional, default `false`. When `true`, the storage's cards are deleted from the collection in the same transaction, with the same clean-up as [`DELETE /cards/:id`](#delete-cardsid): the decks they were in get them in their [pending list](#pending-cards-deckidpending), and a deck whose commander (or second commander) one was keeps it as its pending commander (`commander_pending_id`, or `partner_pending_id`). |

**Response `204 No Content`**

**Errors:** `400` invalid id / invalid `with_cards` · `404` storage not found (no card is deleted)

---

### `POST /storage/:id/transfer`

Move every card of a storage into another storage, in one statement. The source storage is kept, empty; deleting it is a separate [`DELETE /storage/:id`](#delete-storageid). Cards stay in the decks they are in, and the `updated` timestamp of both storages moves.

```json
{ "storage_id": 7 }
```

| Field | Type | Required | Notes |
|---|---|---|---|
| `storage_id` | int | Yes | The target, one of your storages other than the source. A [locked](#storage) storage is accepted: locking only hides, and the cards stay in their decks. |

**Response `200 OK`** — the number of cards moved, `0` when the source was empty.
```json
{ "cards_moved": 42 }
```

**Errors:** `400` invalid id or body, missing or non-positive `storage_id`, `storage_id` equal to the source, unknown `storage_id` (`"storage_id does not reference an existing storage"`) · `404` unknown source storage

---

## Decks

> All endpoints below require `Authorization: Bearer <token>` and only ever operate on the authenticated account's own decks. A deck's `commander_id` and `partner_id` must reference cards owned by the same account; a card can only be added to a deck owned by the same account.

### `GET /deck`

List all decks, each annotated with its current card count. Supports optional filtering and pagination.

**Query parameters**

| Param | Type | Required | Description |
|---|---|---|---|
| `format` | string | No | Only return decks of this format. Exact match, case-insensitive. |
| `page` | int | No | 1-based page number. Defaults to `1`. |
| `limit` | int | No | Decks per page, max `100`. Defaults to `25`. |
| `sort` | string | No | One of `name`, `-name`, `added`, `-added`, `updated`, `-updated`. Defaults to `-updated`. A `-` prefix means descending. `id` is always used as a stable secondary tie-breaker. |

**Example**
```
GET /deck?format=commander&sort=-added&page=1&limit=25
```

**Response `200 OK`**
```json
{
  "data": [
    {
      "id": "6f0d3c5e-8a51-4c0b-9b1e-2d7c4a3f9e10",
      "name": "Kess Commander",
      "format": "commander",
      "commander_id": 12,
      "commander_pending_id": null,
      "partner_id": null,
      "partner_pending_id": null,
      "background_scryfall_id": "436d6a84-4cea-4ca7-94aa-9d08280652af",
      "background_face": "front",
      "commander_scryfall_id": "a0b4c5ad-14f7-4bcb-9a59-6c0ac4f1a5e0",
      "partner_scryfall_id": null,
      "color_identity": "UBR",
      "visibility": "unlisted",
      "card_count": 6,
      "pending_count": 2,
      "likes_count": 3,
      "bracket": 3,
      "folder_id": 4,
      "favorite": true,
      "added": "2026-01-15 10:30:00",
      "updated": "2026-01-15 10:30:00"
    }
  ],
  "page": 1,
  "limit": 25,
  "total": 1,
  "total_pages": 1
}
```

`card_count` and `pending_count` only count the deck itself (its `main` board, see [Boards](#boards)): the sideboard and the cards being considered are left out. `card_count` is every copy of the main board, owned or pending. `pending_count` is the number of copies in the deck's pending list (see [Pending cards](#pending-cards-deckidpending)), the pending part of `card_count`. `likes_count` is how many users [liked](#likes) the deck. `bracket` is the [Commander bracket](https://magic.wizards.com/en/news/announcements/commander-brackets-beta-update-october-21-2025) the owner gave the deck, `1` (Exhibition) to `5` (cEDH), `null` when not set; the API accepts it on any format. A deck can have a second commander (Partner, Friends forever, Choose a Background…): `partner_id` when it is an owned card, `partner_pending_id` when it is one of the deck's pending cards, like the commander's two fields. A deck only has a second commander when it has a commander. `commander_scryfall_id` and `partner_scryfall_id` are read-only: the Scryfall ids of the two commander cards, so a client can show their art without another call. `color_identity` is read-only too: the deck's colors in WUBRG order, the union of its commanders' color identities when it has a commander, otherwise every color in the color identity of its main board's cards, owned or pending (`""` when colorless, `null` for a deck without commander nor cards). `folder_id` is the [folder](#deck-folders) the deck is filed in (`null` at the root) and `favorite` whether its owner marked it as a favorite; changing either doesn't touch `updated`. `background_scryfall_id` is the art the user picked for the deck (`null` when none was chosen), and `background_face` the face of that printing whose art is shown: `front`, or `back` for the back face of a double-faced or reversible card. A meld card's back is its own printing, picked with its own `background_scryfall_id` and `front`. `background_face` is always `front` without a chosen printing. `visibility` says who may see the deck: `private` (only its owner), `unlisted` (anyone with its link, the default) or `public` (anyone, and listed on its owner's profile). `id` is a random UUID generated when the deck is created, so deck ids can't be guessed from one another. It is also how anyone reaches the deck's read-only page: see [Shared decks](#shared-decks). The routes in this section still only serve the owner's own decks.

**Errors:** `400` if `page` or `limit` is not a valid integer, `limit` is outside `1..100`, or `sort` is not one of the allowed values.

---

### `GET /deck/:id`

Fetch a single deck by ID.

**Errors:** `400` invalid id · `404` deck not found

---

### `POST /deck`

Create a new deck.

**Body**

| Field | Type | Required | Notes |
|---|---|---|---|
| `name` | string | Yes | |
| `format` | string | Yes | e.g. `commander`, `modern`, `standard`. |
| `commander_id` | int | No | Must reference an existing card if provided. |
| `background_scryfall_id` | uuid | No | Scryfall id of the printing whose art (`art_crop`) is shown behind the deck. Any printing works, it doesn't have to be in the deck. |
| `visibility` | string | No | `private`, `unlisted` (default) or `public`. |
| `bracket` | int | No | Commander bracket, `1` to `5`. |
| `folder_id` | int | No | One of your [folders](#deck-folders) to create the deck in; at the root when absent. |

**Example**
```json
{ "name": "Izzet Control", "format": "legacy" }
```

**Response `201 Created`**

**Errors:** `400` missing required field, `visibility` not one of `private`, `unlisted`, `public`, `bracket` not between 1 and 5, `commander_id` doesn't reference an existing card (`"commander_id does not reference an existing card"`), or `folder_id` isn't one of your folders

---

### `PATCH /deck/:id`

Partially update a deck.

**Body** *(all optional)*

| Field | Type | Notes |
|---|---|---|
| `name` | string | |
| `format` | string | |
| `commander_id` | int | Must reference an existing card if provided. |
| `commander_pending_id` | int | Make one of the deck's [pending cards](#pending-cards-deckidpending) the commander, for a commander not in the collection yet. Clears `commander_id`; setting `commander_id` clears it in turn. When that pending card is added to the collection (`POST /deck/:id/pending/commit`), its first new copy becomes `commander_id`. |
| `clear_commander_id` | bool | Set to `true` to explicitly remove the current commander (sets both `commander_id` and `commander_pending_id` to `null`). A second commander then becomes the commander. |
| `partner_id` | int | The second commander, an owned card. The deck must have a commander (set in the same request or before), and it must be another card. Any card is accepted: whether the two can be paired is checked by [`GET /deck/:id/legality`](#get-deckidlegality). |
| `partner_pending_id` | int | Make one of the deck's pending cards the second commander. Clears `partner_id`, and the other way round; added to the collection, its first new copy becomes `partner_id`. |
| `clear_partner_id` | bool | Set to `true` to remove the second commander (sets `partner_id` and `partner_pending_id` to `null`). |
| `background_scryfall_id` | uuid | Scryfall id of the printing whose art is shown behind the deck. Shows its front unless `background_face` says otherwise. |
| `background_face` | string | `front` or `back`: the face of `background_scryfall_id` whose art is shown. Only accepted with `background_scryfall_id`. The API doesn't check that the printing has a back face. |
| `clear_background_scryfall_id` | bool | Set to `true` to remove the chosen art (set `background_scryfall_id` to `null` and `background_face` to `front`). |
| `visibility` | string | `private`, `unlisted` or `public`. |
| `bracket` | int | Commander bracket, `1` to `5`. |
| `clear_bracket` | bool | Set to `true` to remove the bracket (set `bracket` to `null`). |

**Example — clear the commander**
```json
{ "clear_commander_id": true }
```

**Response `200 OK`** — the full, updated deck.

**Errors:** `400` invalid id / invalid body / invalid `commander_id` or `partner_id` / a second commander without a commander (`"a deck needs a commander before a second commander"`) / the same card in both slots / `background_scryfall_id` not a UUID / `background_face` not `front` or `back`, or sent without `background_scryfall_id` (`"background_face needs background_scryfall_id"`) / unknown `visibility` / `bracket` not between 1 and 5 · `404` deck not found

---

### `DELETE /deck/:id`

Delete a deck and all of its card associations (`card_deck` rows are removed via cascade). Cards themselves are never deleted.

**Response `204 No Content`**

**Errors:** `400` invalid id · `404` deck not found

---

### `POST /deck/:id/duplicate`

Copy a deck into your decks: one of yours, or someone else's `public` or `unlisted` deck. The copy is a new deck, **private** unless the body says otherwise, with the same `format`, `background_scryfall_id` and `background_face`. The copy keeps boards, commander, second commander, finishes, proxies and tags, and is read straight from the database: it never calls Scryfall, so it works when Scryfall is down. Your owned copies of each printing go in it (your proxies for the source's proxies, your real copies for its real cards), missing ones become pending cards, pending proxies for the proxies.

Optional body:

```json
{ "name": "Tamiyo tempo v2", "folder_id": 3, "visibility": "unlisted" }
```

| Field | Description |
|---|---|
| `name` | Name of the copy, trimmed. `<name> (copie)` when absent or blank. |
| `folder_id` | One of your [folders](#deck-folders) to put the copy in. At the root when absent, whatever folder the source deck sits in. |
| `visibility` | `private`, `unlisted` or `public`. `private` when absent, whatever the source deck's visibility. |

**Response `201 Created`**
```json
{ "deck_id": "9b2f…", "summary": { "cards_created": 0, "cards_linked": 12, "cards_pending": 88, "cards_skipped": 0, "storages_created": 0, "decks_created": 1 } }
```

The copy and its cards are created in one transaction: if anything fails, no deck is created and the route returns the error alone.

**Errors:** `400` invalid id, invalid body, unknown `visibility`, `folder_id` not a positive integer or not one of your folders · `404` unknown deck, or someone else's private deck

---

### `POST /deck/:id/collect`

Add the cards of a deck to your collection, one card per copy, in the exact printing and finish listed, in `storage_id` when given. Owned and [pending](#pending-cards-deckidpending) cards both count. A proxy in the deck, owned or pending, becomes a proxy in your collection.

```json
{ "mode": "missing", "boards": ["main", "sideboard"], "storage_id": 4 }
```

| `mode` | Deck | Effect |
|---|---|---|
| `pending` | yours | Adds the pending cards of those boards and puts them in the deck, like `POST /deck/:id/pending/commit`. |
| `all` | yours | The same, plus one more copy of every card already in the deck, kept out of any deck. |
| `all` | someone else's `public` / `unlisted` | Every copy. |
| `missing` | someone else's `public` / `unlisted` | Only the copies you lack, counted by name whatever the printing (as [`GET /deck/:id/ownership`](#get-deckidownership) does). |

`boards` lists at least one of `main`, `sideboard`, `considering`.

**Response `200 OK`** — the [import summary](#bulk-import): `cards_created`, and `cards_linked` for the pending cards also put in the deck. The whole operation is one transaction: every card is created, or none, and a failure leaves the deck, its pending cards and your collection as they were. The response has no `warnings`.

**Errors:** `400` invalid id or body, unknown `mode` or board, `pending` on someone else's deck or `missing` on yours, unknown `storage_id` · `404` unknown deck, or someone else's private deck · `500` a card could not be created, nothing was changed

---

### `POST /deck/:id/store`

Put the owned cards of one of your decks in a storage, limited to the boards listed. [Pending cards](#pending-cards-deckidpending) are not in the collection and are left alone. Cards already in that storage are left untouched.

```json
{ "storage_id": 4, "boards": ["main", "sideboard"] }
```

| Field | Type | Required | Notes |
|---|---|---|---|
| `storage_id` | int | Yes | One of your storages. A [locked](#storage) storage is accepted: locking only hides, and the cards stay in the deck. |
| `boards` | array | Yes | At least one of `main`, `sideboard`, `considering`. |

**Response `200 OK`** — the number of cards whose storage changed.
```json
{ "cards_moved": 12 }
```

**Errors:** `400` invalid id or body, missing or non-positive `storage_id`, unknown board or none, unknown `storage_id` (`"storage_id does not reference an existing storage"`) · `404` unknown deck, or someone else's deck

---

## Profiles

What any signed-in user can see of another user. **Requires `Authorization: Bearer <token>`.** A user's email is never exposed here; `id` is the one from `GET /auth/me`.

### `GET /users/:id`

**Response `200 OK`**
```json
{ "id": "4b8a0a9e-2f1c-4c8e-9d3a-1e2f3a4b5c6d", "display_name": "Tamiyo", "avatar_scryfall_id": "0000579f-7b35-4ed3-b44c-db2a538066fe" }
```
`display_name` and `avatar_scryfall_id` are `null` when the user hasn't picked them.

**Errors:** `400` `:id` is not a UUID · `401` missing/invalid token · `404` no such user

### `GET /users/:id/decks`

That user's **public** decks (`visibility` = `public`), with the same pagination, `sort` and response shape as `GET /deck`. Unlisted and private decks are never listed. An unknown user simply has no decks.

**Errors:** `400` `:id` is not a UUID, or invalid `page` / `limit` / `sort` · `401` missing/invalid token

---

## Deck folders

A user files their decks into folders, which can sit inside other folders to any depth, and marks some decks as favorites. **Requires `Authorization: Bearer <token>`.** Folders are private to their owner, except that a profile shows the folders leading to its public decks (`GET /users/:id/deck-folders`).

### `GET /deck-folders`

Every folder of the user, sorted by name (case-insensitive). The tree is rebuilt from `parent_id` (`null` at the root).

**Response `200 OK`**
```json
[
  { "id": 4, "name": "Commander", "parent_id": null, "collapsed": false, "added": "2026-10-10 15:00:00", "updated": "2026-10-10 15:00:00" },
  { "id": 7, "name": "Tribal", "parent_id": 4, "collapsed": true, "added": "2026-10-10 15:01:00", "updated": "2026-10-10 15:05:00" }
]
```

`collapsed` is a display setting the client saves, whether the folder is shown folded.

### `POST /deck-folders`

Create a folder. Body: `{ "name": "Tribal", "parent_id": 4 }`; `name` is trimmed and must be 1 to 100 characters, `parent_id` is optional (`null` or absent at the root). **Response `201 Created`**: the folder, shaped like an entry of `GET /deck-folders`.

**Errors:** `400` invalid name, or `parent_id` isn't one of your folders

### `PATCH /deck-folders/:id`

Change any of `name`, `collapsed` and `parent_id`; `"clear_parent": true` moves the folder to the root. A folder can't go inside itself or one of its own subfolders. **Response `200 OK`**: the folder.

**Errors:** `400` invalid id or name, `parent_id` isn't one of your folders, or would put the folder inside itself · `404` folder not found

### `DELETE /deck-folders/:id`

Delete a folder. Its decks and subfolders aren't deleted: they move up to the folder's parent (the root for a top-level folder). **Response `204 No Content`**.

**Errors:** `400` invalid id · `404` folder not found

### `PUT /deck/:id/folder`

File a deck into a folder. Body: `{ "folder_id": 7 }`, or `{ "folder_id": null }` to move it back to the root. **Response `204 No Content`**.

**Errors:** `400` invalid id, or `folder_id` isn't one of your folders · `404` deck not found

### `PUT /deck/:id/favorite` and `DELETE /deck/:id/favorite`

Mark one of your decks as a favorite, or unmark it; doing it twice changes nothing. No body. **Response `204 No Content`**. A favorite is the owner's own pick, unrelated to [likes](#likes): a profile shows the user's public favorites first.

**Errors:** `400` invalid id · `404` deck not found

### `GET /users/:id/deck-folders`

The folders a profile shows: those holding at least one of that user's **public** decks, and the folders above them, so the tree from the root can be rebuilt. Folders with only private or unlisted decks never appear. **Response `200 OK`**: `[{ "id": 4, "name": "Commander", "parent_id": null }]`, sorted like `GET /deck-folders`.

**Errors:** `400` `:id` is not a UUID · `401` missing/invalid token

---

## Following

Any signed-in user can follow other users, and see who anyone follows or is followed by. **Requires `Authorization: Bearer <token>`.** `:id` is a user id, as in `GET /users/:id`.

### `GET /users/:id/follow`

That user's follow counts, and how they relate to you.

**Response `200 OK`**
```json
{ "followers_count": 12, "following_count": 4, "followed_by_me": true, "follows_me": false }
```

`followed_by_me`: you follow them. `follows_me`: they follow you.

### `PUT /users/:id/follow`

Follow that user. Following someone you already follow changes nothing. No body. **Response `200 OK`**: the same body as `GET /users/:id/follow`, after the change.

### `DELETE /users/:id/follow`

Stop following that user; not following them already changes nothing. **Response `200 OK`**: the same body as `GET /users/:id/follow`.

### `GET /users/:id/followers` and `GET /users/:id/following`

The users following that user, or followed by them, most recent first, paginated with `page` (default `1`) and `limit` (default `24`, at most `100`).

**Response `200 OK`**
```json
{
  "data": [
    { "id": "4b8a0a9e-2f1c-4c8e-9d3a-1e2f3a4b5c6d", "display_name": "Tamiyo", "avatar_scryfall_id": null, "since": "2026-10-09T15:33:09Z", "followed_by_me": false }
  ],
  "page": 1, "limit": 24, "total": 1, "total_pages": 1
}
```

Each entry is a [profile](#get-usersid) plus `since`, when that follow started, and `followed_by_me`, whether you follow that user.

**Errors (all follow routes):** `400` `:id` is not a UUID, invalid `page` / `limit`, or following yourself · `401` missing/invalid token · `404` no such user

---

## Deck ↔ Card relationship

### Boards

Every card of a deck, owned or pending, sits on one of three boards, given in its `board` field:

| `board` | Meaning |
|---|---|
| `main` | The deck itself. The default everywhere. |
| `sideboard` | The deck's sideboard. |
| `considering` | Cards being considered for the deck (Moxfield's maybeboard). |

Only `main` counts in the deck's `card_count` and `pending_count`, its [statistics](#get-deckidstats), its deck size and singleton checks, and [comparisons](#get-deckidcompareother_id). Card legality is checked on all three boards. The commander, and the second commander, always stay on `main`: moving one elsewhere is refused with `409`.

### `GET /deck/:id/cards`

List every card currently in a deck.

**Query parameters**

| Param | Type | Required | Description |
|---|---|---|---|
| `sort` | string | No | One of `name`, `-name`, `added`, `-added`, `updated`, `-updated`, `mana_value`, `-mana_value`, `price`, `-price`. Defaults to `-updated`. A `-` prefix means descending. `price` works as in [`GET /cards`](#get-cards): the card's `price`, unknown prices last in both directions, then ties by name. `id` is always used as a stable secondary tie-breaker. |

**Example**
```
GET /deck/6f0d3c5e-8a51-4c0b-9b1e-2d7c4a3f9e10/cards?sort=mana_value
```

**Response `200 OK`**
```json
[
  {
    "id": 4,
    "name": "Lightning Bolt",
    "scryfall_id": "9d5e9a7b-3f4c-4a2e-8b1d-6c7f8a9b0c1d",
    "set_code": "2xm",
    "collector_number": 129,
    "foil": true,
    "storage_id": 2,
    "mana_value": 1,
    "board": "main",
    "price": 2.15,
    "game_changer": false,
    "added": "2026-01-15 10:30:00",
    "updated": "2026-01-15 10:30:00"
  }
]
```

Every board is returned; each card tells its own `board`. `price` is the price of one copy in the `price_currency` [preference](#get-authmepreferences--patch-authmepreferences), with the fallbacks of the [collection value](#prices-and-values), or `null` when no price is known. `game_changer` is `true` when the card's stored printing is a [game changer](../GLOSSARY.md) according to Scryfall (refreshed daily with the rest of the printing), `false` otherwise, including when the printing isn't stored yet. It is filled for every format; showing it only for commander decks is up to the client. Returns an empty array `[]` if the deck has no cards.

**Errors:** `400` invalid id, or `sort` is not one of the allowed values · `404` deck not found

---

### `PUT /deck/:id/cards/:card_id`

Add a card to a deck, or move it to another board. **Idempotent** — calling this again with the same `id`/`card_id` and board succeeds silently.

**Body (optional)**
```json
{ "board": "sideboard" }
```

`board` is `main` (the default, also without a body), `sideboard` or `considering` (see [Boards](#boards)). A card already in the deck is moved to that board.

**Response `204 No Content`**

**Errors**
- `400` — invalid `id` or `card_id` (not an integer), or unknown `board`
- `404` — deck not found (`"deck not found"`) or card not found (`"card not found"`)
- `409` — the card is one of the deck's commanders and `board` isn't `main`
- `500` — unexpected server/database error

---

### `DELETE /deck/:id/cards/:card_id`

Remove a card from a deck. **Idempotent** — always returns success, whether or not the card was actually in the deck (or whether the deck/card exist at all). There's no distinct "not linked" error: the end state — "this card is not in this deck" — is what's guaranteed.

**Response `204 No Content`**

**Errors:** `400` invalid `id` or `card_id` · `500` unexpected server/database error

---

### `POST /deck/:id/owned-cards`

Which of these cards you own, and which copy to add to this deck (one of yours). Changes nothing.

**Body** — 1 to 175 card names:
```json
{ "names": ["Sol Ring", "Fire // Ice", "Opt"] }
```

**Response `200 OK`**
```json
{ "cards": [{ "name": "Sol Ring", "card_id": 12 }, { "name": "Fire // Ice", "card_id": null }] }
```

Only owned names are listed, as sent and in the order sent, a repeated name once. Names match in any printing or finish, ignoring case and extra spaces, ` / ` and ` // ` alike, on the full name or the front face's. Copies in a [storage locked](#storage) against this deck don't count.

`card_id` is the copy to give to [`PUT /deck/:id/cards/:card_id`](#put-deckidcardscard_id), picked as a deck import does: a copy in no deck first, otherwise one in another deck (it stays in that deck too), non-foil first, then the oldest; proxies count. It is `null` when every copy is already in this deck, on any board.

**Errors:** `400` invalid `id`, empty or over 175 names · `404` deck not found · `500` unexpected server/database error

---

### Pending cards (`/deck/:id/pending`)

Cards wanted in a deck but not in the collection yet (typically picked on Scryfall from the deck page). They are stored per deck until they're added to the collection all at once. Each item has a `foil` and a `proxy` flag, and committing it creates cards with both.

- `GET /deck/:id/pending` — the list, sorted by name. Each item also tells what the collection already holds, outside this deck: `owned_copies` counts the cards of the same name (any printing, ` / ` and ` // ` alike, including copies in other decks), and `owned_same_printing` those of this exact printing. Both leave out the cards of [storages locked](#storage) against this deck. A client can tell a card missing from the collection (`0`) from one owned in another printing. Both are `0` in the responses of the routes below. Every item, here and in the responses below, has a `price` like the [deck's cards](#get-deckidcards) (`null` when unknown) and a `game_changer` flag like theirs.
- `POST /deck/:id/pending` — add one. Body: `name`, `scryfall_id`, `set_code`, `collector_number` (required), `foil`, `proxy` (both `false` by default), `quantity` (1–100, default 1), `mana_value`, `colors`, `card_type`, `color_identity` (same rules as `POST /cards`), `board` (`main` by default, see [Boards](#boards)). Returns `201` with the item. If the deck already has a pending card of the same printing, finish, proxy state and board (other than its pending commanders), its quantity is raised instead and that item is returned.
- `PATCH /deck/:id/pending/:pending_id` — change how many copies it stands for, its board, or both. Body: `{ "quantity": 12 }` (1–1000) and/or `{ "board": "considering" }`. Returns the item. Moved onto a board that already has a pending card of the same printing, finish and proxy state, the two are merged and the remaining item is returned. A pending commander can't leave `main` (`409`).
- `DELETE /deck/:id/pending/:pending_id` — remove one. `204`, or `404` if it doesn't exist.
- `POST /deck/:id/pending/commit` — create every pending card in the collection (one card per copy, in `storage_id` if given), put each in the deck on the board it was pending on, and clear the list. Pending cards on the `considering` board are left out, unless given as `pending_id`. Body optional: `{ "storage_id": 4 }`, plus `"pending_id": 12` to only add that one pending card (all its copies), and `"quantity": 5` with it to only add that many copies (the pending card keeps the rest). A pending commander or second commander keeps its slot: its first new copy fills it. Returns `{ "cards_created": 7 }`. All or nothing: on a failure the route returns the error alone and nothing is created, put in the deck or taken off the pending list, so retrying never creates duplicates. The deck's `updated` date moves once per commit.
- `POST /deck/:id/import` — add a list of cards to this deck, as `multipart/form-data` with the list in a `file` field and optional `commander_from_first_line` and `include_locked_storages` (both `false` by default). It never creates cards: owned copies go in the deck, missing ones become pending cards. Details, list format and response in [`POST /deck/:id/import`](#post-deckidimport) under Bulk Import.

Each item has a `board` field, like the deck's own cards.

**Errors:** `400` invalid id or body, unknown `storage_id` · `404` deck or pending card not found · `409` moving the pending commander off `main`

### Card tags (`/deck/:id/tags`)

Tags the owner puts on a deck's cards to help deckbuilding (`Ramp`, `Pioche`, `Removal`…). A tag belongs to a **card name within a deck**, not to a physical card: every copy of that card in the deck shares it, pending ones included, whatever the printing, and it stays when a copy is swapped for another printing. A card can have several tags. Each deck has its own tags.

Tags are trimmed (inner spaces collapsed) and must have 1 to 40 characters; a card has at most 20. They're matched case-insensitively within the deck: tagging a card `ramp` when the deck already has `Ramp` stores `Ramp`. Tags of a card that has left the deck are kept (they come back if the card does) but aren't returned.

A tag can also be created before any card has it, to set up the deck's list first. Such a tag stays in the list with no card until it is deleted. A tag that was only ever set on cards disappears when no card has it any more.

- `GET /deck/:id/tags` — `{ "tags": ["Pioche", "Ramp"], "cards": [{ "name": "Sol Ring", "tags": ["Ramp"] }] }`: every tag of the deck (the tags of its cards plus the ones created with `POST`, even when no card has them), and the tagged cards (untagged ones are left out). Sorted alphabetically, ignoring case.
- `POST /deck/:id/tags` — create a tag no card has yet. Body: `{ "tag": "Ramp" }`. `201` `{ "tag": "Ramp" }`, the tag's spelling in the deck: creating a tag the deck already has (`ramp` when it has `Ramp`) changes nothing and returns `Ramp`.
- `PUT /deck/:id/tags/cards` — replace a card's tags. Body: `{ "name": "Sol Ring", "tags": ["Ramp", "Artefact"] }` (`[]` removes them all). `name` is matched like the deck comparison does (case, ` / ` or ` // `). Returns the card's tags in the same shape as an entry of `cards`.
- `PATCH /deck/:id/tags` — rename a tag on every card. Body: `{ "from": "Ramp", "to": "Accélération" }`. Renaming into a tag the deck already has merges them. Works on a tag no card has too. `204`.
- `DELETE /deck/:id/tags?tag=Ramp` — remove a tag from every card, and from the deck's list when it was created with `POST`. `204`.

Tagging changes the deck's `updated` date. Shared decks show tags too (see [Shared decks](#shared-decks)).

**Errors:** `400` invalid id, a missing field, a tag that's blank or over 40 characters, more than 20 tags · `404` deck not found, card not in the deck, unknown tag

### Display settings (`/deck/:id/view`)

How the owner last displayed the deck's cards, so the deck page opens the same way next time. It's the owner's own setting: shared decks don't use it. Changing it doesn't change the deck's `updated` date.

- `GET /deck/:id/view` — `{ "grouping": "type", "sort": "mana_value", "collapsed_boards": ["considering"], "card_display": "images", "card_columns": 6, "show_mana_cost": true, "show_card_details": false }`. Those are also the values before anything is saved: unlike the collection, a deck hides the details under its card images by default.
- `PUT /deck/:id/view` — save them. Body: `grouping` (`type`, `color`, `mana`, `storage`, `tag`, `subtype`, or `null` for no grouping), `sort` (required, same values as the `sort` of `GET /deck/:id/cards`), `collapsed_boards`, the [boards](#boards) folded on the deck page (`sideboard`, `considering`, or neither; `["considering"]` when left out), and how the cards are displayed, with the same meaning as in the [preferences](#get-authmepreferences--patch-authmepreferences): `card_display`, `card_columns`, `show_mana_cost`, `show_card_details` (each keeps its saved value when left out). Returns the saved settings.

**Errors:** `400` invalid id, missing `sort`, unknown `grouping`, `sort` or `card_display`, `card_columns` outside `2..12` · `404` deck not found

---

## Deck Insights

Three read-only routes analyze a deck's cards; nothing here persists anything. Legality and statistics are both computed from the printings Tamiyo stores and refreshes daily (see [Prices and values](#prices-and-values)), so they can be up to a day behind Scryfall, like card search. Combos are looked up on [Commander Spellbook](https://commanderspellbook.com/); the answer for a given list of cards is kept in memory for 24 hours (whatever the order of the cards), so a deck whose cards haven't changed is answered without calling Commander Spellbook again. A failed lookup is never kept.

**Errors common to all three**
- `400` — `:id` is not a UUID, or (legality only) the deck's own `format` field isn't a format Scryfall recognizes
- `401` — unauthenticated
- `404` — no deck with that id exists for this account
- `500` — unexpected failure
- `502` — (combos only) Commander Spellbook can't be reached or doesn't answer usably

---

### `GET /deck/:id/legality`

Checks every card in the deck against the deck's own `format` (lowercased, matched against the format lists stored with each card's printing). A card that's restricted, banned or in none of the legal lists (not legal) for that format is reported as an issue; a card whose printing isn't stored yet (just added, picked up by the background refresh within minutes) is reported too (legality can't be verified), rather than silently ignored.

For the `commander` format specifically, two deck-construction rules Scryfall's per-card legality can't express are checked as well:
- **Singleton** — at most one copy of each card by name, except basic lands.
- **Color identity** — every card's color identity must be contained in the commander's (the deck's `commander_id`, or its `commander_pending_id` when the commander isn't in the collection yet), or in the union of both commanders' when the deck has a second commander.
- **Second commander** — the two commanders must be able to be paired, read from their front faces' oracle text and type line: both have `Partner`; each has `Partner with` the other's name; both have the same `Partner—` ability (`Partner—Survivors`, `Partner—Father & son`…); both have `Friends forever`; one has `Choose a Background` and the other is a legendary Background; or one has `Doctor's companion` and the other is a legendary Time Lord Doctor creature. Otherwise the second commander gets the issue `these two commanders can't be paired`.

Every board is checked card by card (see [Boards](#boards)), and each issue about a card tells its `board`, but the singleton rule and the deck size only look at `main`. The deck size is checked counting every copy of `main` (the commander and pending cards included): exactly 100 cards for `commander`, `brawl`, `duel`, `paupercommander`, `predh` and `gladiator`, exactly 60 for `oathbreaker` and `standardbrawl`, at least 60 for the other constructed formats (`standard`, `pioneer`, `modern`, `legacy`, `vintage`, `pauper`, `premodern`, `explorer`, `historic`, `timeless`, `alchemy`, `oldschool`, `penny`, `future`). Other formats get no size check. A wrong size is reported first, as an issue with an empty `card_name` and a reason like `deck size: 87 cards, commander requires exactly 100`.

Pending cards (see `GET /deck/:id/pending-cards`) are checked like the deck's own cards, the commander and second commander included, and each of their copies counts toward the singleton rule and the deck size. A card is reported once for all its copies of one printing, finish, proxy status and board, owned and pending together. An issue about a card the deck only has as pending copies has no `card_id`; an issue about a card with owned copies carries the id of one of them.

**Known limitations:** only `commander` itself gets these extra checks (not singleton siblings like `oathbreaker` or `brawl`); named singleton exceptions (e.g. Shadowborn Apostle, Relentless Rats) aren't recognized, only the basic-land exemption.

**Response `200 OK`**
```json
{
  "format": "commander",
  "legal": false,
  "issues": [
    { "card_id": 42, "card_name": "Channel", "reason": "banned in commander" },
    { "card_name": "", "reason": "deck size: 99 cards, commander requires exactly 100" },
    { "card_name": "Mountain", "reason": "singleton violation: 2 copies in deck (commander allows only 1, except basic lands)" }
  ]
}
```
`issues` is omitted entirely when the deck is legal.

### `GET /deck/:id/stats`

Summarizes the deck's composition: mana curve, color breakdown, and primary card types — computed from the stored printing of each card (type line, mana value, colors), without calling Scryfall. A card whose printing isn't stored yet (just added, picked up by the background refresh within minutes) or that Scryfall doesn't know counts as `Unknown` in `type_breakdown` and in `card_count`, and nowhere else. Lands are excluded from the mana curve, color breakdown, and average mana value (a land's mana value is always 0 and it has no casting colors, so including it would just dilute what the deck actually casts) but are still counted in `card_count`, `land_count`, and `type_breakdown`. Pending cards are included with all their copies, as if they were already in the deck.

**Response `200 OK`**
```json
{
  "card_count": 100,
  "land_count": 38,
  "nonland_count": 62,
  "average_mana_value": 2.74,
  "total_mana_value": 170,
  "mana_curve": [
    {
      "mana_value": 1,
      "count": 3,
      "permanents": 1,
      "non_permanents": 2,
      "cards": [
        { "name": "Sol Ring", "scryfall_id": "4cbc6901-6a4a-4d0a-83ea-7eefa3b35021", "quantity": 1, "type": "Artifact" },
        { "name": "Swords to Plowshares", "scryfall_id": "c07a7fe5-cb8f-4e2b-9fd6-3e3c28bfbc8b", "quantity": 2, "type": "Instant" }
      ]
    }
  ],
  "color_breakdown": { "W": 10, "U": 8, "C": 5 },
  "type_breakdown": { "Land": 38, "Creature": 30, "Instant": 12, "Sorcery": 10, "Artifact": 10 },
  "back_face_lands": [
    { "name": "Bala Ged Recovery // Bala Ged Sanctuary", "scryfall_id": "9e2d4ad6-8c4d-4b7e-9e73-6a8f4f9c1f0b", "quantity": 1 }
  ],
  "value": { "eur": 312.4, "usd": 356.75 },
  "owned_value": { "eur": 280.1, "usd": 320.5 },
  "pending_value": { "eur": 32.3, "usd": 36.25 },
  "board_values": {
    "sideboard": { "eur": 18.6, "usd": 21.4 },
    "considering": { "eur": 0, "usd": 0 }
  },
  "game_changer_count": 3
}
```

Each `mana_curve` bucket splits its `count` into `permanents` and `non_permanents` (instants and sorceries), and lists its `cards` by name with their number of copies and their primary type (as in `type_breakdown`). A double-faced or split card is a permanent unless its front face is an instant or a sorcery.

A multicolor card counts once per color it has in `color_breakdown`; a dual-typed permanent (e.g. "Artifact Creature") counts once under a single primary type in `type_breakdown` — Creature takes precedence over Artifact/Enchantment, matching how most deckbuilding sites categorize it. A double-faced or split card counts under the type of its front face (a creature with a land on its back is a creature). `back_face_lands` lists those cards with a land on their back face, by name with their number of copies: they aren't in `land_count`, but a client can show them as extra lands.

`total_mana_value` is the sum of the mana values of the `main` board's nonland cards, each counted once per copy (pending copies included; sideboard, considering, lands and cards without a known printing left out). A modal double-faced card with a spell front counts its front face's mana value. It has the same scope as `average_mana_value`, which is this total divided by `nonland_count`, and can be fractional (half mana values).

`value` is the [value](#prices-and-values) of the `main` board, owned and pending cards, proxies left out, from the stored printing prices the deck's card list shows, rounded to the cent. `owned_value` and `pending_value` split it between the cards the deck holds and its [pending cards](#pending-cards-deckidpending); each is rounded on its own, so their sum can differ from `value` by a cent. `board_values` gives the value of the `sideboard` and `considering` boards the same way, owned and pending cards together, proxies left out.

`game_changer_count` is the number of [game changers](../GLOSSARY.md) in the `main` board: distinct cards, counted once by name whatever their number of copies or printings, whose stored printing Scryfall flags with `game_changer`. Commanders and pending cards count; the `sideboard`, `considering` and cards without a stored printing don't. The flag is refreshed with the rest of the printing once a day, so it follows Wizards' updates to the list. It is filled for every format; showing it only for commander decks is up to the client.

### `GET /deck/:id/history`

Lists the deck's history: the net change in copies of each card name, day by day, per board. Placing a card, adding a pending card or raising its quantity is an addition; removing it or lowering the quantity is a removal; moving a card between boards is a removal from one and an addition to the other. Swapping one copy for another of the same name (committing a pending card, switching finish or proxy, changing printing, a collection card deleted that turns into a pending card) changes nothing. Changes to the same name and board on the same day net out: a zero balance leaves no line. History is recorded from the release of this route on, not reconstructed, and is deleted with the deck.

Days follow Europe/Paris time. The whole history comes in one response, without pagination.

**Response `200 OK`**
```json
{
  "days": [
    {
      "date": "2026-10-29",
      "boards": [
        { "board": "main", "changes": [ { "name": "Island", "count": 2, "set_code": "lea", "collector_number": "1", "foil": false }, { "name": "Sol Ring", "count": -1 } ] }
      ]
    }
  ]
}
```
`days` come newest first, `boards` in the order `main`, `sideboard`, `considering` (empty ones left out), `changes` sorted by `name`. `count` is positive for an addition, negative for a removal, never zero. A deck with no history answers `{"days": []}`.

Each change may also carry `set_code`, `collector_number` and `foil`: the printing and finish of one copy behind the line, an added copy for an addition, a removed copy for a removal. A day that mixed printings of one name remembers one of them. The three fields are omitted on lines recorded before they were remembered. Proxy status is not remembered.

**Errors:** `400` invalid id · `401` unauthenticated · `404` deck not found, or not owned by the authenticated user

### `GET /deck/:id/combos`

Lists the [combos](../GLOSSARY.md) the deck holds, as found by Commander Spellbook's `find-my-combos`: only combos whose every card is in the `main` board, with any card the combo needs as commander set as the deck's commander or second commander. Tamiyo sends the `main` board only, pending cards included, each card once by its stored printing's name (both faces of a double-faced card, `A // B`), the commander and second commander apart from the other cards. A card whose printing isn't stored yet is left out. A deck with nothing on its `main` board answers an empty list without calling Commander Spellbook.

Identical lists of cards are answered from an in-memory cache for 24 hours per instance (see the introduction above), so a repeated request doesn't call Commander Spellbook. Otherwise each call to it times out after 10 seconds and a rate-limited answer (`429`) is retried once after a short wait, so the route can be slower than the statistics: a client should not wait for it before showing them.

**Response `200 OK`**
```json
{
  "combos": [
    {
      "id": "1414-2730",
      "cards": ["Niv-Mizzet, Parun", "Curiosity"],
      "results": ["Infinite damage", "Infinite card draw"],
      "url": "https://commanderspellbook.com/combo/1414-2730/"
    }
  ]
}
```

`cards` are the card names the combo uses and `results` the names of what it produces, both in English as Commander Spellbook gives them. `url` is the combo's page on commanderspellbook.com. `combos` is `[]` when the deck holds none.

**Errors:** see above · `502 {"error": "commander spellbook is unavailable"}` when Commander Spellbook fails, times out or answers `429` twice in a row.

---

## Shared decks

Read-only access to public decks, and to a deck by its id. **No authentication required** for the seven `/shared/decks` routes. Deck ids are random UUIDs, so an unlisted deck can only be found by someone who was given its id or link. Only `public` and `unlisted` decks resolve: a private deck, an unknown id or anything that isn't a UUID all answer `404`, so the response never tells whether a private deck exists. The same holds while the deck's owner has not verified their email address: all their decks are visible to them only (including through their own profile routes and the shared insights of their own non-private decks), whatever their `visibility`, and every read by someone else (share link, compare, ownership, like, insights, browse, profile decks and folders, liked decks) answers as for a private deck. They appear according to their `visibility` as soon as the owner verifies.

The seven `/shared/decks` routes share a per-client-IP limit, separate from the auth one: 60 requests per 60-second window by default (`SHARE_RATE_LIMIT_MAX` / `SHARE_RATE_LIMIT_WINDOW_SECONDS`). Exceeding it returns `429` with a `Retry-After` header, as described in [Rate limiting](#rate-limiting).

### `GET /shared/decks`

Browse every `public` deck, of every user. Unlisted and private decks are never listed.

**Query parameters** (all optional)

| Param | Description |
|---|---|
| `q` | Part of the deck's name, case-insensitive. |
| `format` | The deck's format, case-insensitive (`commander`, `modern`…). |
| `commander` | Part of the name of the commander or of the second commander. |
| `card` | Part of the name of a card on the deck's `main` [board](#boards), owned or pending. |
| `owner` | Part of the owner's display name. |
| `colors` | The deck's color identity: letters among `W`, `U`, `B`, `R`, `G` (`UG`), or `C` for colorless decks. |
| `color_mode` | How `colors` is matched: `exact` (default), `include` (at least these colors) or `within` (at most these colors). Ignored with `colors=C`. |
| `color_count` | Number of colors in the identity, `0` to `5`. |
| `bracket` | Commander brackets, comma-separated (`bracket=2,3`): decks in any of them. Decks without a bracket are left out. |
| `sort` | `updated`, `name`, `added`, `card_count` or `likes`, `-` prefix for descending. Defaults to `-updated`. |
| `page`, `limit` | Pagination: `limit` defaults to 24, at most 100. |

A deck's color identity is its commanders' (the union of both when it has two), or, without a commander (or when the commander's is unknown), the union of the identities of the cards on its `main` board. Text filters can't exceed 100 characters.

**Response `200 OK`**
```json
{
  "data": [
    {
      "id": "6f0d3c5e-8a51-4c0b-9b1e-2d7c4a3f9e10",
      "name": "Kess Commander",
      "format": "commander",
      "background_scryfall_id": null,
      "background_face": "front",
      "commander_scryfall_id": "a0b4c5ad-14f7-4bcb-9a59-6c0ac4f1a5e0",
      "commander_name": "Kess, Dissident Mage",
      "partner_scryfall_id": null,
      "partner_name": null,
      "color_identity": "UBR",
      "card_count": 100,
      "likes_count": 4,
      "bracket": 3,
      "owner": { "id": "4b8a0a9e-2f1c-4c8e-9d3a-1e2f3a4b5c6d", "display_name": "Tamiyo", "avatar_scryfall_id": null },
      "added": "2026-01-15 10:30:00",
      "updated": "2026-01-15 10:30:00"
    }
  ],
  "page": 1,
  "limit": 24,
  "total": 1,
  "total_pages": 1
}
```

`card_count` counts the `main` board, pending cards included, like [`GET /shared/decks/:id`](#get-shareddecksid). `partner_scryfall_id` and `partner_name` are the second commander's, `null` without one. `color_identity` is in `WUBRG` order, empty for a colorless deck.

**Errors:** `400` invalid parameter · `429` rate limit exceeded

### `GET /shared/decks/:id`

**Response `200 OK`**
```json
{
  "deck": {
    "id": "6f0d3c5e-8a51-4c0b-9b1e-2d7c4a3f9e10",
    "name": "Kess Commander",
    "format": "commander",
    "visibility": "unlisted",
    "background_scryfall_id": null,
    "background_face": "front",
    "commander_scryfall_id": "a0b4c5ad-14f7-4bcb-9a59-6c0ac4f1a5e0",
    "partner_scryfall_id": null,
    "card_count": 100,
    "likes_count": 4,
    "bracket": 3,
    "added": "2026-01-15 10:30:00",
    "updated": "2026-01-15 10:30:00"
  },
  "owner": { "id": "4b8a0a9e-2f1c-4c8e-9d3a-1e2f3a4b5c6d", "display_name": "Tamiyo", "avatar_scryfall_id": null },
  "cards": [
    {
      "name": "Island",
      "scryfall_id": "fc3f6a8f-0b5e-4b5f-9a1a-1d4b0e3c4c2f",
      "set_code": "neo",
      "collector_number": "294",
      "foil": false,
      "quantity": 12,
      "mana_value": 0,
      "colors": null,
      "card_type": "Land",
      "color_identity": "U",
      "commander": false,
      "game_changer": false,
      "tags": ["Terrain"],
      "price": { "eur": 0.1, "usd": null }
    }
  ]
}
```

The owner's copies and the deck's pending cards are merged into one list, one entry per printing, finish, proxy state and [board](#boards) with its `quantity`, sorted by name. Each entry has its `board` (`main`, `sideboard` or `considering`). Nothing tells owned and pending cards apart, and storages, card ids and the proxy flag are left out: proxies are only kept in entries of their own, apart from real copies of the same printing. The commander, and the second commander, are always their own entries with `commander: true`. `game_changer` flags a [game changer](../GLOSSARY.md) like on the [owner's deck cards](#get-deckidcards), on every board. `tags` are the owner's [card tags](#card-tags-deckidtags), shared by every printing of the card. `price` is the price of one copy in euros and in dollars (`eur`, `usd`, each `null` when unknown), computed like the `price` of the [owner's deck cards](#get-deckidcards) for each currency (proxies keep their price); it is the same for every viewer, so a client sorts by the currency it shows. `card_count` counts every card of `main`, pending ones included. `owner` has the shape of [`GET /users/:id`](#get-usersid).

**Errors:** `404` unknown, private or malformed id · `429` rate limit exceeded

### `GET /shared/decks/:id/legality`

Same report as [`GET /deck/:id/legality`](#get-deckidlegality), without `card_id` on the issues.

**Errors:** `400` the deck's format isn't one Scryfall recognizes · `404` as above · `429` rate limit exceeded

### `GET /shared/decks/:id/stats`

Same statistics as [`GET /deck/:id/stats`](#get-deckidstats).

**Errors:** `404` as above · `429` rate limit exceeded

### `GET /shared/decks/:id/history`

Same history as [`GET /deck/:id/history`](#get-deckidhistory).

**Errors:** `404` as above · `429` rate limit exceeded

### `GET /shared/decks/:id/combos`

Same combos as [`GET /deck/:id/combos`](#get-deckidcombos), looked up for the deck's owner.

**Errors:** `404` as above · `429` rate limit exceeded · `502` Commander Spellbook couldn't be reached

### `GET /shared/decks/:id/export`

The deck exported as [`GET /deck/:id/export`](#get-deckidexport) does, with the same `format`, `tags`, `boards`, `pending`, `printings` and `basic_lands` parameters, response and download names.

**Errors:** `400` unknown `format`, `tags`, `pending`, `printings` or `basic_lands` isn't a boolean, or `boards` lists an unknown board · `404` as above · `429` rate limit exceeded · `502` Scryfall unreachable, with `format=cardmarket&printings=true` only

### `GET /shared/decks/:id/compare/:other_id`

Compares two `public` or `unlisted` decks, as [`GET /deck/:id/compare/:other_id`](#get-deckidcompareother_id) does, for anyone. `mine` is always `false`.

**Errors:** `404` either deck is unknown, malformed or private · `429` rate limit exceeded

### `GET /deck/:id/compare/:other_id`

Compare two decks card by card. **Requires authentication** (it is not rate-limited like the routes above). Each deck can be one of yours, whatever its visibility, or someone else's `public` or `unlisted` deck; the same deck can be given twice.

Cards are matched **by name only**: printings and finishes are ignored, and a split or double-faced card matches whether it's written with ` / ` or ` // `. Owned copies and pending cards both count, on the `main` [board](#boards) only.

**Response `200 OK`**
```json
{
  "deck": {
    "id": "6f0d3c5e-8a51-4c0b-9b1e-2d7c4a3f9e10",
    "name": "Kess Commander",
    "format": "commander",
    "visibility": "private",
    "owner": { "id": "4b8a0a9e-2f1c-4c8e-9d3a-1e2f3a4b5c6d", "display_name": "Tamiyo", "avatar_scryfall_id": null },
    "mine": true,
    "card_count": 100
  },
  "other": { "id": "…", "name": "Kess Spellslinger", "format": "commander", "visibility": "unlisted", "owner": { "id": "…", "display_name": "Alice", "avatar_scryfall_id": null }, "mine": false, "card_count": 100 },
  "common": [
    { "name": "Island", "scryfall_id": "fc3f6a8f-0b5e-4b5f-9a1a-1d4b0e3c4c2f", "mana_value": 0, "colors": "", "card_type": "Land", "color_identity": "U", "quantity": 12, "other_quantity": 9, "commander": false, "other_commander": false, "game_changer": false }
  ],
  "only_in_deck": [
    { "name": "Kess, Dissident Mage", "scryfall_id": "…", "mana_value": 4, "colors": "UBR", "card_type": "Creature", "color_identity": "UBR", "quantity": 1, "other_quantity": 0, "commander": true, "other_commander": false, "game_changer": false }
  ],
  "only_in_other": []
}
```

- `common`: names in both decks, with how many copies each one has (`quantity` for `:id`, `other_quantity` for `:other_id`) — they can differ.
- `only_in_deck` / `only_in_other`: names in only one of them (the other quantity is `0`).
- `game_changer`: `true` when the card is a [game changer](../GLOSSARY.md) in the stored printing of either deck, `false` otherwise (also when no printing is stored). Filled for every format.
- Every list is sorted by name and always present, possibly empty. `scryfall_id`, `mana_value`, `colors`, `card_type` and `color_identity` come from one of the matching printings, preferring `:id`'s. `commander` / `other_commander` tell whether the card is one of that deck's commanders. `mine` tells whether the deck belongs to the caller.

**Errors:** `400` an id isn't a UUID · `401` unauthenticated · `404` a deck doesn't exist, or is someone else's private deck

### `GET /deck/:id/content`

A deck's full card list, for a deck the **signed-in user** can see: one of theirs, whatever its visibility, or someone else's `public` or `unlisted` deck. **Requires authentication** (it is not rate-limited like the `/shared/decks` routes). The response is exactly the one of [`GET /shared/decks/:id`](#get-shareddecksid), `visibility` included. The front uses it to playtest a deck, its own private ones too.

**Errors:** `401` unauthenticated · `404` unknown, malformed, or someone else's private deck

### `GET /deck/:id/ownership`

How many copies of each card of a deck the **signed-in user** has in their collection. **Requires authentication.** The deck can be one of theirs or someone else's `public` or `unlisted` deck. Every card of the deck is listed once, every board included, and matched **by name only**, whatever the printing or finish (` / ` and ` // ` alike); every copy of the collection counts, including copies in other decks.

**Response `200 OK`**
```json
{ "cards": [{ "name": "Island", "owned": 0 }, { "name": "Sol Ring", "owned": 3 }] }
```

Sorted by name.

**Errors:** `401` unauthenticated · `404` unknown, malformed, or someone else's private deck

### Likes

A signed-in user can like someone else's `public` or `unlisted` deck. **Requires authentication.** Anyone, signed in or not, sees a deck's `likes_count` in [`GET /shared/decks`](#get-shareddecks) and [`GET /shared/decks/:id`](#get-shareddecksid).

- `GET /deck/:id/like` — the deck's like count, and whether you liked it: `{ "likes_count": 4, "liked_by_me": true }`. Works on your own decks too, whatever their visibility.
- `PUT /deck/:id/like` — like the deck; liking it again changes nothing. Liking your own deck answers `400`. Returns the same body, after the change.
- `DELETE /deck/:id/like` — remove your like; not having liked it changes nothing. Returns the same body.
- `GET /auth/me/liked-decks` — the decks you liked, most recent like first, paginated with `page` and `limit` (default `24`, at most `100`). Each entry has the shape of a [`GET /shared/decks`](#get-shareddecks) entry, plus `liked_at`. A liked deck its owner turned private, or deleted, is left out.

**Errors:** `400` liking your own deck, invalid `page` / `limit` · `401` unauthenticated · `404` unknown, malformed, or someone else's private deck

---

## Bulk Import

Five routes import cards in bulk, instead of one `POST /cards` call per card: a collection export from a third-party tool, a plain card list, a [Tamiyo file](#tamiyo-format), or a decklist. The collection, list and Tamiyo imports create cards (and, for ManaBox and Tamiyo, storages; for ManaBox, decks); the deck import fills an existing deck with cards already in the collection and never creates any. All five are `multipart/form-data` requests (not JSON) with the file itself in a field named `file`.

A bulk import never fails outright just because some rows couldn't be resolved: a request that parses successfully returns `200 OK` with a summary of what happened, including a `warnings` list for any row that was skipped (card not found on Scryfall). The import fails as a whole (non-`200`) when the file itself can't be parsed, a referenced `storage_id` doesn't exist, or Scryfall couldn't be reached at all. The four collection imports (Moxfield collection, card list, Tamiyo and ManaBox; see their sections) are each one transaction and also fail as a whole on a database error.

Cards and pending cards are stored under their English Scryfall name, whatever the language of the file: a ManaBox row named `Anneau solaire` creates a `Sol Ring`, and Moxfield tags on that line go to `Sol Ring` too. Only a ManaBox import made while Scryfall is unreachable keeps the file's name; the background printing refresher, which renames every card and pending card to its printing's English name (moving the deck tags along), fixes it within minutes. That refresh also replaces a name changed by hand with `PATCH /cards/:id`, and sets each card's and pending card's `mana_value` to its printing's.

**Response shape (all five routes)**
```json
{
  "cards_created": 182,
  "cards_linked": 0,
  "cards_pending": 0,
  "cards_skipped": 3,
  "storages_created": 1,
  "decks_created": 0,
  "warnings": [
    "line 47: \"Mystery Card\" (xyz #999) not found on scryfall"
  ]
}
```
`warnings` is omitted entirely when empty. `cards_linked` and `cards_pending` are only ever non-zero for the deck import.

**Errors common to all five**
- `413` — the request body is larger than 10 MB (also for [`POST /deck/:id/bulk-edit`](#post-deckidbulk-edit)); the body is `{"error": "the uploaded file is too large (10 MB maximum)"}` and nothing is imported
- `400` — no `file` field, or the file couldn't be parsed (wrong columns, malformed line, a quantity above 1000 copies on one line, or more than 100000 copies in total over the whole file) — message explains what's wrong; nothing is imported
- `400` — a `storage_id` field doesn't reference an existing storage for this account, or a storage or deck the import was creating into was deleted while it ran (nothing is imported)
- `502` — Scryfall (used to resolve Moxfield rows — see below) couldn't be reached or returned an unexpected response after retrying; a rate-limited (`429`) response from Scryfall is retried automatically (honoring its `Retry-After` header when present) before this is returned. The body is always `{"error": "could not resolve cards against scryfall"}`
- `401` — unauthenticated, like every other route under this section

---

### `POST /import/manabox`

Import a [ManaBox](https://manabox.app/) collection export (`ManaBox_Collection.csv`). For each row: gets or creates the storage matching `Binder Name` (type = `Binder Type`, except that a `deck` binder becomes a `deckbox` storage, so it isn't mistaken for a deck); if `Binder Type` is `deck`, also gets or creates a deck with the same name (format defaults to `commander` — the export has no format column, so correct it afterwards with `PATCH /deck/:id` if needed); creates one card per physical copy (`Quantity`); links each card to the deck if applicable. The whole import is one transaction, storages, decks and deck links included: every storage, deck, card and link is created, or none, and on a failure (a database error, the request cancelled) the route returns the error alone, with no summary, so retrying never creates duplicates. ManaBox's export already carries the Scryfall ID directly, so cards are created even when Scryfall is unreachable: the route only looks them up to store their English name, colors and primary type, and keeps the file's name and leaves the rest unknown (to fill in later with `POST /cards/refresh-details`) rather than failing — it never returns `502`. Scryfall allows one lookup of 75 cards every 500 ms, so a collection of several thousand cards takes about a minute.

**Form fields**

| Field | Required | Notes |
|---|---|---|
| `file` | Yes | The `ManaBox_Collection.csv` file. |
| `storage_id` | No | An existing storage for this account. When given, every card goes in it: `Binder Name` and `Binder Type` are ignored, and no storage or deck is created. Unknown storage → `400`. |

**Required CSV columns:** `Binder Name`, `Binder Type`, `Name`, `Set code`, `Scryfall ID`, `Collector number`, `Foil`, `Quantity` (column order doesn't matter).

---

### `POST /import/moxfield/collection`

Import a Moxfield "Export Collection" CSV. Moxfield's own export has no storage/binder concept, so every created card is assigned to an existing storage you choose — and no Scryfall ID either, so each row is resolved by (set, collector number) against the [Scryfall API](https://scryfall.com/docs/api/cards/collection).

The whole import is one transaction: every card is created, or none, and on a failure (a database error, the request cancelled) the route returns the error alone, with no summary, so retrying never creates duplicates. Rows Scryfall can't resolve don't count as a failure: they are skipped and noted in `warnings`.

**Form fields**

| Field | Required | Notes |
|---|---|---|
| `file` | Yes | The Moxfield collection CSV export. |
| `storage_id` | Yes | Must reference an existing storage for this account. Every imported card is assigned here. |

**Required CSV columns:** `Count`, `Name`, `Edition`, `Foil`, `Collector Number` (column order doesn't matter — Moxfield itself documents that only the names are checked).

---

### `POST /import/list`

Add a card list to the collection: one card is created per copy, in the storage given by `storage_id`, or in no storage without it. The list uses the same line format as [`POST /deck/:id/import`](#post-deckidimport) (see *Expected line format* there): `1 Sol Ring (SLD) 1011 *F*` creates that exact printing, foil; `4 Lightning Bolt` creates the printing Scryfall returns by default for that name. Section headers are skipped. A line that can't be resolved on Scryfall is skipped (counted in `cards_skipped`, noted in `warnings`); the rest is still imported.

The whole import is one transaction: every card is created, or none, and on a failure (a database error, the request cancelled) the route returns the error alone, with no summary, so retrying never creates duplicates. Lines Scryfall can't resolve don't count as a failure: they are skipped and noted in `warnings`.

**Form fields**

| Field | Required | Notes |
|---|---|---|
| `file` | Yes | The list, as plain text. |
| `storage_id` | No | An existing storage for this account. Unknown storage → `400`. |

---

### `POST /import/tamiyo`

Import a [Tamiyo file](#tamiyo-format) of kind `collection` or `storage` into the collection. One card is created per copy, with its printing, finish and proxy status. Without `storage_id`, each card goes in the storage named in the file: an existing storage with exactly that name, or a new one of the file's type (`binder` when the file doesn't say). With `storage_id`, every card goes in that storage and the file's storages are ignored. The whole import is one transaction, storages included: every storage and card is created, or none, and on a failure (a database error, the request cancelled) the route returns the error alone, with no summary, so retrying never creates duplicates. Each printing is looked up on Scryfall by its id, to store its details; one Scryfall doesn't know is skipped (counted in `cards_skipped`, noted in `warnings`).

**Form fields**

| Field | Required | Notes |
|---|---|---|
| `file` | Yes | The Tamiyo file. |
| `storage_id` | No | An existing storage for this account. Unknown storage → `400`. |

**Errors** (besides the common ones): `400` the file is a Tamiyo `deck` file (it is imported with [`POST /deck/:id/import`](#post-deckidimport)).

---

### `POST /deck/:id/import`

Add a decklist to an **existing** deck — the front end creates the deck first (`POST /deck`), then calls this route. **It never creates cards in the collection**: each line is resolved against Scryfall, then:

- copies of that exact printing already in the collection are put in the deck (`cards_linked`). Copies that are in no deck yet and of the same finish (foil or not) are used first, but a copy already in another deck can be used too, since a card can belong to several decks. Copies already in this deck are never used twice, each copy is used at most once per import, and copies in a [storage locked](#storage) against this deck are never used, unless `include_locked_storages` is `true`;
- the copies the collection lacks are added to the deck's [pending cards](#pending-cards-deckidpending) (`cards_pending`), to add to the collection later with `POST /deck/:id/pending/commit`. A pending card of the same printing, finish and board already in the deck has its quantity raised instead.

Each card goes on the [board](#boards) of the section it's listed under: `main` by default, `sideboard` under a `Sideboard` header, `considering` under `Maybeboard` or `Considering` (see the list format below).

`cards_created` and `decks_created` are always `0` for this route.

The resolved lines are placed all at once, with the commanders and the tags: on a failure (a database error, the deck deleted meanwhile) nothing is placed, no copy is put in the deck, no pending card is added, no commander or tag is set, and the route returns the error alone, with no summary. Lines Scryfall can't resolve don't count as a failure: they are skipped and noted in `warnings`. The deck's `updated` date moves once per import.

The lines under a `Commander` section header (the first two at most) are the deck's commanders, but only if the deck has none yet: the first becomes the commander, the second the second commander. When the list has no such section and `commander_from_first_line` is `true`, the first card line of `main` is treated as the commander. An owned commander becomes the deck's `commander_id` (`partner_id` for the second); one the collection lacks becomes its pending commander (`commander_pending_id`, `partner_pending_id`). A commander that can't be resolved on Scryfall is skipped (counted in `cards_skipped`, noted in `warnings`) and the rest of the list is still imported.

**Form fields**

| Field | Required | Notes |
|---|---|---|
| `file` | Yes | The decklist, as plain text, or a [Tamiyo](#tamiyo-format) `deck` file. |
| `commander_from_first_line` | No | `true` or `false`. Defaults to `false`. Ignored for a Tamiyo file. |
| `include_locked_storages` | No | `true` or `false`. Defaults to `false`. `true` also uses copies in [storages locked](#storage) against this deck, after the open ones: for a client adding cards on the user's explicit request rather than matching a list. |

A file starting with `{` is read as a [Tamiyo](#tamiyo-format) `deck` file: its cards go on their own boards, with their exact printing and finish, owned copies and missing ones handled as above. Each entry also keeps its proxy status: a `"proxy": true` entry only uses copies of the collection that are proxies, and becomes a pending proxy for the rest; an entry without `proxy`, or with `false`, only uses real copies. Its commanders (two at most) become the deck's commander and second commander if the deck has none yet. Its tags, when it has any, are added to the deck's [tags](#card-tags-deckidtags) (a card keeps the tags it already had); a tag that can't be set, for a card that couldn't be added, is noted in `warnings`. The file's `deck` name and format are not applied: the deck keeps its own.

**Errors** (besides the common ones): `400` invalid deck id, a missing or unreadable file, a quantity above 1000 on one line, more than 100000 copies in total over the whole file, or a Tamiyo file of kind `collection` or `storage` · `404` deck not found · `413` body over 10 MB.

**Expected line format:** `<quantity> <name> (<set code>) <collector number>[ *F*]`, e.g. `1 Sol Ring (SLD) 1011 *F*` — Moxfield's plain-text export (deck page → **More → Export → Plain Text**). `*E*`, etched, counts as foil, and collector numbers can contain dashes, like The List's `IMA-48`. Cards with two names (e.g. double-faced cards) keep both, separated by ` / `.

Moxfield tags at the end of a line, each after a `#`, are added to that card's [tags](#card-tags-deckidtags): `1 Academy Manufactor (BLC) 264 #acceleration #food generator` adds `acceleration` and `food generator` (a tag runs to the next `#` or the end of the line, and a leading `!` is dropped). They are merged with the tags the card already has; a tag the deck can't take (over 40 characters, more than 20 tags on a card) is reported in `warnings`.

A plain list works too, one `<quantity> <name>` per line (`4 Lightning Bolt`, `1x Sol Ring`, `1 Fire // Ice`), and both formats can be mixed. A line without a printing is resolved by name on Scryfall: any printing of that card in the collection can go in the deck, and the copies the collection lacks are added as pending cards in the printing Scryfall returns by default. A split or double-faced card can be written with its full name (` / ` or ` // `) or its front face only. Section headers, with or without a trailing `:` and in any case, are not cards: they choose the [board](#boards) of the lines below them. `Commander`, `Companion`, `Deck` and `Mainboard` mean `main` (the lines under `Commander` are also the deck's commanders, see above), `Sideboard` means `sideboard`, `Maybeboard` and `Considering` mean `considering`. Lines before any header go on `main`. Every format from [`GET /deck/:id/export`](#get-deckidexport) can be imported back. `POST /import/list` reads the same format, ignoring the sections and the tags.

### `POST /deck/:id/bulk-edit`

Replace a deck's content with a list: every card on the list ends up in the deck, every card not on it leaves the deck. Same request and line format as [`POST /deck/:id/import`](#post-deckidimport) (the `file` field, a text list; no Tamiyo file, no `commander_from_first_line`). Sending back the [`moxfield`](#get-deckidexport) export with `tags=true` changes nothing.

- Each line is matched against the deck's copies and pending cards on the same [board](#boards): a line with a printing matches that printing and finish, a plain line matches the card by name, any printing (foil only when the line says `*F*`). Lines with a printing are matched first.
- Copies of the deck that no line matches leave it: owned copies stay in the collection, pending ones are dropped. Removing a commander clears it; when it was the commander, the second commander takes its place. Moving a card to another board is a removal plus an addition.
- What the deck lacks is added as `POST /deck/:id/import` adds it: free owned copies first, pending cards for the rest. The additions never set a commander. Nothing is removed when Scryfall can't resolve the cards to add.
- The removals, the additions and the tag changes are applied in one transaction, and the deck's `updated` date is bumped once. On a failure the route returns the error alone, with no summary, and the deck, its pending cards, its commander slots and its tags stay as they were.
- Each card on the list gets exactly the tags its lines give (`#tag`, as in the import), no tag clearing its tags.

**Response `200 OK`** — the [import summary](#bulk-import), plus `cards_removed`, the copies that left the deck.

**Errors:** `400` invalid id, missing or unreadable file, a quantity above 1000 on one line, more than 100000 copies in total over the whole file · `404` deck not found · `413` body over 10 MB · `502` Scryfall unavailable

### `POST /deck/:id/switch-foil`

Switch cards of a deck to the other finish, without touching the collection. Body: `{ "card_ids": [12, 13], "pending_ids": [4], "foil": true }`: `card_ids` are the deck's owned copies (as in `GET /deck/:id/cards`), `pending_ids` its [pending cards](#pending-cards-deckidpending); either can be left out, not both.

Each listed copy or pending card that isn't already in that finish leaves the deck (an owned copy stays in the collection, as it is) and is replaced, on the same board, by copies of the same printing in that finish and with the same proxy state: your copies in no deck first, then ones another deck uses, and pending cards for whatever you don't own. Copies in a [storage locked](#storage) against the deck are never used. A pending card of 3 copies thus becomes the owned copies you have, plus a pending card for the rest. The commander stays the commander, owned when a copy was found.

**Response `200 OK`** — the [import summary](#bulk-import): `cards_linked` copies found in the collection, `cards_pending` copies left pending, `cards_removed` copies that left the deck. Cards already in that finish are ignored. The change is applied in one transaction, and the deck's updated date is bumped once: on a failure the route returns the error, with no summary, and the deck, its pending cards and its commander slots stay as they were.

**Errors:** `400` invalid id, `foil` missing, no id at all, or an id that isn't an owned copy or a pending card of this deck · `404` deck not found

### `POST /deck/:id/switch-proxy`

Switch cards of a deck between a real card and a proxy, without touching the collection. Body: `{ "card_ids": [12, 13], "pending_ids": [4], "proxy": true }`, with the same ids as [`switch-foil`](#post-deckidswitch-foil).

It works like `switch-foil`: each listed copy or pending card that isn't already in that proxy state leaves the deck (an owned copy stays in the collection, as it is) and is replaced, on the same board, by copies of the same printing and finish with that proxy state: your copies in no deck first, then ones another deck uses, and pending cards (with that `proxy` flag) for whatever you don't own. Each card keeps its finish, so a foil card switched to proxy looks for a foil proxy. Copies in a [storage locked](#storage) against the deck are never used. The commander stays the commander, owned when a copy was found.

**Response `200 OK`** — the [import summary](#bulk-import): `cards_linked` copies found in the collection, `cards_pending` copies left pending, `cards_removed` copies that left the deck. Cards already in that proxy state are ignored. The change is applied in one transaction, and the deck's updated date is bumped once: on a failure the route returns the error, with no summary, and the deck, its pending cards and its commander slots stay as they were.

**Errors:** `400` invalid id, `proxy` missing, no id at all, or an id that isn't an owned copy or a pending card of this deck · `404` deck not found

### `POST /deck/:id/split-printings`

Give each copy of a card in a deck its own printing and finish, without touching the collection. Body:

```json
{ "card_ids": [12, 13], "pending_ids": [4],
  "printings": [{ "scryfall_id": "…", "set_code": "tdm", "collector_number": "279", "foil": false }, …] }
```

`card_ids` are the deck's owned copies, `pending_ids` its [pending cards](#pending-cards-deckidpending); either can be left out, not both. They must all be the same card on the same [board](#boards), not the commander, and `printings` lists one entry per copy: one per owned copy plus the quantity of each pending card.

- Each wanted printing and finish first keeps a copy that already has it (an owned copy, then a pending one): those stay as they are.
- The copies left over leave the deck: an owned copy stays in the collection, as it is; a pending card loses those copies (and goes away at 0).
- The remaining printings are added as [`switch-foil`](#post-deckidswitch-foil) adds them, on the same board: your copies of that printing and finish in no deck first, then ones another deck uses, and pending cards for whatever you don't own. Copies in a [storage locked](#storage) against the deck are never used.

**Response `200 OK`** — the [import summary](#bulk-import): `cards_linked` copies found in the collection, `cards_pending` copies left pending, `cards_removed` copies that left the deck. Asking for the printings the copies already have changes nothing. The change is applied in one transaction, and the deck's updated date is bumped once: on a failure the route returns the error, with no summary, and the deck, its pending cards and its commander slots stay as they were.

**Errors:** `400` invalid id, no id at all, no printing or one without `scryfall_id`, an id that isn't an owned copy or a pending card of this deck, copies of several cards or boards, the commander among them, or not one printing per copy · `404` deck not found

---

## Bulk Export

Three routes export your collection: two as a CSV file in the same format the matching [Bulk Import](#bulk-import) route reads — so round-tripping a collection out and back in is a no-op. Both are plain `GET` requests (no body): the response is the CSV file itself, not JSON, served with `Content-Type: text/csv; charset=utf-8` and a `Content-Disposition: attachment; filename="..."` header so a browser or HTTP client downloads it directly.

Both export the whole collection by default. With the optional `storage_id` query parameter (`GET /export/manabox?storage_id=4`), only the cards in that storage are exported; there's no filtering by deck (see [`GET /deck/:id/export`](#get-deckidexport) for that). Every physical copy of the same printing (same name, set, collector number and foil status) is collapsed into a single CSV row with a quantity/count column, the reverse of how importing that same row expands it back into that many individual cards.

**Errors common to both**
- `400` — `storage_id` isn't a positive integer
- `401` — unauthenticated, like every other route under this section
- `404` — `storage_id` doesn't reference an existing storage for this account
- `500` — unexpected failure reading the collection

---

### Tamiyo format

Tamiyo's own file format: a JSON document that keeps everything the other formats lose (storages and their type, proxies, the exact printing, a deck's boards, commander and tags), so a collection, a storage or a deck can be exported and imported back, into the same account or another one. Every file starts with the format version and what it holds:

```json
{
  "tamiyo": 1,
  "kind": "collection",
  "exported_at": "2026-10-09T09:30:00Z",
  "storages": [{ "name": "Classeur bleu", "type": "binder" }],
  "cards": [
    { "name": "Sol Ring", "scryfall_id": "9d5e9a7b-3f4c-4a2e-8b1d-6c7f8a9b0c1d", "set_code": "sld", "collector_number": "1011",
      "foil": false, "proxy": false, "quantity": 2, "storage": "Classeur bleu" },
    { "name": "Duress", "scryfall_id": "1b3f2f0c-4a8e-4c3d-9f2a-7e5b6c8d9a1f", "set_code": "m19", "collector_number": "94",
      "foil": false, "proxy": false, "quantity": 1, "storage": null }
  ]
}
```

- `kind` is `collection` (the whole collection), `storage` (one storage) or `deck`.
- In a `collection` or `storage` file, each card entry is one printing, finish, proxy status and storage with its `quantity`. `storage` names one of the `storages`, or is `null` for a card in no storage.
- A `deck` file has a `deck` object (`name`, `format`) instead of `storages`. Its card entries carry a `board` (`main`, `sideboard` or `considering`) instead of `storage`, a `proxy` flag, and each commander's entry (two at most) has `"commander": true`. Owned and pending cards are merged: one entry per printing, finish, proxy status and board, each commander apart. `proxy` is optional on import: a file without it (exported before the flag existed) imports as real cards. It has a `tags` list (`[{ "name": "Sol Ring", "tags": ["Ramp"] }]`) when it was exported with its tags.
- `quantity` is between 1 and 1000. A file whose `tamiyo` version is newer than the API's is refused.

### `GET /export/manabox`

Exports the account's collection (or one storage) as a ManaBox-compatible CSV (`ManaBox_Collection_export.csv`), matching the columns `POST /import/manabox` reads: `Binder Name, Binder Type, Name, Set code, Scryfall ID, Collector number, Foil, Quantity`.

Cards are grouped by storage, since storage (`Binder Name`/`Binder Type`) is ManaBox's only organizing concept. A card with no storage (`storage_id: null`) is grouped under a synthetic `Unsorted` / `binder` bucket rather than being dropped, sorted after every real storage. A card's deck membership is tracked independently of storage in Tamiyo (see [Deck ↔ Card relationship](#deck--card-relationship)) and isn't reflected here — only a storage whose own `type` is `deckbox` is exported as `Binder Type: deck`, mirroring exactly how `POST /import/manabox` derives deck membership on the way in.

### `GET /export/moxfield/collection`

Exports the account's collection (or one storage) as a Moxfield-compatible "Export Collection" CSV, matching the columns `POST /import/moxfield/collection` reads: `Count, Name, Edition, Foil, Collector Number`. Moxfield's own format has no storage concept at all, so unlike the ManaBox export, cards are grouped across every storage (and unsorted cards) with no distinction — the only way to see a card's storage is via `GET /cards`, not this export.

### `GET /export/tamiyo`

Exports the account's collection, or one storage with `storage_id`, as a [Tamiyo file](#tamiyo-format) (`Tamiyo_Collection.json`, `Content-Type: application/json; charset=utf-8`): of kind `collection`, or `storage` with `storage_id`. Only the storages holding exported cards are listed (and the exported storage itself, even empty). `POST /import/tamiyo` reads it back.

### `GET /deck/:id/export`

Exports **one deck** — not the whole collection — as plain text (`Content-Type: text/plain; charset=utf-8`), served as a download, in the format chosen with the `format` query parameter:

| `format` | Content | Download name |
|---|---|---|
| `moxfield` (default) | One line per printing, `1 Sol Ring (SLD) 1011 *F*`, the format Moxfield's deck import reads. | `Deck_moxfield.txt` |
| `plain` | One line per card name, every printing added up, `4 Lightning Bolt`, the commander first. | `Deck_list.txt` |
| `arena` | MTG Arena's format: a `Commander` section with its commanders when it has one, then a `Deck` section, one line per card name. Split cards are written with ` // `. | `Deck_arena.txt` |
| `tamiyo` | A [Tamiyo file](#tamiyo-format) of kind `deck`, served as `application/json`. Add `tags=true` to include the deck's tags. | `Deck_tamiyo.json` |
| `cardmarket` | A list to paste in a [Cardmarket wants list](https://help.cardmarket.com/en/how-to-add-a-mtg-decklist-to-wants), see below. | `Deck_cardmarket.txt` |

`tags` (`true` or `false`, default `false`) applies to `tamiyo`, and to `moxfield`, where each line ends with the card's tags (`1 Sol Ring (sld) 1011 #Ramp`, as the import reads them). The next three paragraphs are about `moxfield`, `plain` and `arena`.

The sideboard follows the deck in a section of its own in every format: `SIDEBOARD:` in `moxfield`, `Sideboard` in `plain` and `arena`. The cards being considered come last, under `MAYBEBOARD:` in `moxfield` and `Maybeboard` in `plain`; `arena` leaves them out. Each section is written only when it has cards, after a blank line.

If the deck has a commander, it comes **first** in every format, on a line of its own with a quantity of 1, with the second commander right after it, so importing the file back (which treats the first line as the commander when asked) reconstructs the same commander. Other copies of a commander's card are listed with the rest of their board, and nothing else is marked as commander. Everything else is sorted alphabetically. `moxfield` has no proxy notion: proxies are added up with the real copies of their printing. Pending cards are included in every format, a pending commander first like an owned one. All three formats can be imported back with `POST /deck/:id/import`.

`cardmarket` lists the cards of the chosen [boards](#boards), owned and pending, one line per card name, `4 Dark Ritual`, sorted by name, with no sections and split cards written with ` // ` (copies of a card on several boards are added up). Four more parameters only apply to it:

- `boards`, a comma-separated list of `main`, `sideboard` and `considering` (default `main,sideboard`).
- `pending=true` (default `false`) only lists the pending cards, the ones still missing from the collection.
- `printings=true` (default `false`) adds the expansion's name, `2 Dark Confidant (Modern Masters)`, one line per card and expansion. Expansion names are [Scryfall](https://scryfall.com/sets)'s, fetched once a day, and Cardmarket may name some expansions differently: it skips the lines it can't match. A card whose set Scryfall doesn't know is written without one. Finishes and Cardmarket's versions (`V.1`) aren't written.
- `basic_lands=false` (default `true`) leaves out the basic lands: the five basics, Wastes and their snow-covered versions.

**Errors:** `400` `:id` is not a UUID, `format` is unknown, `tags`, `pending`, `printings` or `basic_lands` isn't a boolean, or `boards` lists an unknown board · `401` unauthenticated · `404` deck not found · `502` Scryfall unreachable, with `format=cardmarket&printings=true` only

---

## Error reference

All error responses share the same shape:
```json
{ "error": "human-readable message" }
```

| Status | Meaning |
|---|---|
| `400 Bad Request` | Malformed input: invalid id, invalid JSON body, failed field validation, or a referenced resource ID (`storage_id`, `commander_id`) doesn't exist — including when that ID belongs to another account. |
| `401 Unauthorized` | Missing/malformed `Authorization` header, invalid or expired access token, invalid/expired/reused refresh token, invalid/expired/used password-reset token, incorrect `current_password`, or (on `/auth/login`) wrong email/password. |
| `404 Not Found` | The resource identified by the URL doesn't exist for the authenticated account. A resource that exists but belongs to another account also returns `404`, not `403` — this avoids confirming that an ID exists at all. |
| `409 Conflict` | Email already registered (`/auth/register`). |
| `413 Request Entity Too Large` | The request body is over 10 MB, on any route (see [request size](#request-size)). Body: `{"error": "request body too large"}`; the import routes answer `{"error": "the uploaded file is too large (10 MB maximum)"}`. |
| `429 Too Many Requests` | Rate limit exceeded on an auth route (sign-in or email-link budget, see [rate limiting](#rate-limiting)). |
| `500 Internal Server Error` | Unexpected failure (database unreachable, etc). |
| `502 Bad Gateway` | A bulk import (see [Bulk Import](#bulk-import)) couldn't reach or parse a response from the Scryfall API. Body: `{"error": "could not resolve cards against scryfall"}`. |
| `503 Service Unavailable` | Card effects have not been downloaded yet ([`GET /effects/:oracle_id`](#get-effectsoracle_id)). |

### Validation rules summary

| Field | Rule |
|---|---|
| `scryfall_id` | Must be a valid UUID |
| `collector_number` | Must be an integer > 0 |
| `storage_id` (on cards) | Must reference an existing storage row, if provided |
| `commander_id` (on decks) | Must reference an existing card row, if provided |
| `password` (register) / `new_password` | Minimum 8 characters, maximum 72 bytes (UTF-8, accented characters count for 2) |
| `refresh_token` | Single-use; reuse after rotation ends only that token's session |
