package server

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestListenAddressUsesPlatformPortAndLocalOverrides(t *testing.T) {
	t.Setenv("PENELOPE_HOST", "")
	t.Setenv("PENELOPE_PORT", "")
	t.Setenv("PORT", "")
	require.Equal(t, ":8080", listenAddress())
	t.Setenv("PORT", "9090")
	require.Equal(t, ":9090", listenAddress())
	t.Setenv("PENELOPE_PORT", "8081")
	t.Setenv("PENELOPE_HOST", "127.0.0.1")
	require.Equal(t, "127.0.0.1:8081", listenAddress())
}
