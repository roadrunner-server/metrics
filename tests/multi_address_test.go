package metrics

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"

	"tests/helpers"

	"github.com/roadrunner-server/metrics/v6"
	"github.com/stretchr/testify/require"
)

func TestMultiAddressMetricsYAML(t *testing.T) {
	ln1, err := new(net.ListenConfig).Listen(t.Context(), "tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	addr1 := ln1.Addr().String()
	require.NoError(t, ln1.Close())

	ln2, err := new(net.ListenConfig).Listen(t.Context(), "tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	addr2 := ln2.Addr().String()
	require.NoError(t, ln2.Close())

	cfgPath := filepath.Join(t.TempDir(), ".rr.yaml")
	yaml := fmt.Sprintf(`version: "3"
metrics:
  address:
    - %q
    - %q
`, addr1, addr2)
	require.NoError(t, os.WriteFile(cfgPath, []byte(yaml), 0o600))

	_, stop := helpers.Start(t, cfgPath, []any{&metrics.Plugin{}},
		helpers.WithProbe("http://"+addr1+"/metrics"))
	t.Cleanup(stop)

	helpers.WaitListener(t, "tcp", addr2)
	helpers.RequireScrapeContains(t, "http://"+addr1+"/metrics", "go_goroutines")
	helpers.RequireScrapeContains(t, "http://"+addr2+"/metrics", "go_goroutines")
}
