package game

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Message types. Client and server share the names "word" and "chat".
const (
	TypeHello       = "hello"
	TypeFind        = "find"
	TypeInvite      = "invite"
	TypeInviteReply = "inviteReply"
	TypeCancel      = "cancel"
	TypeWord        = "word"
	TypeChat        = "chat"
	TypeLeave       = "leave"

	TypeWelcome      = "welcome"
	TypeQueued       = "queued"
	TypeInviteStatus = "inviteStatus"
	TypeMatch        = "match"
	TypeGameOver     = "gameOver"
	TypeError        = "error"

	// TypeWaiting and TypeSkip exist only for clients with the route feature.
	TypeWaiting = "waiting"
	TypeSkip    = "skip"
)

// Game variants and the feature that lets a client play Route.
const (
	VariantClassic = "classic"
	VariantRoute   = "route"

	FeatureRoute = "route"
)

// Word statuses.
const (
	WordAccepted    = "accepted"
	WordAlreadyUsed = "alreadyUsed"
	WordUnknown     = "unknown"
	WordWrongLetter = "wrongLetter"
	WordNotYourTurn = "notYourTurn"
)

// Game-over reasons.
const (
	ReasonTimeout      = "timeout"
	ReasonOpponentLeft = "opponentLeft"
	ReasonSurrender    = "surrender"

	// ReasonRouteCompleted ends a Route game after the last move.
	ReasonRouteCompleted = "routeCompleted"
)

// Invite statuses.
const (
	InviteSent       = "sent"
	InviteDeclined   = "declined"
	InviteBusy       = "busy"
	InviteOffline    = "offline"
	InviteNotFriends = "notFriends"
	InviteBlocked    = "blocked"
	InviteExpired    = "expired"

	// InviteOutdated tells a Route inviter that the invitee's app cannot play Route.
	InviteOutdated = "outdated"
)

// Friendship values, as in REST /v1/users/{id}.
const (
	FriendshipNone     = "none"
	FriendshipFriends  = "friends"
	FriendshipIncoming = "incoming"
	FriendshipOutgoing = "outgoing"
)

// Error codes.
const (
	ErrCodeBadMessage          = "bad_message"
	ErrCodeHelloRequired       = "hello_required"
	ErrCodeInvalidState        = "invalid_state"
	ErrCodeUnsupportedProtocol = "unsupported_protocol"
	ErrCodeReplaced            = "replaced"
	ErrCodeRateLimited         = "rate_limited"
)

// ErrBadMessage is returned by DecodeClient for malformed JSON and for a
// missing or unknown message type.
var ErrBadMessage = errors.New("bad message")

var clientTypes = map[string]struct{}{
	TypeHello:       {},
	TypeFind:        {},
	TypeInvite:      {},
	TypeInviteReply: {},
	TypeCancel:      {},
	TypeWord:        {},
	TypeChat:        {},
	TypeLeave:       {},
}

// ClientMsg is any message sent by a client. Which fields are meaningful
// depends on Type; the hub validates them.
type ClientMsg struct {
	Type     string `json:"type"`
	Protocol int    `json:"protocol,omitempty"`
	Client   string `json:"client,omitempty"`
	Name     string `json:"name,omitempty"`
	UserID   int64  `json:"userId,omitempty"`
	Accept   bool   `json:"accept,omitempty"`
	Text     string `json:"text,omitempty"`

	// Features is sent in hello; Variant in find and invite. An empty Variant is classic.
	Features []string `json:"features,omitempty"`
	Variant  string   `json:"variant,omitempty"`
}

// DecodeClient parses a client frame. It only checks that the frame is a
// JSON object with a known type.
func DecodeClient(b []byte) (ClientMsg, error) {
	var m ClientMsg

	if err := json.Unmarshal(b, &m); err != nil {
		return ClientMsg{}, fmt.Errorf("%w: %w", ErrBadMessage, err)
	}

	if _, ok := clientTypes[m.Type]; !ok {
		return ClientMsg{}, fmt.Errorf("%w: unknown type %q", ErrBadMessage, m.Type)
	}

	return m, nil
}

// UserView is the public profile of a user, the same object as the REST
// user. AvatarHash is null when the user has no avatar.
type UserView struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	AvatarHash *string `json:"avatarHash"`
	Provider   string  `json:"provider"`
	LastSeenAt int64   `json:"lastSeenAt"`
}

// Opponent describes the other player in a match. Friendship is one of the
// Friendship* constants.
type Opponent struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	AvatarHash *string `json:"avatarHash"`
	Friendship string  `json:"friendship"`
}

// WaitingPlayer is a person waiting for a game in another variant.
type WaitingPlayer struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	AvatarHash *string `json:"avatarHash"`
	Variant    string  `json:"variant"`
}

