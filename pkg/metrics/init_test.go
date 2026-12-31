package metrics

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-logr/logr"
	"github.com/kyverno/kyverno/pkg/config"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	// registers controller-runtime's controller metrics, including its Go and
	// process collectors, in crmetrics.Registry, as the Kyverno binaries do
	_ "sigs.k8s.io/controller-runtime/pkg/certwatcher"
	_ "sigs.k8s.io/controller-runtime/pkg/controller"
)

func TestInitMetrics_PrometheusEndpointServesBothRegistries(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, _, mux, _, err := InitMetrics(ctx, false, "prometheus", 8000, "", config.NewDefaultMetricsConfiguration(), "", nil, nil, nil, "", "", "", logr.Discard())
	require.NoError(t, err)
	require.NotNil(t, mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, config.MetricsPath, nil))
	body, _ := io.ReadAll(rec.Body)

	assert.Equal(t, http.StatusOK, rec.Code, string(body))
	assert.Equal(t, 1, strings.Count(string(body), "# TYPE go_gc_duration_seconds "))
	// controller-runtime's own families are still served from its registry
	assert.Contains(t, string(body), "# TYPE certwatcher_read_certificate_total ")
}

func TestUniqueGatherers_MergesSeriesOfSharedFamily(t *testing.T) {
	newRegistry := func(labelValues ...string) *prometheus.Registry {
		reg := prometheus.NewRegistry()
		c := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "shared_total", Help: "shared"}, []string{"source"})
		for _, v := range labelValues {
			c.WithLabelValues(v).Inc()
		}
		reg.MustRegister(c)
		return reg
	}
	families, err := uniqueGatherers{newRegistry("a", "both"), newRegistry("b", "both")}.Gather()
	require.NoError(t, err)
	require.Len(t, families, 1)
	var got []string
	for _, m := range families[0].GetMetric() {
		got = append(got, m.GetLabel()[0].GetValue())
	}
	// distinct series from both registries are kept, the identical one once
	assert.ElementsMatch(t, []string{"a", "b", "both"}, got)
}

func TestUniqueGatherers_SkipsFamilyWithConflictingType(t *testing.T) {
	counter := prometheus.NewRegistry()
	counter.MustRegister(prometheus.NewCounter(prometheus.CounterOpts{Name: "conflict", Help: "c"}))
	gauge := prometheus.NewRegistry()
	gauge.MustRegister(prometheus.NewGauge(prometheus.GaugeOpts{Name: "conflict", Help: "g"}))
	families, err := uniqueGatherers{counter, gauge}.Gather()
	require.NoError(t, err)
	require.Len(t, families, 1)
	assert.Equal(t, dto.MetricType_COUNTER, families[0].GetType())
	assert.Len(t, families[0].GetMetric(), 1)
}
