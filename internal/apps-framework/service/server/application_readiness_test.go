// Copyright (c) 2025-2026 Justin Cranford.
package server

import (
	"context"
	"errors"
	"testing"
	"time"

	cryptoutilAppsFrameworkServiceServerReadiness "cryptoutil/internal/apps-framework/service/server/readiness"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

type readinessPublicServer struct {
	testPoolPublicServer
	shutdownErr error
}

func (*readinessPublicServer) Start(ctx context.Context) error {
	<-ctx.Done()

	return nil
}
func (*readinessPublicServer) Started() <-chan struct{} { return nil }
func (server *readinessPublicServer) Shutdown(context.Context) error {
	return server.shutdownErr
}

type readinessAdminServer struct {
	testPoolAdminServer
	ready   chan struct{}
	monitor *cryptoutilAppsFrameworkServiceServerReadiness.Monitor
}

func (*readinessAdminServer) Start(ctx context.Context) error {
	<-ctx.Done()

	return nil
}

func (server *readinessAdminServer) SetReady(ready bool) {
	if ready {
		close(server.ready)
	}
}

func (server *readinessAdminServer) SetReadinessMonitor(monitor *cryptoutilAppsFrameworkServiceServerReadiness.Monitor) {
	server.monitor = monitor
}

type readinessStartupAdminServer struct {
	*readinessAdminServer
}

func (*readinessStartupAdminServer) MarkStartupComplete() {}

func TestApplicationReadinessStartup(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		marker         bool
		alreadyStarted bool
	}{
		{name: "successful dependency readiness"},
		{name: "successful startup marker", marker: true},
		{name: "monitor already started returns error", alreadyStarted: true},
		{name: "monitor already started with startup marker returns error", marker: true, alreadyStarted: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithTimeout(t.Context(), cryptoutilSharedMagic.TestTimeout)
			defer cancel()

			monitor, err := cryptoutilAppsFrameworkServiceServerReadiness.New(cryptoutilAppsFrameworkServiceServerReadiness.Config{
				Checks: []cryptoutilAppsFrameworkServiceServerReadiness.Check{{
					Name: cryptoutilSharedMagic.PublicLabel, ReasonCode: "public_unavailable", Run: func(context.Context) error { return nil },
				}},
			})
			require.NoError(t, err)

			admin := &readinessAdminServer{ready: make(chan struct{})}

			var adminInterface IAdminServer = admin
			if tc.marker {
				adminInterface = &readinessStartupAdminServer{readinessAdminServer: admin}
			}

			app := &Application{publicServer: &readinessPublicServer{}, adminServer: adminInterface}
			app.SetReadinessMonitor(monitor)
			require.Same(t, monitor, admin.monitor)

			if tc.alreadyStarted {
				require.NoError(t, monitor.Start(ctx))
			}

			result := make(chan error, 1)
			go func() { result <- app.Start(ctx) }()

			if !tc.alreadyStarted {
				select {
				case <-admin.ready:
					require.True(t, monitor.Snapshot().Ready)
					cancel()
				case <-ctx.Done():
					t.Fatal("application did not become ready")
				}
			}

			select {
			case err := <-result:
				if tc.alreadyStarted {
					require.ErrorContains(t, err, "failed to start readiness monitor")
				} else {
					require.ErrorIs(t, err, context.Canceled)
				}
			case <-time.After(cryptoutilSharedMagic.TestTimeout):
				t.Fatal("application did not stop")
			}

			require.True(t, app.IsShutdown())
			require.NoError(t, monitor.Stop(t.Context()))
		})
	}
}

func TestApplicationShutdownMonitorError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		publicErr bool
	}{
		{name: "monitor only"},
		{name: "public and monitor", publicErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			entered, release := make(chan struct{}), make(chan struct{})
			monitor, err := cryptoutilAppsFrameworkServiceServerReadiness.New(cryptoutilAppsFrameworkServiceServerReadiness.Config{
				Checks: []cryptoutilAppsFrameworkServiceServerReadiness.Check{{
					Name: "blocked", ReasonCode: "blocked_unavailable",
					Run: func(context.Context) error {
						close(entered)
						<-release

						return nil
					},
				}},
			})
			require.NoError(t, err)
			require.NoError(t, monitor.Start(t.Context()))
			t.Cleanup(func() {
				close(release)

				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()

				require.NoError(t, monitor.Stop(ctx))
			})

			select {
			case <-entered:
			case <-time.After(cryptoutilSharedMagic.TestTimeout):
				t.Fatal("monitor observation did not start")
			}

			public := &readinessPublicServer{}

			publicErr := errors.New("injected public shutdown error")
			if tc.publicErr {
				public.shutdownErr = publicErr
			}

			app := &Application{publicServer: public, readinessMonitor: monitor}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()

			err = app.Shutdown(ctx)
			require.ErrorIs(t, err, context.Canceled)

			if tc.publicErr {
				require.ErrorIs(t, err, publicErr)
				require.ErrorContains(t, err, "multiple shutdown errors")
			} else {
				require.ErrorContains(t, err, "failed to stop readiness monitor")
			}
		})
	}
}

func TestPublicServerCheckResponsiveNilContext(t *testing.T) {
	t.Parallel()

	var ctx context.Context
	require.ErrorContains(t, (&PublicServerBase{}).CheckResponsive(ctx), "context cannot be nil")
}
