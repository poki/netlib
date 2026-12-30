package signalingtest

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/koenbollen/logging"
	"github.com/poki/netlib/internal"
	"github.com/poki/netlib/internal/cloudflare"
	"github.com/poki/netlib/internal/signaling/stores"
	"github.com/poki/netlib/internal/util"
)

type Server struct {
	URL   string
	DB    *pgxpool.Pool
	Close func()
}

// Start serves the browser fixture and signaling endpoint on the same origin.
func Start(ctx context.Context, fixture func(http.Handler) http.Handler) (*Server, error) {
	util.ResetDeterministicIdentifiersForTesting()

	logger := logging.New(ctx, "netlib", "featuretest")
	ctx, cancel := context.WithCancel(logging.WithLogger(ctx, logger))

	store, flushed, err := stores.FromEnv(ctx)
	if err != nil {
		cancel()
		_ = logger.Sync()
		return nil, err
	}
	db := store.(*stores.PostgresStore).DB

	handler, wait := internal.Signaling(ctx, store, &cloudflare.CredentialsClient{})

	server := httptest.NewUnstartedServer(fixture(handler))
	// Cancel hijacked WebSocket connections when the scenario ends.
	server.Config.BaseContext = func(net.Listener) context.Context {
		return ctx
	}
	server.Start()

	return &Server{
		URL: server.URL,
		DB:  db,

		Close: func() {
			cancel()
			server.Close()
			wait()

			db.Close()
			if flushed != nil {
				<-flushed
			}

			_ = logger.Sync()
		},
	}, nil
}
