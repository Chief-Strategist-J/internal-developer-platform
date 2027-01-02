package main

import (
	"context"
	"errors"
	"flag"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	centralizedobservability "internal-developer-platform/src/features/centralized-observability"
	"internal-developer-platform/src/infra/config"
)

const probeRunnerSecretEnv = config.ProbeRunnerSecretEnv

// runProbeRunner serves the regional probe endpoint the platform calls; every value is the operator's.
func runProbeRunner(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("probe-runner", flag.ContinueOnError)
	listen := flags.String("listen", "", "address to listen on (required)")
	timeout := flags.Int("request-timeout-seconds", 0, "longest probe and header read in seconds (required)")
	cert := flags.String("tls-cert", "", "TLS certificate; omit both behind a TLS terminator")
	key := flags.String("tls-key", "", "TLS private key")
	private := flags.String("allowed-private-cidrs", "", "comma separated private ranges that may be probed")
	if err := flags.Parse(args); err != nil {
		return err
	}
	secret := config.ProbeRunnerSecret()
	if *listen == "" || *timeout < 1 || secret == "" || (*cert == "") != (*key == "") {
		return errors.New("probe-runner needs --listen, --request-timeout-seconds, " + probeRunnerSecretEnv + " and both or neither TLS file")
	}
	limit := time.Duration(*timeout) * time.Second
	server := &http.Server{Addr: *listen, ReadHeaderTimeout: limit, ReadTimeout: limit,
		Handler: centralizedobservability.NewProbeRunner(secret, limit, strings.Split(*private, ","))}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), limit)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	var err error
	if *cert != "" {
		err = server.ListenAndServeTLS(*cert, *key)
	} else {
		err = server.ListenAndServe()
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
