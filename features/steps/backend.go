package steps

import (
	"context"
	"fmt"
	"net/http"

	"github.com/cucumber/godog"
	"github.com/poki/netlib/internal/testing/signalingtest"
)

// registerBackendSteps binds feature steps that start local backend services.
func (w *Suite) registerBackendSteps(ctx *godog.ScenarioContext) {
	ctx.Given(`^the "signaling" backend is running$`, w.GivenBackendIsRunning)
}

// GivenBackendIsRunning starts the signaling backend for the active scenario.
func (w *Suite) GivenBackendIsRunning(ctx context.Context) error {
	signalingServer, err := signalingtest.Start(ctx, browserTestHandler)
	if err != nil {
		return fmt.Errorf("start signaling backend: %w", err)
	}

	w.signaling = signalingServer
	return nil
}

func browserTestHandler(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "fixtures/index.html")
	})
	mux.HandleFunc("/features.js", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "dist/features.js")
	})
	mux.Handle("/", next)
	return mux
}
