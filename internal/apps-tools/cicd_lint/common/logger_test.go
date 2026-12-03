// Copyright (c) 2025-2026 Justin Cranford.
//
//

package common

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	cryptoutilSharedMagic "cryptoutil/internal/shared/magic"

	"github.com/stretchr/testify/require"
)

type failedLoggerOutput struct{}

func (failedLoggerOutput) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

func TestNewLogger(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	logger := NewLoggerWithWriter("test-operation", &output)

	require.Equal(t, "test-operation", logger.Operation())
	require.Contains(t, output.String(), "[CICD] start=")
	require.Contains(t, output.String(), "operation=test-operation")
}

func TestLogger_Log(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	logger := NewLoggerWithWriter("test-log", &output)
	logger.startTime = time.Now().UTC().Add(-cryptoutilSharedMagic.JoseJADefaultMaxMaterials * time.Millisecond)

	logger.Log("test message")

	logOutput := output.String()
	require.Contains(t, logOutput, "[CICD]")
	require.Contains(t, logOutput, "dur=")
	require.Contains(t, logOutput, "now=")
	require.Contains(t, logOutput, "test message")
}

func TestLogger_LogError(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	logger := NewLoggerWithWriter("test-error", &output)

	logger.LogError(errors.New("test error message"))

	require.Contains(t, output.String(), "ERROR:")
	require.Contains(t, output.String(), "test error message")
}

func TestLogger_LogWithPrefix(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	logger := NewLoggerWithWriter("test-prefix", &output)

	logger.LogWithPrefix("CUSTOM", "custom message")

	require.Contains(t, output.String(), "CUSTOM:")
	require.Contains(t, output.String(), "custom message")
}

func TestLogger_Duration(t *testing.T) {
	t.Parallel()

	logger := NewQuietLoggerWithWriter("test-duration", io.Discard)
	logger.startTime = time.Now().UTC().Add(-cryptoutilSharedMagic.IMMaxUsernameLength * time.Millisecond)

	duration := logger.Duration()

	require.GreaterOrEqual(t, duration, cryptoutilSharedMagic.IMMaxUsernameLength*time.Millisecond)
	require.Less(t, duration, 200*time.Millisecond)
}

func TestLogger_Operation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		operation string
	}{
		{name: "simple operation", operation: "test-op"},
		{name: "complex operation", operation: "complex-test-operation-name"},
		{name: "with spaces", operation: "test operation"},
		{name: cryptoutilSharedMagic.EMPTY, operation: cryptoutilSharedMagic.EMPTY},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			logger := NewLoggerWithWriter(tc.operation, io.Discard)

			require.Equal(t, tc.operation, logger.Operation())
		})
	}
}

func TestLogger_MultipleLogs(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	logger := NewLoggerWithWriter("test-multiple", &output)

	logger.Log("message 1")
	logger.Log("message 2")
	logger.Log("message 3")

	logLines := 0

	for _, line := range strings.Split(output.String(), "\n") {
		if strings.Contains(line, "[CICD]") {
			logLines++
		}
	}

	require.GreaterOrEqual(t, logLines, 4)
}

func TestLogger_ConcurrentLogging(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	logger := NewLoggerWithWriter("test-concurrent", &output)

	done := make(chan struct{}, cryptoutilSharedMagic.JoseJADefaultMaxMaterials)
	for id := range cryptoutilSharedMagic.JoseJADefaultMaxMaterials {
		go func(id int) {
			logger.Log(fmt.Sprintf("concurrent message %d", id))

			done <- struct{}{}
		}(id)
	}

	for range cryptoutilSharedMagic.JoseJADefaultMaxMaterials {
		<-done
	}

	for id := range cryptoutilSharedMagic.JoseJADefaultMaxMaterials {
		require.Contains(t, output.String(), fmt.Sprintf("concurrent message %d", id))
	}
}

func TestNewQuietLogger(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	logger := NewQuietLoggerWithWriter("quiet-test", &output)

	logger.Log("this should be suppressed")
	logger.LogWithPrefix("PREFIX", "this should be suppressed too")

	require.Equal(t, "quiet-test", logger.Operation())
	require.True(t, logger.IsQuiet())
	require.Empty(t, output.String())
}

func TestQuietLogger_LogError_AlwaysWrites(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	logger := NewQuietLoggerWithWriter("quiet-error-test", &output)
	logger.LogError(errors.New("important error"))

	require.Contains(t, output.String(), "ERROR:")
	require.Contains(t, output.String(), "important error")
}

func TestIsQuiet(t *testing.T) {
	t.Parallel()

	verbose := NewLoggerWithWriter("verbose", io.Discard)
	require.False(t, verbose.IsQuiet())

	quiet := NewQuietLoggerWithWriter("quiet", io.Discard)
	require.True(t, quiet.IsQuiet())
}

func TestLogger_Writef_OutputError(t *testing.T) {
	t.Parallel()

	logger := NewQuietLoggerWithWriter("test-write-error", failedLoggerOutput{})

	err := logger.Writef(cryptoutilSharedMagic.StringMessage)

	require.ErrorIs(t, err, io.ErrClosedPipe)
	require.ErrorContains(t, err, "failed to write logger output")
}
