package steps

import (
	"fmt"

	"github.com/cucumber/godog"
	"github.com/poki/netlib/internal/testing/testproxy"
)

// registerProxySteps binds feature steps that control WebRTC proxy behavior.
func (w *Suite) registerProxySteps(ctx *godog.ScenarioContext) {
	ctx.Step(`^webrtc is intercepted by the testproxy$`, w.GivenWebRTCIsInterceptedByTestproxy)
	ctx.Step(`^webrtc is no longer intercepted by the testproxy$`, w.GivenWebRTCIsNoLongerInterceptedByTestproxy)

	ctx.Step(`^the connection between "([^"]*)" and "([^"]*)" is interrupted until the first "([^"]*)" state$`, w.interruptConnection)
	ctx.Step(`^the connection between "([^"]*)" and "([^"]*)" is interrupted$`, w.WhenConnectionIsInterrupted)
}

func (w *Suite) GivenWebRTCIsInterceptedByTestproxy() error {
	w.testproxy = testproxy.Start()
	return nil
}

// GivenWebRTCIsNoLongerInterceptedByTestproxy clears proxy hooks from existing players.
func (w *Suite) GivenWebRTCIsNoLongerInterceptedByTestproxy() error {
	for _, player := range w.players {
		if err := player.page.CallJSON("clearTestProxy", nil); err != nil {
			return err
		}
	}
	return nil
}

func (w *Suite) WhenConnectionIsInterrupted(player0Name, player1Name string) error {
	return w.interruptConnection(player0Name, player1Name, "")
}

// interruptConnection configures testproxy to block a peer-to-peer pair.
func (w *Suite) interruptConnection(player0Name string, player1Name string, state string) error {
	if w.testproxy == nil {
		return fmt.Errorf("testproxy not active")
	}

	player0, err := w.player(player0Name)
	if err != nil {
		return err
	}
	player1, err := w.player(player1Name)
	if err != nil {
		return err
	}

	player0ID, err := player0.networkID()
	if err != nil {
		return err
	}
	player1ID, err := player1.networkID()
	if err != nil {
		return err
	}

	if state != "" {
		// Install the listener before dropping packets so the transition cannot be missed.
		url := w.testproxy.ResumeURL(player0ID, player1ID)
		if err := player0.page.CallJSON("uninterruptWhenConnectionState", nil, player1ID, state, url); err != nil {
			return err
		}
	}

	w.testproxy.Interrupt(player0ID, player1ID)
	return nil
}
