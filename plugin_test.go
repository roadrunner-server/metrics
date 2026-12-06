package metrics

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	rrerrors "github.com/roadrunner-server/errors"
	"github.com/roadrunner-server/tcplisten"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// staticConfigurer hands Init a config value without going through viper.
type staticConfigurer struct {
	section string
	cfg     *Config
	err     error
}

func (s *staticConfigurer) Has(name string) bool { return name == s.section }

func (s *staticConfigurer) UnmarshalKey(_ string, out any) error {
	if s.err != nil {
		return s.err
	}

	dst, ok := out.(**Config)
	if !ok {
		return errors.New("unexpected unmarshal destination")
	}

	*dst = s.cfg

	return nil
}

// discardLogger provides a logger that drops every record.
type discardLogger struct{}

func (discardLogger) NamedLogger(string) *slog.Logger { return slog.New(slog.DiscardHandler) }

// gaugeProvider is a StatProvider handing out a single named gauge.
type gaugeProvider struct{ name string }

func (g *gaugeProvider) MetricsCollector() []prometheus.Collector {
	return []prometheus.Collector{prometheus.NewGauge(prometheus.GaugeOpts{Name: g.name})}
}

// gaugeVecProvider is a StatProvider handing out a gauge vector with one
// variable label and a single child whose label value is "1".
type gaugeVecProvider struct{ name, label string }

func (g *gaugeVecProvider) MetricsCollector() []prometheus.Collector {
	vec := prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: g.name}, []string{g.label})
	vec.WithLabelValues("1")

	return []prometheus.Collector{vec}
}

// newTestPlugin returns a plugin with the state Init would have produced, minus
// the config, so that tests can drive Serve and Stop directly.
func newTestPlugin() *Plugin {
	return &Plugin{
		log:      slog.New(slog.DiscardHandler),
		registry: prometheus.NewRegistry(),
	}
}

// gatheredNames returns the names of the metric families the registry holds.
func gatheredNames(t *testing.T, reg *prometheus.Registry) []string {
	t.Helper()

	families, err := reg.Gather()
	require.NoError(t, err)

	names := make([]string, 0, len(families))
	for _, f := range families {
		names = append(names, f.GetName())
	}

	return names
}

// gatheredLabels returns the labels of the first metric in the named family.
func gatheredLabels(t *testing.T, reg *prometheus.Registry, name string) map[string]string {
	t.Helper()

	families, err := reg.Gather()
	require.NoError(t, err)

	for _, f := range families {
		if f.GetName() != name {
			continue
		}

		labels := map[string]string{}
		for _, l := range f.GetMetric()[0].GetLabel() {
			labels[l.GetName()] = l.GetValue()
		}

		return labels
	}

	t.Fatalf("metric family %q was not gathered", name)

	return nil
}

func TestPluginInitWithoutSection(t *testing.T) {
	p := &Plugin{}

	err := p.Init(&staticConfigurer{}, discardLogger{})
	require.Error(t, err)
	assert.True(t, rrerrors.Is(rrerrors.Disabled, err))
}

func TestPluginInitUnmarshalFailure(t *testing.T) {
	p := &Plugin{}

	err := p.Init(&staticConfigurer{section: PluginName, err: errors.New("broken section")}, discardLogger{})
	require.ErrorContains(t, err, "broken section")
	assert.True(t, rrerrors.Is(rrerrors.Disabled, err))
}

func TestPluginInitUnknownCollectorType(t *testing.T) {
	p := &Plugin{}

	err := p.Init(&staticConfigurer{
		section: PluginName,
		cfg:     &Config{Collect: map[string]Collector{"metric": {Type: "gaugee"}}},
	}, discardLogger{})
	require.ErrorContains(t, err, "invalid metric type `gaugee` for `metric`")
}

func TestPluginInit(t *testing.T) {
	p := &Plugin{}

	require.NoError(t, p.Init(&staticConfigurer{
		section: PluginName,
		cfg:     &Config{Collect: map[string]Collector{"configured": {Type: Counter}}},
	}, discardLogger{}))

	assert.Equal(t, tcplisten.NewAddresses("127.0.0.1:2112"), p.cfg.Address)
	assert.Equal(t, PluginName, p.Name())
	assert.Equal(t, uint(1), p.Weight())
	assert.Len(t, p.Collects(), 1)
	assert.IsType(t, &rpc{}, p.RPC())

	// configured collectors are stored unregistered, Serve registers them
	stored, ok := p.collectors.Load("configured")
	require.True(t, ok)
	assert.False(t, stored.(*collector).registered)

	// the process and go collectors are registered by Init itself
	assert.Contains(t, gatheredNames(t, p.registry), "go_goroutines")
}

