package collector

import (
	"github.com/btcsuite/btcd/rpcclient"
	"github.com/prometheus/client_golang/prometheus"
	"log/slog"
	"time"
)

type networkCollector struct {
	client          *rpcclient.Client
	connectionCount *prometheus.Desc
	netSentBytes    *prometheus.Desc
	netRecvBytes    *prometheus.Desc
	logger          *slog.Logger
	collector       string
}

func NewNetworkCollector(rpcClient *rpcclient.Client, logger *slog.Logger) *networkCollector {

	return &networkCollector{
		client:    rpcClient,
		logger:    logger,
		collector: "network",
		netRecvBytes: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "network", "receive_bytes_total"),
			"Total bytes received.",
			nil, nil),
		netSentBytes: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "network", "sent_bytes_total"),
			"Total bytes sent.",
			nil, nil),
		connectionCount: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "network", "connections_count"),
			"The number of connections to other nodes.",
			nil, nil),
	}
}

func (c *networkCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.connectionCount
	ch <- c.netSentBytes
	ch <- c.netRecvBytes
}

func (c *networkCollector) Collect(ch chan<- prometheus.Metric) {
	collectTime := time.Now()

	getNetTotals, err := c.client.GetNetTotals()
	if err != nil {
		c.logger.Error("Failed to get network totals", "err", err, "method", "GetNetTotals")
		ch <- prometheus.MustNewConstMetric(collectError, prometheus.GaugeValue, 1, c.collector)
		return
	}
	ch <- prometheus.MustNewConstMetric(c.netRecvBytes, prometheus.CounterValue, float64(getNetTotals.TotalBytesRecv))
	ch <- prometheus.MustNewConstMetric(c.netSentBytes, prometheus.CounterValue, float64(getNetTotals.TotalBytesSent))

	getConnectionCount, err := c.client.GetConnectionCount()
	if err != nil {
		c.logger.Error("Failed to get connection count", "err", err, "method", "GetConnectionCount")
		ch <- prometheus.MustNewConstMetric(collectError, prometheus.GaugeValue, 1, c.collector)
		return
	}
	ch <- prometheus.MustNewConstMetric(c.connectionCount, prometheus.GaugeValue, float64(getConnectionCount))
	ch <- prometheus.MustNewConstMetric(collectError, prometheus.GaugeValue, 0, c.collector)
	ch <- prometheus.MustNewConstMetric(collectDuration, prometheus.GaugeValue, time.Since(collectTime).Seconds(), c.collector)
}
