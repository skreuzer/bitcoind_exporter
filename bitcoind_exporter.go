package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/alecthomas/kingpin/v2"
	"github.com/btcsuite/btcd/rpcclient"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/prometheus/common/promslog"
	"github.com/prometheus/common/promslog/flag"
	"github.com/prometheus/common/version"
	"github.com/prometheus/exporter-toolkit/web"
	webflag "github.com/prometheus/exporter-toolkit/web/kingpinflag"
	"github.com/skreuzer/bitcoind_exporter/collector"
)

var (
	toolkitFlags = webflag.AddFlags(kingpin.CommandLine, ":9960")

	metricsPath = kingpin.Flag(
		"web.telemetry-path",
		"Path under which to expose metrics.",
	).Default("/metrics").String()

	rpcServer = kingpin.Flag(
		"bitcoind.rpc-address",
		"Address of the bitcoind RPC server",
	).OverrideDefaultFromEnvar("BITCOIND_RPC_ADDRESS").Default("localhost:8332").String()

	rpcUser = kingpin.Flag(
		"bitcoind.rpc-user",
		"Username for JSON-RPC connections",
	).OverrideDefaultFromEnvar("BITCOIND_RPC_USER").Required().String()

	rpcPassword = kingpin.Flag(
		"bitcoind.rpc-password",
		"Password for JSON-RPC connections",
	).OverrideDefaultFromEnvar("BITCOIND_RPC_PASSWORD").Required().String()

	rpcTls = kingpin.Flag(
		"bitcoind.rpc-tls",
		"Enable TLS for RPC connections",
	).OverrideDefaultFromEnvar("BITCOIND_RPC_TLS").Default("false").Bool()

	rpcCaCert = kingpin.Flag(
		"bitcoind.rpc-ca-cert",
		"Path to CA certificate file for TLS connections (for self-signed certs)",
	).OverrideDefaultFromEnvar("BITCOIND_RPC_CA_CERT").String()

	disableExporterMetrics = kingpin.Flag(
		"web.disable-exporter-metrics",
		"Exclude metrics about the exporter (promhttp_*, process_*, go_*)",
	).Default("false").Bool()

	collectorBlockchain = kingpin.Flag(
		"collector.blockchain",
		"Enable the blockchain collector (default: true)",
	).Default("true").Bool()

	collectorNetwork = kingpin.Flag(
		"collector.network",
		"Enable the network collector (default: true)",
	).Default("true").Bool()

	collectorMempool = kingpin.Flag(
		"collector.mempool",
		"Enable the mempool collector (default: true)",
	).Default("true").Bool()

	collectorMining = kingpin.Flag(
		"collector.mining",
		"Enable the mining collector (default: true)",
	).Default("true").Bool()

	collectorUtxo = kingpin.Flag(
		"collector.utxo",
		"Enable the UTXO collector (default: false, warning: expensive operation)",
	).Default("false").Bool()

	collectorMemory = kingpin.Flag(
		"collector.memory",
		"Enable the memory collector (default: true)",
	).Default("true").Bool()

	collectorPeer = kingpin.Flag(
		"collector.peer",
		"Enable the peer collector (default: true)",
	).Default("true").Bool()

	collectorRpc = kingpin.Flag(
		"collector.rpc",
		"Enable the RPC collector (default: true)",
	).Default("true").Bool()

	collectorVersion = kingpin.Flag(
		"collector.version",
		"Enable the version collector (default: true)",
	).Default("true").Bool()

	collectorUptime = kingpin.Flag(
		"collector.uptime",
		"Enable the uptime collector (default: true)",
	).Default("true").Bool()

	collectorBlockStats = kingpin.Flag(
		"collector.blockstats",
		"Enable the blockstats collector (default: true)",
	).Default("true").Bool()
)

func main() {
	os.Exit(run())
}

