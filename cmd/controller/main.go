package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/gatehold/gateway/internal/config"
	"github.com/gatehold/gateway/internal/server"
	"github.com/gatehold/gateway/pkg/logger"
	"github.com/gatehold/gateway/pkg/version"
	"go.uber.org/zap"
)

func main() {
	// Version flag
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(versionLine())
		os.Exit(0)
	}
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		panic("failed to load configuration: " + err.Error())
	}

	// Initialize SOAJS logger
	logCfg := logger.Config{
		Level:       cfg.LogLevel,
		ServiceName: cfg.ServiceName,
		ServicePort: cfg.ServicePort,
		Environment: cfg.Environment,
		Format:      getLogFormat(),
	}

	log, err := logger.New(logCfg)
	if err != nil {
		panic("failed to initialize logger: " + err.Error())
	}
	defer log.Sync()

	logStart(log.Logger)

	// Create server
	srv := server.New(cfg, log.Logger)

	// Setup graceful shutdown
	ctx, cancel := signal.NotifyContext(
		context.Background(),
		syscall.SIGINT,
		syscall.SIGTERM,
	)
	defer cancel()

	// Run server
	if err := srv.Run(ctx); err != nil {
		log.Error("server error", zap.Error(err))
		os.Exit(1)
	}
}

// versionLine is what -version prints; the version is pkg/version/version.json, the one
// source the start line, /heartbeat and the MCP serverInfo also read.
func versionLine() string {
	return "gateway version " + version.Get()
}

// logStart logs the start line with the version from pkg/version/version.json.
func logStart(log *zap.Logger) {
	log.Info("starting SOAJS controller", zap.String("version", version.Get()))
}

// getLogFormat returns log format based on environment
func getLogFormat() string {
	if os.Getenv("SOAJS_LOG_FORMAT") == "console" {
		return "console"
	}
	// Default to JSON for production
	if os.Getenv("SOAJS_ENV") == "dev" || os.Getenv("SOAJS_ENV") == "development" {
		return "console"
	}
	return "json"
}
