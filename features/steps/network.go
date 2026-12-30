package steps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/cucumber/godog"
	"github.com/jackc/pgx/v5"
)

func (w *Suite) registerNetworkSteps(ctx *godog.ScenarioContext) {
	// Player setup and fixture data.
	ctx.Step(`^"([^"]*)" is connected as "([^"]*)" and ready for game "([^"]*)"$`, w.GivenPlayerIsConnectedAndReady)
	ctx.Step(`^"([^"]*)" are joined in a lobby$`, w.areJoinedInLobby)
	ctx.Step(`^"([^"]*)" are joined in a lobby for game "([^"]*)"$`, w.playersAreJoinedInLobbyForGame)
	ctx.Step(`^these lobbies exist:$`, w.GivenTheseLobbiesExist)
	ctx.Step(`^these peers exist:$`, w.GivenThesePeersExist)

	// Lobby lifecycle.
	ctx.Step(`^"([^"]*)" joins or creates a lobby with these settings:$`, w.WhenPlayerJoinsOrCreates)
	ctx.Step(`^"([^"]*)" join or create simultaneously with a maximum of (\d+) players$`, w.WhenPlayersJoinOrCreate)
	ctx.Step(`^"([^"]*)" receives connected events for "([^"]*)" and "([^"]*)" in either order$`, w.ThenPlayerReceivesConnections)
	ctx.Step(`^"([^"]*)" should see (\d+) players online and (\d+) in a lobby(?: matching '([^']*)')?$`, w.ThenPlayerSeesCounts)
	ctx.Step(`^"([^"]*)" creates a network for game "([^"]*)"$`, w.WhenPlayerCreatesNetworkForGame)
	ctx.Step(`^"([^"]*)" creates a lobby$`, w.WhenPlayerCreatesLobby)
	ctx.Step(`^"([^"]*)" creates a lobby with these settings:$`, w.WhenPlayerCreatesLobbyWithSettings)
	ctx.Step(`^"([^"]*)" connects to the lobby "([^"]*)"$`, w.WhenPlayerConnectsToLobby)
	ctx.Step(`^"([^"]*)" connects to the lobby "([^"]*)" with the password "([^"]*)"$`, w.joinLobby)
	ctx.Step(`^"([^"]*)" tries to connect to the lobby "([^"]*)" with the password "([^"]*)"$`, w.tryJoinLobbyWithPassword)
	ctx.Step(`^"([^"]*)" tries to connect to the lobby "([^"]*)" without a password$`, w.WhenPlayerTriesToConnectToLobbyWithoutPassword)
	ctx.Step(`^"([^"]*)" leaves the lobby$`, w.WhenPlayerLeavesLobby)
	ctx.Step(`^"([^"]*)" updates the lobby with these settings:$`, w.WhenPlayerUpdatesLobbyWithSettings)
	ctx.Step(`^"([^"]*)" fails to update the lobby with these settings:$`, w.WhenPlayerFailsToUpdateLobbyWithSettings)

	// Lobby discovery.
	ctx.Step(`^"([^"]*)" requests lobbies with:$`, w.WhenPlayerRequestsLobbiesWith)
	ctx.Step(`^"([^"]*)" requests sorted lobbies with:$`, w.WhenPlayerRequestsSortedLobbies)
	ctx.Step(`^"([^"]*)" should receive (\d+) lobbies$`, w.ThenPlayerShouldReceiveLobbies)
	ctx.Step(`^"([^"]*)" should have received only these lobbies( in order)?:$`, w.assertLobbies)

	// Network messaging and connectivity.
	ctx.Step(`^"([^"]*)" boardcasts "([^"]*)" over the reliable channel$`, w.WhenPlayerBroadcastsOverReliableChannel)
	ctx.Step(`^"([^"]*)" disconnects$`, w.WhenPlayerDisconnects)
	ctx.Step(`^"([^"]*)" disconnected from the signaling server$`, w.WhenPlayerDisconnectsFromSignalingServer)
	ctx.Step(`^"([^"]*)" stays disconnected from the signaling server$`, w.WhenPlayerStaysDisconnectedFromSignalingServer)
	ctx.Step(`^"([^"]*)" reconnects to the signaling server$`, w.WhenPlayerReconnectsToSignalingServer)
	ctx.Step(`^the websocket of "([^"]*)" is reconnected$`, w.WhenPlayerWebsocketIsReconnected)

	// Network events and peer state.
	ctx.Step(`^"([^"]*)" receives the network event "([^"]*)"$`, w.ThenPlayerReceivesNetworkEvent)
	ctx.Step(`^"([^"]*)" receives the network event "([^"]*)" with the argument "([^"]*)"$`, w.ThenPlayerReceivesNetworkEventWithArgument)
	ctx.Step(`^"([^"]*)" receives the network event "([^"]*)" with the arguments "([^"]*)", "([^"]*)" and "([^"]*)"$`, w.ThenPlayerReceivesNetworkEventWithArguments)
	ctx.Step(`^"([^"]*)" receives the network event "([^"]*)" with the arguments:$`, w.ThenPlayerReceivesNetworkEventWithArgumentList)
	ctx.Step(`^"([^"]*)" has recieved the peer ID "([^"]*)"$`, w.ThenPlayerHasPeerID)
	ctx.Step(`^"([^"]*)" has not seen any "([^"]*)" event$`, w.ThenPlayerHasNotSeenAnyEvent)
	ctx.Step(`^"([^"]*)" has not seen a new "([^"]*)" event$`, w.ThenPlayerHasNotSeenNewEvent)

	// Leadership.
	ctx.Step(`^"([^"]*)" and "([^"]*)" agree on which of them became leader$`, w.ThenPlayersAgreeOnLeader)
	ctx.Step(`^"([^"]*)" is the leader of the lobby$`, w.ThenPlayerIsLeader)
	ctx.Step(`^"([^"]*)" becomes the leader of the lobby$`, w.ThenPlayerBecomesLeader)

	// Failure assertions.
	ctx.Step(`^the latest error for "([^"]*)" is "([^"]*)"$`, w.ThenLatestErrorForPlayerIs)
	ctx.Step(`^"([^"]*)" failed to join the lobby$`, w.ThenPlayerFailedToJoinLobby)
}

