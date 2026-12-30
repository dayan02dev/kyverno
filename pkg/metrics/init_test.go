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
