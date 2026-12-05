// Copyright (c) 2025-2026 Justin Cranford.
package application

import (
	"context"
	"testing"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

type startupAwarePublicServer struct {
	*mockPublicServer
	entered   chan struct{}
	startGate chan struct{}
	started   chan struct{}
}

func (server *startupAwarePublicServer) Start(ctx context.Context) error {
	close(server.entered)

	select {
	case <-server.startGate:
		close(server.started)
	case <-ctx.Done():
		return ctx.Err()
	}

	<-ctx.Done()

	return ctx.Err()
}

func (server *startupAwarePublicServer) Started() <-chan struct{} {
	return server.started
}

type startupAwareAdminServer struct {
	*mockAdminServer
	entered         chan struct{}
	startGate       chan struct{}
	started         chan struct{}
	startupComplete chan struct{}
	readySet        chan bool
}

func (server *startupAwareAdminServer) Start(ctx context.Context) error {
	close(server.entered)

	select {
	case <-server.startGate:
		close(server.started)
	case <-ctx.Done():
		return ctx.Err()
	}

	<-ctx.Done()

	return ctx.Err()
}

func (server *startupAwareAdminServer) Started() <-chan struct{} {
	return server.started
}

func (server *startupAwareAdminServer) MarkStartupComplete() {
	close(server.startupComplete)
}

func (server *startupAwareAdminServer) BeginDrain() {
	server.SetReady(false)
}

func (server *startupAwareAdminServer) SetReady(ready bool) {
	server.mockAdminServer.SetReady(ready)

	server.readySet <- ready
}

func waitForListenerSignal(t *testing.T, waitCtx context.Context, signal <-chan struct{}, startResult <-chan error, description string) {
	t.Helper()

	select {
	case <-signal:
	case err := <-startResult:
		require.FailNowf(t, "listener startup failed", "listener exited before %s: %v", description, err)
	case <-waitCtx.Done():
		require.FailNowf(t, "listener startup timed out", "waiting for %s: %v", description, waitCtx.Err())
	}
}

func TestListenerStartWaitsForBothListenersBeforeStartup(t *testing.T) {
	t.Parallel()

	waitCtx, stopWaiting := context.WithTimeout(t.Context(), cryptoutilSharedMagic.TestTimeout)
	defer stopWaiting()

	ctx, cancel := context.WithCancel(waitCtx)
	defer cancel()

	publicServer := &startupAwarePublicServer{
		mockPublicServer: &mockPublicServer{},
		entered:          make(chan struct{}),
		startGate:        make(chan struct{}),
		started:          make(chan struct{}),
	}
	adminServer := &startupAwareAdminServer{
		mockAdminServer: &mockAdminServer{},
		entered:         make(chan struct{}),
		startGate:       make(chan struct{}),
		started:         make(chan struct{}),
		startupComplete: make(chan struct{}),
		readySet:        make(chan bool, 2),
	}
	listener := &Listener{PublicServer: publicServer, AdminServer: adminServer}

	startResult := make(chan error, 1)
	go func() {
		startResult <- listener.Start(ctx)
	}()

	waitForListenerSignal(t, waitCtx, publicServer.entered, startResult, "public listener entry")
	waitForListenerSignal(t, waitCtx, adminServer.entered, startResult, "admin listener entry")
	close(publicServer.startGate)
	waitForListenerSignal(t, waitCtx, publicServer.started, startResult, "public listener startup")

	select {
	case <-adminServer.startupComplete:
		t.Fatal("startup latch opened before the admin listener started")
	default:
	}

	close(adminServer.startGate)
	waitForListenerSignal(t, waitCtx, adminServer.startupComplete, startResult, "admin startup completion")

	select {
	case ready := <-adminServer.readySet:
		require.True(t, ready)
	case err := <-startResult:
		require.FailNowf(t, "listener startup failed", "listener exited before becoming ready: %v", err)
	case <-waitCtx.Done():
		require.FailNowf(t, "listener readiness timed out", "waiting for listener readiness: %v", waitCtx.Err())
	}

	cancel()

	select {
	case err := <-startResult:
		require.Error(t, err)
	case <-waitCtx.Done():
		require.FailNowf(t, "listener shutdown timed out", "waiting for listener shutdown: %v", waitCtx.Err())
	}

	require.False(t, adminServer.ready)
}