func (w *Suite) GivenPlayerIsConnectedAndReady(playerName, peerID, gameID string) error {
	player, err := w.createPlayer(playerName, gameID)
	if err != nil {
		return err
	}

	if err := player.waitForEvent("ready", nil, true); err != nil {
		return err
	}
	return w.ThenPlayerHasPeerID(playerName, peerID)
}

func (w *Suite) GivenTheseLobbiesExist(ctx context.Context, table *godog.Table) error {
	return w.insertRows(ctx, "lobbies", table)
}

func (w *Suite) GivenThesePeersExist(ctx context.Context, table *godog.Table) error {
	return w.insertRows(ctx, "peers", table)
}

func (w *Suite) WhenPlayerCreatesNetworkForGame(playerName, gameID string) error {
	_, err := w.createPlayer(playerName, gameID)
	return err
}

func (w *Suite) WhenPlayerCreatesLobby(name string) error {
	return w.call(name, "createLobby")
}

func (w *Suite) WhenPlayerCreatesLobbyWithSettings(name string, doc *godog.DocString) error {
	return w.call(name, "createLobby", json.RawMessage(doc.Content))
}

func (w *Suite) WhenPlayerJoinsOrCreates(name string, doc *godog.DocString) error {
	return w.call(name, "joinOrCreate", json.RawMessage(doc.Content))
}

