package steps

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/cucumber/godog"
	"github.com/poki/netlib/internal/testing/browser"
	"github.com/poki/netlib/internal/testing/signalingtest"
	"github.com/poki/netlib/internal/testing/testproxy"
)

type Suite struct {
	browser *browser.Browser

	signaling *signalingtest.Server
	testproxy *testproxy.Server

	players map[string]*featurePlayer
}

type featurePlayer struct {
	name string
	page *browser.Page

	lastError string
	lobbies   []map[string]any
}

// InitializeScenario registers scenario hooks and all step groups.
func InitializeScenario(ctx *godog.ScenarioContext, b *browser.Browser) {
	s := &Suite{
		browser: b,
		players: make(map[string]*featurePlayer),
	}

	ctx.After(func(ctx context.Context, sc *godog.Scenario, err error) (context.Context, error) {
		defer s.cleanup()
		return ctx, s.scenarioError(err)
	})

	s.registerBackendSteps(ctx)
	s.registerNetworkSteps(ctx)
	s.registerProxySteps(ctx)
}

// cleanup tears down players, proxy, signaling, and the scenario context.
func (w *Suite) cleanup() {
	for _, player := range w.players {
		_ = player.page.CallJSON("closeNetwork", nil)
		player.page.Close()
	}

	if w.testproxy != nil {
		w.testproxy.Close()
	}
	if w.signaling != nil {
		w.signaling.Close()
	}
}

// createPlayer opens a browser page and boots the netlib feature harness.
func (w *Suite) createPlayer(playerName, gameID string) (*featurePlayer, error) {
	if w.signaling == nil {
		return nil, fmt.Errorf("signaling backend is not running")
	}

	page, err := browser.NewPage(w.browser.Context, w.signaling.URL, "__netlibFeature")
	if err != nil {
		return nil, fmt.Errorf("open browser page for %s: %w", playerName, err)
	}

	var proxyURL string
	if w.testproxy != nil {
		proxyURL = w.testproxy.URL
	}

	if err := page.CallJSON("boot", nil, gameID, proxyURL); err != nil {
		page.Close()
		return nil, fmt.Errorf("boot player %s: %w", playerName, err)
	}

	player := &featurePlayer{
		name: playerName,
		page: page,
	}
	w.players[playerName] = player
	return player, nil
}

// player returns a previously created feature player by scenario name.
func (w *Suite) player(name string) (*featurePlayer, error) {
	player := w.players[name]
	if player == nil {
		return nil, fmt.Errorf("no such player: %s", name)
	}
	return player, nil
}

func (w *Suite) call(name, method string, args ...any) error {
	player, err := w.player(name)
	if err != nil {
		return err
	}
	return player.page.CallJSON(method, nil, args...)
}

// Collect full snapshots only when a step or the browser failed.
func (w *Suite) scenarioError(scenarioErr error) error {
	for _, player := range w.players {
		for _, message := range player.page.ConsoleErrors() {
			scenarioErr = errors.Join(scenarioErr, fmt.Errorf("%s: %s", player.name, message))
		}
	}
	if scenarioErr == nil {
		return nil
	}

	var states []string
	for _, player := range w.players {
		var raw []byte
		if err := player.page.CallJSON("snapshot", &raw); err != nil {
			states = append(states, fmt.Sprintf("%s: snapshot failed: %v", player.name, err))
		} else {
			states = append(states, fmt.Sprintf("%s=%s lobbies=%v", player.name, raw, player.lobbies))
		}
	}

	if len(states) == 0 {
		return scenarioErr
	}
	return fmt.Errorf("%w; all players: %s", scenarioErr, strings.Join(states, "; "))
}

// recordedEvent mirrors a network event captured by the browser fixture.
type recordedEvent struct {
	EventPayload []any `json:"eventPayload"`
}

// waitForEvent waits in the browser fixture for a captured event.
func (p *featurePlayer) waitForEvent(eventName string, args []any, consume bool) error {
	if err := p.page.CallJSON("waitForEvent", nil, eventName, args, consume); err != nil {
		return fmt.Errorf("%s wait for %s: %w", p.name, eventName, err)
	}
	return nil
}

// networkID returns the browser fixture's current netlib peer ID.
func (p *featurePlayer) networkID() (string, error) {
	return p.page.CallString("networkID")
}

// currentLobby returns the lobby code currently joined by the player.
func (p *featurePlayer) currentLobby() (string, error) {
	return p.page.CallString("currentLobby")
}

// currentLeader returns the peer ID currently considered lobby leader.
func (p *featurePlayer) currentLeader() (string, error) {
	return p.page.CallString("currentLeader")
}
