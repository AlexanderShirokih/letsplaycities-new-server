package game

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const fixturesDir = "../../testdata/protocol"

func readFixture(t *testing.T, name string) []byte {
	t.Helper()

	b, err := os.ReadFile(filepath.Join(fixturesDir, name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return b
}

func toMap(t *testing.T, b []byte) map[string]any {
	t.Helper()

	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal %s: %v", b, err)
	}

	return m
}

func fixtureNames(t *testing.T, prefix string) []string {
	t.Helper()

	files, err := filepath.Glob(filepath.Join(fixturesDir, prefix+"-*.json"))
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(files))
	for _, f := range files {
		base := filepath.Base(f)
		names = append(names, strings.TrimSuffix(strings.TrimPrefix(base, prefix+"-"), ".json"))
	}

	return names
}

func TestServerFixtures(t *testing.T) {
	avatar := "3f7a9c1be2d84a55"
	built := map[string][]byte{
		"welcome": Welcome(UserView{
			ID: 14397, Name: "Мария", AvatarHash: &avatar,
			Provider: "google", LastSeenAt: 1762560000000,
		}),
		"queued":       Queued(),
		"inviteStatus": InviteStatus(12407, InviteSent),
		"match": Match(58231, Opponent{
			ID: 12408, Name: "Дмитрий", Friendship: FriendshipFriends,
		}, true, 92),
		"word":     Word(14397, "Архангельск", WordAccepted),
		"chat":     Chat(12408, "Хороший ход!"),
		"gameOver": GameOver(ReasonTimeout, 12408, 17, 412),
		"error":    Error(ErrCodeBadMessage),

		"welcome-route": WelcomeWith(UserView{
			ID: 14397, Name: "Мария", AvatarHash: &avatar,
			Provider: "google", LastSeenAt: 1762560000000,
		}, []string{FeatureRoute}),
		"waiting": Waiting([]WaitingPlayer{{ID: 12408, Name: "Дмитрий", Variant: VariantClassic}}),
		"match-route": MatchRoute(58231, Opponent{
			ID: 12408, Name: "Дмитрий", Friendship: FriendshipFriends,
		}, true, 92, 15),
		"word-route": WordKm(14397, "Архангельск", 634),
		"skip":       Skip(12408),
		"gameOver-route": GameOverRoute(ReasonRouteCompleted, 12408, 26, 1204,
			map[int64]int{14397: 11350, 12408: 9120}),
	}

	names := fixtureNames(t, "server")
	if len(names) != len(built) {
		t.Fatalf("fixtures %v, constructors %d", names, len(built))
	}

	for _, name := range names {
		got, ok := built[name]
		if !ok {
			t.Errorf("no constructor for fixture server-%s", name)

			continue
		}

		want := toMap(t, readFixture(t, "server-"+name+".json"))
		if !reflect.DeepEqual(toMap(t, got), want) {
			t.Errorf("server-%s: got %s, want %v", name, got, want)
		}

		typ, _, _ := strings.Cut(name, "-")
		if !bytes.HasPrefix(got, []byte(`{"type":"`+typ+`"`)) {
			t.Errorf("server-%s: type is not the first key: %s", name, got)
		}
	}
}

func TestClientFixtures(t *testing.T) {
	names := fixtureNames(t, "client")

	plain := 0

	for _, name := range names {
		if !strings.Contains(name, "-") {
			plain++
		}
	}

	if plain != len(clientTypes) {
		t.Fatalf("fixtures %v, client types %d", names, len(clientTypes))
	}

	for _, name := range names {
		typ, _, _ := strings.Cut(name, "-")

		msg, err := DecodeClient(readFixture(t, "client-"+name+".json"))
		if err != nil {
			t.Errorf("client-%s: %v", name, err)

			continue
		}

		if msg.Type != typ {
			t.Errorf("client-%s: type %q", name, msg.Type)
		}
	}
}

func TestDecodeClientFields(t *testing.T) {
	msg, err := DecodeClient(readFixture(t, "client-hello.json"))
	if err != nil {
		t.Fatal(err)
	}

	want := ClientMsg{Type: TypeHello, Protocol: 1, Client: "lps-flutter/2.0.0", Name: "Александр"}
	if !reflect.DeepEqual(msg, want) {
		t.Errorf("got %+v, want %+v", msg, want)
	}
}

func TestDecodeRouteFields(t *testing.T) {
	hello, err := DecodeClient(readFixture(t, "client-hello-route.json"))
	if err != nil || !reflect.DeepEqual(hello.Features, []string{FeatureRoute}) {
		t.Errorf("hello: %+v, %v", hello, err)
	}

	find, err := DecodeClient(readFixture(t, "client-find-route.json"))
	if err != nil || find.Variant != VariantRoute {
		t.Errorf("find: %+v, %v", find, err)
	}
}

func TestWaitingEmptyListIsNotNull(t *testing.T) {
	if got := string(Waiting(nil)); got != `{"type":"waiting","players":[]}` {
		t.Errorf("got %s", got)
	}
}

func TestOldMessagesCarryNoRouteFields(t *testing.T) {
	for name, b := range map[string][]byte{
		"welcome":  Welcome(UserView{ID: 1}),
		"match":    Match(1, Opponent{ID: 2}, true, 92),
		"word":     Word(1, "a", WordAccepted),
		"gameOver": GameOver(ReasonTimeout, 1, 2, 3),
	} {
		for _, k := range []string{"features", "variant", "movesPerPlayer", "km"} {
			if _, ok := toMap(t, b)[k]; ok {
				t.Errorf("%s has %s: %s", name, k, b)
			}
		}
	}
}

func TestDecodeBadMessage(t *testing.T) {
	for _, in := range []string{"{", `{"type":"fly"}`, `{}`, `{"type":""}`, `[]`, ``} {
		_, err := DecodeClient([]byte(in))
		if !errors.Is(err, ErrBadMessage) {
			t.Errorf("DecodeClient(%q) error = %v, want ErrBadMessage", in, err)
		}
	}
}

func TestWelcomeUserShape(t *testing.T) {
	m := toMap(t, Welcome(UserView{ID: 1, Name: "a"}))

	user, _ := m["user"].(map[string]any)
	if v, ok := user["avatarHash"]; !ok || v != nil {
		t.Errorf("user.avatarHash = %v (present %v), want null", v, ok)
	}

	// welcome.user has the REST user shape: every field is present.
	for _, k := range []string{"provider", "lastSeenAt"} {
		if _, ok := user[k]; !ok {
			t.Errorf("user.%s missing", k)
		}
	}
}
