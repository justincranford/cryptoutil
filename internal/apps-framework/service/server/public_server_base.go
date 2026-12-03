// Copyright (c) 2025-2026 Justin Cranford.
package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"

	fiber "github.com/gofiber/fiber/v2"

	cryptoutilAppsFrameworkServiceConfig "cryptoutil/internal/apps-framework/service/config"
	cryptoutilSharedApperr "cryptoutil/internal/shared/apperr"
	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"
)

// PublicServerBase provides reusable public server infrastructure.
type PublicServerBase struct {
	bindAddress   string
	port          int
	tlsMaterial   *cryptoutilAppsFrameworkServiceConfig.TLSMaterial
	app           *fiber.App
	appListenerFn func(app *fiber.App, ln net.Listener) error
	listenFn      func(context.Context, string, string) (net.Listener, error)
	appShutdownFn func(*fiber.App) error
	mu            sync.RWMutex
	shutdown      bool
	actualPort    int
	startedCh     chan struct{}
	started       bool
	ctx           context.Context
	cancel        context.CancelFunc
}

// PublicServerConfig holds configuration for PublicServerBase.
type PublicServerConfig struct {
	BindAddress string
	Port        int
	TLSMaterial *cryptoutilAppsFrameworkServiceConfig.TLSMaterial
}

// NewPublicServerBase creates a new PublicServerBase.
func NewPublicServerBase(cfg *PublicServerConfig) (*PublicServerBase, error) {
	return newPublicServerBaseInternal(cfg, func(app *fiber.App, ln net.Listener) error {
		//nolint:wrapcheck // Pass-through to Fiber framework.
		return app.Listener(ln)
	})
}

func newPublicServerBaseInternal(cfg *PublicServerConfig, appListenerFn func(app *fiber.App, ln net.Listener) error) (*PublicServerBase, error) {
	if cfg == nil {
		return nil, fmt.Errorf("configuration cannot be nil")
	}

	if cfg.BindAddress == "" {
		return nil, fmt.Errorf("bind address cannot be empty")
	}

	if cfg.TLSMaterial == nil {
		return nil, fmt.Errorf("TLS material cannot be nil")
	}

	s := &PublicServerBase{
		bindAddress: cfg.BindAddress,
		port:        cfg.Port,
		tlsMaterial: cfg.TLSMaterial,
		startedCh:   make(chan struct{}),
		app: fiber.New(fiber.Config{
			DisableStartupMessage: true,
			ErrorHandler:          publicServerErrorHandler,
		}),
		appListenerFn: appListenerFn,
		listenFn:      (&net.ListenConfig{}).Listen,
		appShutdownFn: func(app *fiber.App) error { return app.Shutdown() },
	}

	s.registerHealthEndpoints()

	return s, nil
}

func publicServerErrorHandler(c *fiber.Ctx, err error) error {
	var appErr *cryptoutilSharedApperr.Error
	if errors.As(err, &appErr) {
		if responseErr := c.Status(int(appErr.HTTPStatusLineAndCode.StatusLine.StatusCode)).JSON(fiber.Map{
			cryptoutilSharedMagic.StringError: appErr.Summary,
		}); responseErr != nil {
			return fmt.Errorf("failed to send public API application error response: %w", responseErr)
		}

		return nil
	}

	if responseErr := fiber.DefaultErrorHandler(c, err); responseErr != nil {
		return fmt.Errorf("failed to send public API error response: %w", responseErr)
	}

	return nil
}

// registerHealthEndpoints registers standard health check endpoints.
func (s *PublicServerBase) registerHealthEndpoints() {
	s.app.Get(cryptoutilSharedMagic.IdentityE2EHealthEndpoint, s.handleServiceHealth)
	s.app.Get(cryptoutilSharedMagic.DefaultBrowserHealthEndpoint, s.handleBrowserHealth)
}

