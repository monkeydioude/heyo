// Command loadtest hammers a running heyo and stops at the first sign that it
// breaks. See internal/loadtest and README.md next to this file.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/monkeydioude/heyo/internal/loadtest"
	"github.com/monkeydioude/heyo/pkg/rpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Exit codes.
const (
	exitPass    = 0
	exitFail    = 1 // heyo broke a criterion
	exitTrouble = 2 // bad flags, or the run could not be done
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseFlags(args, stderr)
	if err != nil {
		return exitTrouble
	}
	brokers, closeConns, err := dial(opts.addr, opts.conns)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitTrouble
	}
	defer closeConns()
	log.SetOutput(io.Discard) // grpc logs would flood the report

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = loadtest.Run(ctx, opts.cfg, loadtest.Deps{
		Brokers: brokers,
		Probe:   loadtest.NewHTTPProbe(opts.httpURL),
		Out:     stdout,
	})
	return exitCode(err, stderr)
}

// dial opens n gRPC connections to heyo, so the load is spread like it is
// with many services.
func dial(addr string, n int) ([]rpc.BrokerClient, func(), error) {
	var conns []*grpc.ClientConn
	closeAll := func() {
		for _, c := range conns {
			c.Close()
		}
	}
	brokers := make([]rpc.BrokerClient, 0, n)
	for range n {
		conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			closeAll()
			return nil, nil, fmt.Errorf("cannot connect to %s: %w", addr, err)
		}
		conns = append(conns, conn)
		brokers = append(brokers, rpc.NewBrokerClient(conn))
	}
	return brokers, closeAll, nil
}

func exitCode(err error, stderr io.Writer) int {
	var failure *loadtest.Failure
	switch {
	case err == nil:
		return exitPass
	case errors.As(err, &failure):
		return exitFail
	default:
		fmt.Fprintln(stderr, "loadtest:", err)
		return exitTrouble
	}
}