func (w *Suite) WhenPlayersJoinOrCreate(raw string, maxPlayers int) error {
	names := splitPlayerNames(raw)
	errs := make([]error, len(names))

	var wg sync.WaitGroup
	for i, name := range names {
		wg.Go(func() {
			errs[i] = w.call(name, "joinOrCreate", map[string]int{"maxPlayers": maxPlayers})
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (w *Suite) ThenPlayerReceivesConnections(name, first, second string) error {
	player, err := w.player(name)
	if err != nil {
		return err
	}

	expected := map[string]bool{}
	for _, peerName := range []string{first, second} {
		peer, err := w.player(peerName)
		if err != nil {
			return err
		}
		id, err := peer.networkID()
		if err != nil {
			return err
		}
		expected["[Peer: "+id+"]"] = true
	}

	for range 2 {
		var event struct {
			EventPayload []string
		}
		if err := player.page.CallJSON("waitForEvent", &event, "connected"); err != nil {
			return err
		}
		if len(event.EventPayload) == 0 || !expected[event.EventPayload[0]] {
			return fmt.Errorf("unexpected connection %v, waiting for %v", event.EventPayload, expected)
		}
		delete(expected, event.EventPayload[0])
	}
	return nil
}

func (w *Suite) ThenPlayerSeesCounts(name string, online, inLobby int, raw string) error {
	player, err := w.player(name)
	if err != nil {
		return err
	}

	var filter any
	if raw != "" {
		filter = json.RawMessage(raw)
	}

	var counts map[string]any
	if err := player.page.CallJSON("getPlayerCounts", &counts, filter); err != nil {
		return err
	}

	if len(counts) != 2 || counts["online"] != float64(online) || counts["inLobby"] != float64(inLobby) {
		return fmt.Errorf("expected exactly online=%d and inLobby=%d, got %v", online, inLobby, counts)
	}
	return nil
}

func (w *Suite) WhenPlayerConnectsToLobby(playerName, lobbyCode string) error {
	return w.call(playerName, "joinLobby", lobbyCode)
}

func (w *Suite) WhenPlayerTriesToConnectToLobbyWithoutPassword(playerName, lobbyCode string) error {
	return w.tryJoinLobby(playerName, lobbyCode)
}

// WhenPlayerBroadcastsOverReliableChannel sends a message through the reliable channel.
func (w *Suite) WhenPlayerBroadcastsOverReliableChannel(playerName, message string) error {
	return w.call(playerName, "broadcast", "reliable", message)
}

// WhenPlayerDisconnects closes the player's netlib network.
func (w *Suite) WhenPlayerDisconnects(playerName string) error {
	return w.call(playerName, "closeNetwork", true)
}

// WhenPlayerLeavesLobby asks the player's network to leave its current lobby.
func (w *Suite) WhenPlayerLeavesLobby(playerName string) error {
	return w.call(playerName, "leaveLobby")
}

func (w *Suite) WhenPlayerRequestsLobbiesWith(playerName string, doc *godog.DocString) error {
	return w.requestLobbies(playerName, json.RawMessage(doc.Content))
}

func (w *Suite) WhenPlayerRequestsSortedLobbies(playerName string, table *godog.Table) error {
	args := rowsHash(table)
	limit, err := strconv.Atoi(args["limit"])
	if err != nil {
		return err
	}
	return w.requestLobbies(playerName, json.RawMessage(args["filter"]), json.RawMessage(args["sort"]), limit)
}

func (w *Suite) ThenPlayerReceivesNetworkEvent(playerName, eventName string) error {
	return w.waitForEvent(playerName, eventName, nil)
}

func (w *Suite) ThenPlayerReceivesNetworkEventWithArgument(playerName, eventName, arg string) error {
	return w.waitForEvent(playerName, eventName, []any{arg})
}

func (w *Suite) ThenPlayerReceivesNetworkEventWithArguments(playerName, eventName, arg0, arg1, arg2 string) error {
	return w.waitForEvent(playerName, eventName, []any{arg0, arg1, arg2})
}

// ThenPlayerReceivesNetworkEventWithArgumentList waits for an event with JSON arguments.
func (w *Suite) ThenPlayerReceivesNetworkEventWithArgumentList(playerName, eventName string, doc *godog.DocString) error {
	var args []any
	if err := json.Unmarshal([]byte(doc.Content), &args); err != nil {
		return fmt.Errorf("expected event arguments to be a JSON array: %w", err)
	}
	return w.waitForEvent(playerName, eventName, args)
}

func (w *Suite) ThenPlayerHasPeerID(playerName, peerID string) error {
	player, err := w.player(playerName)
	if err != nil {
		return err
	}

	id, err := player.networkID()
	if err != nil {
		return err
	}
	if id != peerID {
		return fmt.Errorf("expected peer ID %s but got %s", peerID, id)
	}
	return nil
}

// ThenPlayerShouldReceiveLobbies asserts the last lobby discovery count.
func (w *Suite) ThenPlayerShouldReceiveLobbies(playerName string, expected int) error {
	player, err := w.player(playerName)
	if err != nil {
		return err
	}

	got := len(player.lobbies)
	if got != expected {
		return fmt.Errorf("expected %d lobbies but got %d", expected, got)
	}
	return nil
}

func (w *Suite) ThenPlayerHasNotSeenAnyEvent(playerName, eventName string) error {
	return w.assertNoEvent(playerName, eventName, false)
}

func (w *Suite) ThenPlayerHasNotSeenNewEvent(playerName, eventName string) error {
	return w.assertNoEvent(playerName, eventName, true)
}

// WhenPlayerDisconnectsFromSignalingServer closes only the signaling websocket.
func (w *Suite) WhenPlayerDisconnectsFromSignalingServer(playerName string) error {
	return w.call(playerName, "closeSignaling")
}

// WhenPlayerStaysDisconnectedFromSignalingServer closes the signaling websocket without reconnecting.
func (w *Suite) WhenPlayerStaysDisconnectedFromSignalingServer(playerName string) error {
	return w.call(playerName, "pauseSignaling")
}

// WhenPlayerReconnectsToSignalingServer ends an earlier "stays disconnected" step.
func (w *Suite) WhenPlayerReconnectsToSignalingServer(playerName string) error {
	return w.call(playerName, "resumeSignaling")
}

// WhenPlayerWebsocketIsReconnected forces the browser fixture to reconnect signaling.
func (w *Suite) WhenPlayerWebsocketIsReconnected(playerName string) error {
	return w.call(playerName, "forceReconnectSignaling")
}

func (w *Suite) ThenPlayersAgreeOnLeader(first, second string) error {
	var leader string
	eligible := false
	for _, name := range []string{first, second} {
		player, err := w.player(name)
		if err != nil {
			return err
		}

		var event recordedEvent
		if err := player.page.CallJSON("waitForEvent", &event, "leader"); err != nil {
			return err
		}
		current, err := player.currentLeader()
		if err != nil {
			return err
		}

		if current == "" || len(event.EventPayload) != 1 || event.EventPayload[0] != current {
			return fmt.Errorf("%s received leader event %v but reports leader %q", name, event.EventPayload, current)
		}
		if leader != "" && leader != current {
			return fmt.Errorf("%s reports leader %q, %s reports %q", first, leader, second, current)
		}
		leader = current

		id, err := player.networkID()
		if err != nil {
			return err
		}
		eligible = eligible || current == id
	}

	if !eligible {
		return fmt.Errorf("leader %q is neither %s nor %s", leader, first, second)
	}
	return nil
}

func (w *Suite) ThenPlayerIsLeader(playerName string) error {
	player, err := w.player(playerName)
	if err != nil {
		return err
	}

	leader, err := player.currentLeader()
	if err != nil {
		return err
	}
	id, err := player.networkID()
	if err != nil {
		return err
	}

	if leader != id {
		return fmt.Errorf("player is not the leader")
	}
	return nil
}

func (w *Suite) ThenPlayerBecomesLeader(playerName string) error {
	player, err := w.player(playerName)
	if err != nil {
		return err
	}

	id, err := player.networkID()
	if err != nil {
		return err
	}

	if err := player.waitForEvent("leader", []any{id}, false); err != nil {
		return err
	}
	return w.ThenPlayerIsLeader(playerName)
}

func (w *Suite) WhenPlayerUpdatesLobbyWithSettings(playerName string, doc *godog.DocString) error {
	return w.updateLobby(playerName, doc.Content, false)
}

func (w *Suite) WhenPlayerFailsToUpdateLobbyWithSettings(playerName string, doc *godog.DocString) error {
	return w.updateLobby(playerName, doc.Content, true)
}

// ThenLatestErrorForPlayerIs asserts the last recorded non-throwing browser error.
func (w *Suite) ThenLatestErrorForPlayerIs(playerName, message string) error {
	player, err := w.player(playerName)
	if err != nil {
		return err
	}

	got := player.lastError
	if got == "" {
		return fmt.Errorf("no error thrown")
	}
	if got != message {
		return fmt.Errorf("expected error to be %q but got %q", message, got)
	}
	return nil
}

// ThenPlayerFailedToJoinLobby asserts that a failed join left the player lobbyless.
func (w *Suite) ThenPlayerFailedToJoinLobby(playerName string) error {
	player, err := w.player(playerName)
	if err != nil {
		return err
	}

	lobby, err := player.currentLobby()
	if err != nil {
		return err
	}
	if lobby != "" {
		return fmt.Errorf("player is in lobby %s", lobby)
	}
	return nil
}

// areJoinedInLobby has the first player create a lobby and all others join it.
func (w *Suite) areJoinedInLobby(playerNamesRaw string) error {
	playerNames := splitPlayerNames(playerNamesRaw)
	if len(playerNames) < 2 {
		return fmt.Errorf("need at least 2 players to join a lobby")
	}

	first, err := w.player(playerNames[0])
	if err != nil {
		return err
	}

	lobby, err := first.page.CallString("createLobby")
	if err != nil {
		return err
	}
	if err := first.waitForEvent("lobby", nil, true); err != nil {
		return err
	}

	for _, playerName := range playerNames[1:] {
		player, err := w.player(playerName)
		if err != nil {
			return err
		}

		if _, err := player.page.CallString("joinLobby", lobby); err != nil {
			return err
		}
		if err := player.waitForEvent("lobby", nil, true); err != nil {
			return err
		}
	}

	// Each player should observe a connection to every other player. Waiting
	// from every browser catches asymmetric WebRTC setup failures.
	for _, playerName := range playerNames {
		player, err := w.player(playerName)
		if err != nil {
			return err
		}

		for range len(playerNames) - 1 {
			if err := player.waitForEvent("connected", nil, true); err != nil {
				return err
			}
		}

		var peerCount int
		if err := player.page.CallJSON("peerCount", &peerCount); err != nil {
			return err
		}
		if peerCount != len(playerNames)-1 {
			return fmt.Errorf("player not connected with enough others")
		}
	}
	return nil
}

// playersAreJoinedInLobbyForGame creates players for a game before joining them.
func (w *Suite) playersAreJoinedInLobbyForGame(playerNamesRaw string, gameID string) error {
	playerNames := splitPlayerNames(playerNamesRaw)
	if len(playerNames) < 2 {
		return fmt.Errorf("need at least 2 players to join a lobby")
	}

	for _, playerName := range playerNames {
		player, err := w.createPlayer(playerName, gameID)
		if err != nil {
			return err
		}
		if err := player.waitForEvent("ready", nil, true); err != nil {
			return err
		}
	}
	return w.areJoinedInLobby(playerNamesRaw)
}

// insertRows seeds feature-owned fixture rows into the signaling database.
func (w *Suite) insertRows(ctx context.Context, tableName string, table *godog.Table) error {
	if w.signaling == nil || w.signaling.DB == nil {
		return fmt.Errorf("signaling database is not active")
	}

	for _, row := range tableHashes(table) {
		var columns, placeholders []string
		var values []any
		for header, value := range row {
			column, fixtureValue, err := fixtureColumnValue(header, value)
			if err != nil {
				return err
			}
			columns = append(columns, pgx.Identifier{column}.Sanitize())
			values = append(values, fixtureValue)
			placeholders = append(placeholders, fmt.Sprintf("$%d", len(values)))
		}

		query := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
			pgx.Identifier{tableName}.Sanitize(),
			strings.Join(columns, ", "),
			strings.Join(placeholders, ", "),
		)
		if _, err := w.signaling.DB.Exec(ctx, query, values...); err != nil {
			return fmt.Errorf("insert %s fixture row: %w", tableName, err)
		}
	}
	return nil
}

func fixtureColumnValue(column string, value string) (string, any, error) {
	if column == "playerCount" {
		count, err := strconv.Atoi(value)
		if err != nil || count < 0 {
			return "", nil, fmt.Errorf("invalid playerCount %q", value)
		}

		peers := []string{}
		for i := range count {
			peers = append(peers, fmt.Sprintf("peer%d", i))
		}
		return "peers", peers, nil
	}

	if value == "null" {
		return column, nil, nil
	}
	return column, value, nil
}

func (w *Suite) joinLobby(playerName, lobbyCode, password string) error {
	return w.call(playerName, "joinLobby", lobbyCode, password)
}

func (w *Suite) tryJoinLobbyWithPassword(playerName, lobbyCode, password string) error {
	return w.tryJoinLobby(playerName, lobbyCode, password)
}

// tryJoinLobby asks a browser player to join and stores the returned error.
func (w *Suite) tryJoinLobby(playerName string, args ...any) error {
	player, err := w.player(playerName)
	if err != nil {
		return err
	}

	message, err := player.page.CallString("tryJoinLobby", args...)
	if err != nil {
		return err
	}
	player.lastError = message
	return nil
}

func (w *Suite) requestLobbies(playerName string, args ...any) error {
	player, err := w.player(playerName)
	if err != nil {
		return err
	}

	var lobbies []map[string]any
	if err := player.page.CallJSON("listLobbies", &lobbies, args...); err != nil {
		return err
	}
	if lobbies == nil {
		return errors.New("expected a lobby array, got null")
	}
	player.lobbies = lobbies
	return nil
}

// waitForEvent waits for an event from the named player.
func (w *Suite) waitForEvent(playerName string, eventName string, args []any) error {
	player, err := w.player(playerName)
	if err != nil {
		return err
	}
	return player.waitForEvent(eventName, args, true)
}

// assertLobbies compares discovered lobbies against the expected feature table.
func (w *Suite) assertLobbies(playerName, order string, table *godog.Table) error {
	expected := tableHashes(table)
	player, err := w.player(playerName)
	if err != nil {
		return err
	}

	lobbies := player.lobbies
	if len(lobbies) != len(expected) {
		return fmt.Errorf("expected %d lobbies but got %d", len(expected), len(lobbies))
	}

	byCode := make(map[string]map[string]any, len(lobbies))
	for _, lobby := range lobbies {
		code := stringifyField(lobby["code"])
		if _, ok := byCode[code]; ok {
			return fmt.Errorf("duplicate lobby %s", code)
		}
		byCode[code] = lobby
	}

	for i, row := range expected {
		code := row["code"]
		lobby, ok := byCode[code]
		if !ok {
			return fmt.Errorf("missing lobby %s", code)
		}
		delete(byCode, code)

		if order != "" && lobbies[i]["code"] != code {
			return fmt.Errorf("expected lobby %s at position %d, got %v", code, i+1, lobbies[i]["code"])
		}

		for key, want := range row {
			got := stringifyField(lobby[key])
			if got != want {
				return fmt.Errorf("expected %s to be %s but got %s", key, want, got)
			}
		}
	}
	return nil
}

// assertNoEvent asks the browser fixture whether an event was recorded.
func (w *Suite) assertNoEvent(playerName string, eventName string, newOnly bool) error {
	player, err := w.player(playerName)
	if err != nil {
		return err
	}

	var event *recordedEvent
	if err := player.page.CallJSON("findEvent", &event, eventName, newOnly); err != nil {
		return err
	}
	if event != nil {
		return fmt.Errorf("%s has recieved a %s event: %v", playerName, eventName, event.EventPayload)
	}
	return nil
}

// updateLobby applies JSON settings or verifies that the update fails.
func (w *Suite) updateLobby(playerName string, rawSettings string, expectFailure bool) error {
	settings := json.RawMessage(rawSettings)
	player, err := w.player(playerName)
	if err != nil {
		return err
	}

	if expectFailure {
		var message string
		if err := player.page.CallJSON("tryUpdateLobby", &message, settings); err != nil {
			return err
		}
		if message == "" {
			return fmt.Errorf("no error thrown")
		}
		return nil
	}

	return player.page.CallJSON("updateLobby", nil, settings)
}

// splitPlayerNames parses a comma-separated feature argument.
func splitPlayerNames(raw string) []string {
	parts := strings.Split(raw, ",")
	names := make([]string, 0, len(parts))
	for _, part := range parts {
		name := strings.TrimSpace(part)
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

// stringifyField normalizes JSON-decoded lobby fields for table assertions.
func stringifyField(value any) string {
	if text, ok := value.(string); ok {
		return text
	}

	raw, _ := json.Marshal(value)
	return string(raw)
}