// handleServiceHealth returns health status for service-to-service clients.
func (s *PublicServerBase) handleServiceHealth(c *fiber.Ctx) error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.shutdown {
		//nolint:wrapcheck // Fiber framework error.
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			cryptoutilSharedMagic.StringStatus: cryptoutilSharedMagic.StringStatusShuttingDown,
		})
	}

	//nolint:wrapcheck // Fiber framework error.
	return c.JSON(fiber.Map{
		cryptoutilSharedMagic.StringStatus: cryptoutilSharedMagic.DockerServiceHealthHealthy,
	})
}

// handleBrowserHealth returns health status for browser clients.
func (s *PublicServerBase) handleBrowserHealth(c *fiber.Ctx) error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.shutdown {
		//nolint:wrapcheck // Fiber framework error.
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
			cryptoutilSharedMagic.StringStatus: cryptoutilSharedMagic.StringStatusShuttingDown,
		})
	}

	//nolint:wrapcheck // Fiber framework error.
	return c.JSON(fiber.Map{
		cryptoutilSharedMagic.StringStatus: cryptoutilSharedMagic.DockerServiceHealthHealthy,
	})
}

// Start starts the HTTPS server.
func (s *PublicServerBase) Start(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("context cannot be nil")
	}

	s.mu.Lock()
	s.ctx, s.cancel = context.WithCancel(ctx)
	serverCtx := s.ctx
	s.mu.Unlock()

	listener, err := s.listenFn(serverCtx, "tcp", net.JoinHostPort(s.bindAddress, strconv.Itoa(s.port)))
	if err != nil {
		return fmt.Errorf("failed to create listener: %w", err)
	}

	s.mu.Lock()

	tcpAddr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		s.mu.Unlock()

		return fmt.Errorf("listener address is not *net.TCPAddr")
	}

	s.actualPort = tcpAddr.Port
	if !s.started && s.startedCh != nil {
		s.started = true
		close(s.startedCh)
	}
	s.mu.Unlock()

	tlsListener := tls.NewListener(listener, s.tlsMaterial.Config)

	errChan := make(chan error, 1)

	go func() {
		if err := s.appListenerFn(s.app, tlsListener); err != nil {
			errChan <- fmt.Errorf("public server error: %w", err)
		} else {
			errChan <- nil
		}
	}()

	select {
	case <-serverCtx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cryptoutilSharedMagic.DefaultServerShutdownTimeout)
		defer cancel()

		_ = s.Shutdown(shutdownCtx)

		return fmt.Errorf("public server stopped: %w", serverCtx.Err())
	case err := <-errChan:
		return err
	}
}

// Shutdown gracefully shuts down the server.
func (s *PublicServerBase) Shutdown(_ context.Context) error {
	s.mu.Lock()

	if s.shutdown {
		s.mu.Unlock()

		return fmt.Errorf("public server already shutdown")
	}

	s.shutdown = true
	cancel := s.cancel
	app := s.app
	shutdown := s.appShutdownFn
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	// Draining handlers may read server state; never hold the state mutex
	// across Fiber shutdown or an injected shutdown callback.
	if app != nil {
		if err := shutdown(app); err != nil {
			return fmt.Errorf("failed to shutdown fiber app: %w", err)
		}
	}

	return nil
}

// Started signals successful TCP binding so application readiness cannot race
// listener initialization. Transport responsiveness is separately verified.
func (s *PublicServerBase) Started() <-chan struct{} {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.startedCh
}

// ActualPort returns the actual port the server is listening on.
func (s *PublicServerBase) ActualPort() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.actualPort
}

// PublicBaseURL returns the base URL for public API access.
func (s *PublicServerBase) PublicBaseURL() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return fmt.Sprintf("https://127.0.0.1:%d", s.actualPort)
}

// App returns the underlying Fiber app for route registration.
func (s *PublicServerBase) App() *fiber.App {
	return s.app
}

// TLSRootCAPool returns the root CA certificate pool for this server's TLS chain.
// Used by test infrastructure to configure secure HTTP clients without InsecureSkipVerify.
func (s *PublicServerBase) TLSRootCAPool() *x509.CertPool {
	if s.tlsMaterial == nil {
		return nil
	}

	return s.tlsMaterial.RootCAPool
}