func run() int {
	promslogConfig := &promslog.Config{}
	flag.AddFlags(kingpin.CommandLine, promslogConfig)
	kingpin.Version(version.Print("bitcoind_exporter"))
	kingpin.HelpFlag.Short('h')
	kingpin.Parse()

	logger := promslog.New(promslogConfig)

	logger.Info("Starting bitcoind_exporter", "version", version.Info())
	logger.Info("Build context", "build_context", version.BuildContext())

	// Log enabled collectors
	var enabledCollectors []string
	if *collectorBlockchain {
		enabledCollectors = append(enabledCollectors, "blockchain")
	}
	if *collectorNetwork {
		enabledCollectors = append(enabledCollectors, "network")
	}
	if *collectorMempool {
		enabledCollectors = append(enabledCollectors, "mempool")
	}
	if *collectorMining {
		enabledCollectors = append(enabledCollectors, "mining")
	}
	if *collectorUtxo {
		enabledCollectors = append(enabledCollectors, "utxo")
	}
	if *collectorMemory {
		enabledCollectors = append(enabledCollectors, "memory")
	}
	if *collectorPeer {
		enabledCollectors = append(enabledCollectors, "peer")
	}
	if *collectorRpc {
		enabledCollectors = append(enabledCollectors, "rpc")
	}
	if *collectorVersion {
		enabledCollectors = append(enabledCollectors, "version")
	}
	if *collectorUptime {
		enabledCollectors = append(enabledCollectors, "uptime")
	}
	if *collectorBlockStats {
		enabledCollectors = append(enabledCollectors, "blockstats")
	}
	logger.Info("Enabled collectors", "collectors", strings.Join(enabledCollectors, ", "))

	rpcClientConfig := &rpcclient.ConnConfig{
		Host:         *rpcServer,
		User:         *rpcUser,
		Pass:         *rpcPassword,
		HTTPPostMode: true,
		DisableTLS:   !*rpcTls,
	}

	if *rpcTls {
		if *rpcCaCert != "" {
			certPEM, err := os.ReadFile(*rpcCaCert)
			if err != nil {
				logger.Error("Failed to read CA certificate file", "err", err)
				return 1
			}
			rpcClientConfig.Certificates = certPEM
			logger.Info("Loaded CA certificate", "path", *rpcCaCert)
		}
	}

	client, err := rpcclient.New(rpcClientConfig, nil)
	if err != nil {
		logger.Error("Failed to create RPC client", "err", err)
		return 1
	}
	defer client.Shutdown()

	registry := prometheus.NewRegistry()

	if *collectorBlockchain {
		registry.MustRegister(collector.NewBlockChainCollector(client, logger))
	}
	if *collectorNetwork {
		registry.MustRegister(collector.NewNetworkCollector(client, logger))
	}
	if *collectorMempool {
		registry.MustRegister(collector.NewMemPoolCollector(client, logger))
	}
	if *collectorMining {
		registry.MustRegister(collector.NewMiningCollector(client, logger))
	}
	if *collectorUtxo {
		registry.MustRegister(collector.NewUtxoCollector(client, logger))
	}
	if *collectorMemory {
		registry.MustRegister(collector.NewMemoryCollector(client, logger))
	}
	if *collectorPeer {
		registry.MustRegister(collector.NewPeerCollector(client, logger))
	}
	if *collectorRpc {
		registry.MustRegister(collector.NewRpcCollector(client, logger))
	}
	if *collectorVersion {
		registry.MustRegister(collector.NewVersionCollector(client, logger))
	}
	if *collectorUptime {
		registry.MustRegister(collector.NewUptimeCollector(client, logger))
	}
	if *collectorBlockStats {
		registry.MustRegister(collector.NewBlockStatsCollector(client, logger))
	}

	gatherers := prometheus.Gatherers{registry}
	if !*disableExporterMetrics {
		gatherers = append(gatherers, prometheus.DefaultGatherer)
	}

	mux := http.NewServeMux()
	mux.Handle(*metricsPath, promhttp.HandlerFor(gatherers, promhttp.HandlerOpts{}))

	landingPage, err := web.NewLandingPage(web.LandingConfig{
		Name:        "bitcoind_exporter",
		Description: "Prometheus exporter for bitcoind metrics",
		Version:     version.Info(),
		Links: []web.LandingLinks{
			{
				Address: *metricsPath,
				Text:    "Metrics",
			},
		},
	})
	if err != nil {
		logger.Error("Failed to create landing page", "err", err)
		return 1
	}
	mux.Handle("/", landingPage)

	server := &http.Server{Handler: mux}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- web.ListenAndServe(server, toolkitFlags, logger)
	}()

	select {
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("Server error", "err", err)
			return 1
		}
		return 0
	case <-ctx.Done():
		logger.Info("Shutting down server...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("Server shutdown error", "err", err)
			return 1
		}
		return 0
	}
}