func TestPluginRegisterRejectsDuplicate(t *testing.T) {
	p := newTestPlugin()

	require.NoError(t, p.Register(prometheus.NewCounter(prometheus.CounterOpts{Name: "dup"})))
	require.Error(t, p.Register(prometheus.NewCounter(prometheus.CounterOpts{Name: "dup"})))
}

func TestPluginServe(t *testing.T) {
	p := newTestPlugin()
	p.cfg = &Config{Address: tcplisten.NewAddresses("127.0.0.1:0")}
	p.statProviders = []StatProvider{&gaugeProvider{name: "provided"}}
	p.collectors.Store("configured", &collector{col: prometheus.NewCounter(prometheus.CounterOpts{Name: "configured"})})
	p.collectors.Store("skipped", &collector{col: prometheus.NewCounter(prometheus.CounterOpts{Name: "skipped"}), registered: true})

	errCh := p.Serve()

	names := gatheredNames(t, p.registry)
	assert.Contains(t, names, "provided")
	assert.Contains(t, names, "configured")
	// the collector claims to be registered already, so Serve leaves it alone
	assert.NotContains(t, names, "skipped")

	require.NoError(t, p.Stop(t.Context()))
	assert.Empty(t, errCh)
}

func TestPluginServeBuiltinPrefixAndLabels(t *testing.T) {
	tests := []struct {
		name       string
		cfg        Config
		provider   StatProvider
		wantName   string
		wantLabels map[string]string
		wantErr    string
	}{
		{
			name:       "no prefix and no labels",
			provider:   &gaugeProvider{name: "provided"},
			wantName:   "provided",
			wantLabels: map[string]string{},
		},
		{
			name:       "prefix",
			cfg:        Config{Prefix: "myapp_"},
			provider:   &gaugeProvider{name: "provided"},
			wantName:   "myapp_provided",
			wantLabels: map[string]string{},
		},
		{
			name:       "labels",
			cfg:        Config{Labels: map[string]string{"service": "api"}},
			provider:   &gaugeProvider{name: "provided"},
			wantName:   "provided",
			wantLabels: map[string]string{"service": "api"},
		},
		{
			name:       "prefix and labels",
			cfg:        Config{Prefix: "myapp_", Labels: map[string]string{"service": "api"}},
			provider:   &gaugeProvider{name: "provided"},
			wantName:   "myapp_provided",
			wantLabels: map[string]string{"service": "api"},
		},
		{
			name:       "labels keep the variable labels of the provider",
			cfg:        Config{Labels: map[string]string{"service": "api"}},
			provider:   &gaugeVecProvider{name: "provided", label: "pid"},
			wantName:   "provided",
			wantLabels: map[string]string{"pid": "1", "service": "api"},
		},
		{
			name:     "label name used by the provider",
			cfg:      Config{Labels: map[string]string{"pid": "1"}},
			provider: &gaugeVecProvider{name: "provided", label: "pid"},
			wantErr:  `duplicate label names in constant and variable labels for metric "provided"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPlugin()
			p.cfg = &tt.cfg
			p.cfg.Address = tcplisten.NewAddresses("127.0.0.1:0")
			p.statProviders = []StatProvider{tt.provider}
			p.collectors.Store("configured", &collector{col: prometheus.NewCounter(prometheus.CounterOpts{Name: "configured"})})

			errCh := p.Serve()
			defer func() { require.NoError(t, p.Stop(t.Context())) }()

			if tt.wantErr != "" {
				select {
				case err := <-errCh:
					require.ErrorContains(t, err, tt.wantErr)
				case <-time.After(time.Second):
					t.Fatal("Serve did not report the registration error")
				}

				return
			}

			assert.Empty(t, errCh)
			assert.Equal(t, tt.wantLabels, gatheredLabels(t, p.registry, tt.wantName))
			// prefix and labels apply to stat providers only
			assert.Empty(t, gatheredLabels(t, p.registry, "configured"))
		})
	}
}

func TestPluginServeStatProviderConflict(t *testing.T) {
	p := newTestPlugin()
	p.cfg = &Config{Address: tcplisten.NewAddresses("127.0.0.1:0")}
	require.NoError(t, p.Register(prometheus.NewGauge(prometheus.GaugeOpts{Name: "provided"})))
	p.statProviders = []StatProvider{&gaugeProvider{name: "provided"}}

	err := <-p.Serve()
	require.Error(t, err)

	// the http server is never reached on this path
	assert.Nil(t, p.http)
	require.NoError(t, p.Stop(t.Context()))
}

func TestPluginServeConfiguredCollectorConflict(t *testing.T) {
	p := newTestPlugin()
	p.cfg = &Config{Address: tcplisten.NewAddresses("127.0.0.1:0")}
	require.NoError(t, p.Register(prometheus.NewCounter(prometheus.CounterOpts{Name: "configured"})))
	p.collectors.Store("configured", &collector{col: prometheus.NewCounter(prometheus.CounterOpts{Name: "configured"})})

	err := <-p.Serve()
	require.Error(t, err)

	require.NoError(t, p.Stop(t.Context()))
}

func TestPluginServeAddressInUse(t *testing.T) {
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	defer func() { _ = ln.Close() }()

	p := newTestPlugin()
	p.cfg = &Config{Address: tcplisten.NewAddresses(ln.Addr().String())}

	require.Error(t, <-p.Serve())
	require.NoError(t, p.Stop(t.Context()))
}

func TestPluginStopWithoutServer(t *testing.T) {
	p := newTestPlugin()

	require.NoError(t, p.Stop(t.Context()))
}

func TestPluginStopReportsShutdownFailure(t *testing.T) {
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	// the hook fires once the server has taken the connection into its active
	// set, which is what keeps Shutdown from returning right away
	tracked := make(chan struct{}, 1)

	p := newTestPlugin()
	p.http = &http.Server{
		Handler:           http.NewServeMux(),
		ReadHeaderTimeout: time.Second,
		ConnState: func(_ net.Conn, state http.ConnState) {
			if state != http.StateNew {
				return
			}

			select {
			case tracked <- struct{}{}:
			default:
			}
		},
	}

	served := make(chan struct{})
	go func() {
		defer close(served)
		_ = p.http.Serve(ln)
	}()

	var d net.Dialer
	conn, err := d.DialContext(t.Context(), "tcp", ln.Addr().String())
	require.NoError(t, err)

	defer func() { _ = conn.Close() }()

	<-tracked

	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond*50)
	defer cancel()

	require.ErrorContains(t, p.Stop(ctx), "error shutting down the metrics server")
	<-served
}

func TestPluginServeMultipleAddresses(t *testing.T) {
	p := newTestPlugin()
	p.cfg = &Config{Address: tcplisten.NewAddresses("127.0.0.1:0", "127.0.0.1:0")}
	require.NoError(t, p.Register(prometheus.NewGauge(prometheus.GaugeOpts{Name: "multi_metric"})))

	errCh := p.Serve()
	t.Cleanup(func() { require.NoError(t, p.Stop(t.Context())) })
	require.Len(t, p.listeners, 2)

	client := &http.Client{Timeout: 2 * time.Second}
	for _, ln := range p.listeners {
		require.Eventually(t, func() bool {
			req, reqErr := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+ln.Addr().String()+"/metrics", nil)
			if reqErr != nil {
				return false
			}
			resp, doErr := client.Do(req)
			if doErr != nil {
				return false
			}
			body, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			return readErr == nil && resp.StatusCode == http.StatusOK && strings.Contains(string(body), "multi_metric")
		}, 2*time.Second, 20*time.Millisecond)
	}

	require.NoError(t, p.Stop(t.Context()))
	assert.Empty(t, errCh)
}

type errCloseListener struct {
	net.Listener
	err error
}

func (l errCloseListener) Close() error { return l.err }

func TestInitInvalidDuplicateAddress(t *testing.T) {
	p := &Plugin{}
	err := p.Init(&staticConfigurer{
		section: PluginName,
		cfg:     &Config{Address: tcplisten.NewAddresses("127.0.0.1:2112", "127.0.0.1:2112")},
	}, discardLogger{})
	require.Error(t, err)
}

func TestPluginServeListenerErrorClosesServer(t *testing.T) {
	p := newTestPlugin()
	p.cfg = &Config{Address: tcplisten.NewAddresses("127.0.0.1:0", "127.0.0.1:0")}

	errCh := p.Serve()
	t.Cleanup(func() { _ = p.Stop(t.Context()) })

	require.Len(t, p.listeners, 2)
	require.NoError(t, p.listeners[0].Close())

	select {
	case serveErr := <-errCh:
		require.Error(t, serveErr)
	case <-time.After(5 * time.Second):
		t.Fatal("expected listener error from Serve")
	}

	require.NoError(t, p.Stop(t.Context()))
}

func TestPluginStopReturnsListenerCloseError(t *testing.T) {
	p := newTestPlugin()
	p.listeners = []net.Listener{errCloseListener{err: errors.New("close boom")}}

	require.ErrorContains(t, p.Stop(t.Context()), "close boom")
}
