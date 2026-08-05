package dynamicrecords

import (
	"sync"

	"github.com/coredns/coredns/plugin"
	"github.com/prometheus/client_golang/prometheus"
)

var (
	metricsOnce       sync.Once
	bufferLookupCount = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: plugin.Namespace,
			Subsystem: pluginName,
			Name:      "buffer_lookup_count_total",
			Help:      "Number of buffer lookups for DNS query responses, labeled by hit/miss result and downstream rcode",
		},
		[]string{"result"},
	)

	operationsCount = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: plugin.Namespace,
			Subsystem: pluginName,
			Name:      "operations_count_total",
			Help:      "Number of add/remove operations via the API, labeled by operation type, transport protocol, and result",
		},
		[]string{"operation", "protocol", "result"},
	)
	errorCount = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: plugin.Namespace,
		Subsystem: pluginName,
		Name:      "errors_total",
		Help:      "Total errors returned by the downstream plugin.",
	}, []string{"server"})
)

func init() {
	prometheus.MustRegister(bufferLookupCount)
	prometheus.MustRegister(operationsCount)
	prometheus.MustRegister(errorCount)
}
