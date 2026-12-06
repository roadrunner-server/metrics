package metrics

import (
	"fmt"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/roadrunner-server/tcplisten"
)

// Config configures metrics service.
type Config struct {
	// Address to listen
	Address tcplisten.Addresses `mapstructure:"address"`
	// Prefix is prepended to the names of the metrics provided by other plugins.
	Prefix string `mapstructure:"prefix"`
	// Labels are added as constant labels to the metrics provided by other plugins.
	Labels map[string]string `mapstructure:"labels"`
	// Collect defines application-specific metrics.
	Collect map[string]Collector `mapstructure:"collect"`
}

type NamedCollector struct {
	// Name of the collector
	Name string `json:"name"`
	// Collector structure
	Collector `json:"collector"`
}

// CollectorType represents prometheus collector types
type CollectorType string

const (
	// Histogram type
	Histogram CollectorType = "histogram"
	// Gauge type
	Gauge CollectorType = "gauge"
	// Counter type
	Counter CollectorType = "counter"
	// Summary type
	Summary CollectorType = "summary"
)

// Collector describes a single application specific metric.
type Collector struct {
	// Namespace of the metric.
	Namespace string `json:"namespace,omitempty"`
	// Subsystem of the metric.
	Subsystem string `json:"subsystem,omitempty"`
	// Collector type (histogram, gauge, counter, summary).
	Type CollectorType `json:"type"`
	// Help of collector.
	Help string `json:"help"`
	// Labels for vectorized metrics.
	Labels []string `json:"labels"`
	// Buckets for histogram metric.
	Buckets []float64 `json:"buckets"`
	// Objectives for the summary opts
	Objectives map[float64]float64 `json:"objectives,omitempty"`
}

// register application specific metrics.
func (c *Config) getCollectors() (map[string]*collector, error) {
	if c.Collect == nil {
		return nil, nil
	}

	collectors := make(map[string]*collector)

	for name, m := range c.Collect {
		promCol, err := buildPromCollector(&NamedCollector{Name: name, Collector: m})
		if err != nil {
			return nil, fmt.Errorf("invalid metric type `%s` for `%s`", m.Type, name)
		}

		collectors[name] = &collector{col: promCol}
	}

	return collectors, nil
}

// builtinRegisterer wraps reg so that the metrics provided by other plugins get the configured prefix and labels.
func (c *Config) builtinRegisterer(reg prometheus.Registerer) prometheus.Registerer {
	if c.Prefix != "" {
		reg = prometheus.WrapRegistererWithPrefix(c.Prefix, reg)
	}

	if len(c.Labels) != 0 {
		reg = prometheus.WrapRegistererWith(c.Labels, reg)
	}

	return reg
}

func (c *Config) InitDefaults() {
	if c.Address.IsEmpty() {
		c.Address = tcplisten.NewAddresses("127.0.0.1:2112")
	}
}

// Valid validates the metrics configuration.
func (c *Config) Valid() error {
	return tcplisten.ValidateAddresses(c.Address.Slice())
}
