// Copyright (c) 2025-2026 Justin Cranford.

package deploymentgen

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestLifecycleWindowsNativeGrantEnumeration(t *testing.T) {
	t.Parallel()

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	require.NoError(t, err)

	tests := []struct {
		name, sddl string
		count      int
		want       string
	}{
		{"no DACL", "O:SY", 0, "conversion"},
		{"incomplete entry", "D:P(A;;FA;;;SY", 1, "incomplete"},
		{"unsupported callback", "D:P(XA;;FA;;;SY)", 1, testLifecycleUnsupportedACE},
		{"unsupported object GUID", "D:P(A;;FA;guid;;SY)", 1, testLifecycleUnsupportedACE},
		{"invalid principal", "D:P(A;;FA;;;not-a-sid)", 1, "principal"},
		{"count mismatch", "D:P", 1, "enumeration"},
		{"SACL excluded", "D:P(A;;FA;;;SY)S:(AU;SA;FR;;;WD)", 1, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			err := validateLifecycleWindowsGrants(test.sddl, user.User.Sid, test.count)
			if test.want != "" {
				require.ErrorContains(t, err, test.want)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestLifecycleWindowsClosedHandleRejected(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	protectLifecycleTestPath(t, directory, "")
	file, err := os.Open(directory)
	require.NoError(t, err)
	info, err := file.Stat()
	require.NoError(t, err)
	require.NoError(t, file.Close())
	require.Error(t, validatePhysicalLifecycleHandle(file, info, true))
}