// Server messages. The Type field comes first so that "type" is the first
// key of every encoded frame.
type (
	welcomeMsg struct {
		Type string   `json:"type"`
		User UserView `json:"user"`

		Features []string `json:"features,omitempty"`
	}

	typeOnlyMsg struct {
		Type string `json:"type"`
	}

	inviteStatusMsg struct {
		Type   string `json:"type"`
		UserID int64  `json:"userId"`
		Status string `json:"status"`
	}

	matchMsg struct {
		Type        string   `json:"type"`
		GameID      int64    `json:"gameId"`
		Opponent    Opponent `json:"opponent"`
		YouStart    bool     `json:"youStart"`
		MoveTimeSec int      `json:"moveTimeSec"`

		Variant        string `json:"variant,omitempty"`
		MovesPerPlayer int    `json:"movesPerPlayer,omitempty"`
	}

	textMsg struct {
		Type   string `json:"type"`
		By     int64  `json:"by"`
		Text   string `json:"text"`
		Status string `json:"status,omitempty"`
		Km     *int   `json:"km,omitempty"`
	}

	skipMsg struct {
		Type string `json:"type"`
		By   int64  `json:"by"`
	}

	waitingMsg struct {
		Type    string          `json:"type"`
		Players []WaitingPlayer `json:"players"`
	}

	gameOverMsg struct {
		Type        string `json:"type"`
		Reason      string `json:"reason"`
		Loser       int64  `json:"loser"`
		Words       int    `json:"words"`
		DurationSec int    `json:"durationSec"`

		Km map[int64]int `json:"km,omitempty"`
	}

	errorMsg struct {
		Type string `json:"type"`
		Code string `json:"code"`
	}
)

// encode marshals a server message. The message types above contain only
// strings and numbers, so marshaling cannot fail.
func encode(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("game: encode %T: %v", v, err))
	}

	return b
}

// Welcome is sent after a successful hello.
func Welcome(u UserView) []byte {
	return encode(welcomeMsg{Type: TypeWelcome, User: u})
}

// Queued confirms that the player entered the matchmaking queue.
func Queued() []byte {
	return encode(typeOnlyMsg{Type: TypeQueued})
}

// InviteStatus reports the state of an invitation concerning userID.
func InviteStatus(userID int64, status string) []byte {
	return encode(inviteStatusMsg{Type: TypeInviteStatus, UserID: userID, Status: status})
}

// Match announces a created game.
func Match(gameID int64, opp Opponent, youStart bool, moveTimeSec int) []byte {
	m := matchMsg{Type: TypeMatch, GameID: gameID, Opponent: opp, YouStart: youStart, MoveTimeSec: moveTimeSec}

	return encode(m)
}

// Word reports a move made by player by and the verdict on it.
func Word(by int64, text, status string) []byte {
	return encode(textMsg{Type: TypeWord, By: by, Text: text, Status: status})
}

// Chat delivers a chat message written by player by.
func Chat(by int64, text string) []byte {
	return encode(textMsg{Type: TypeChat, By: by, Text: text})
}

// GameOver ends the game.
func GameOver(reason string, loser int64, words, durationSec int) []byte {
	return encode(gameOverMsg{
		Type: TypeGameOver, Reason: reason, Loser: loser,
		Words: words, DurationSec: durationSec,
	})
}

// Error reports a protocol error with a machine-readable code.
func Error(code string) []byte {
	return encode(errorMsg{Type: TypeError, Code: code})
}

// WelcomeWith is Welcome with the features the server offers.
func WelcomeWith(u UserView, features []string) []byte {
	return encode(welcomeMsg{Type: TypeWelcome, User: u, Features: features})
}

// MatchRoute announces a created Route game.
func MatchRoute(gameID int64, opp Opponent, youStart bool, moveTimeSec, movesPerPlayer int) []byte {
	return encode(matchMsg{
		Type: TypeMatch, GameID: gameID, Opponent: opp, YouStart: youStart, MoveTimeSec: moveTimeSec,
		Variant: VariantRoute, MovesPerPlayer: movesPerPlayer,
	})
}

// WordKm reports an accepted move of a Route game with the kilometers it brought.
func WordKm(by int64, text string, km int) []byte {
	return encode(textMsg{Type: TypeWord, By: by, Text: text, Status: WordAccepted, Km: &km})
}

// Skip reports that the move of player by was skipped on timeout.
func Skip(by int64) []byte {
	return encode(skipMsg{Type: TypeSkip, By: by})
}

// Waiting lists the people waiting in other variants. players may be empty.
func Waiting(players []WaitingPlayer) []byte {
	if players == nil {
		players = []WaitingPlayer{}
	}

	return encode(waitingMsg{Type: TypeWaiting, Players: players})
}

// GameOverRoute ends a Route game; loser 0 is a draw. km is the score of every player.
func GameOverRoute(reason string, loser int64, words, durationSec int, km map[int64]int) []byte {
	return encode(gameOverMsg{
		Type: TypeGameOver, Reason: reason, Loser: loser,
		Words: words, DurationSec: durationSec, Km: km,
	})
}
