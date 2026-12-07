package main

import (
	"context"
	"errors"
	"flag"
	"net"
	"net/http"
	"time"

	"github.com/webermarci/act"
)

func serveCommand(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := flags.String("addr", "127.0.0.1:8080", "listen address")

	if err := flags.Parse(args); err != nil {
		return err
	}

	if flags.NArg() != 1 {
		return errors.New("serve requires a task root directory")
	}

	handler := act.NewHTTPHandler(flags.Arg(0))
	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext: func(net.Listener) context.Context {
			return ctx
		},
	}

	done := make(chan error, 1)
	go func() {
		done <- server.ListenAndServe()
	}()

	var serveErr error
	select {
	case serveErr = <-done:
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	httpDone := make(chan error, 1)
	go func() {
		httpDone <- server.Shutdown(shutdown)
	}()

	runErr := handler.Shutdown(shutdown)

	return errors.Join(serveErr, runErr, <-httpDone)
}
