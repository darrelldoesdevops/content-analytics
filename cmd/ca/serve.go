package main

import (
	"context"
	"errors"
	"flag"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/page"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func init() {
	addCommand("serve", command{
		synopsis: "ca serve [--port N]",
		note:     "serve answers the decision page's screens as JSON on 127.0.0.1 only (default port 8047), reading store.sqlite and never writing it: /api/home, /api/pieces/{piece} and the Batch read, /api/batches/{batch}/check-ins/{check_in} and .../labels",
		line:     110,
		noteLine: 60,
		run:      serve,
	})
}

func listen(port int) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

func serve(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error {
	port := fs.Int("port", 8047, "port on 127.0.0.1; 0 picks a free one")
	if _, err := parse(fs, args, 0); err != nil {
		return err
	}
	db, err := store.Open(*data)
	if err != nil {
		return err
	}
	_ = db.Close()
	ln, err := listen(*port)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: page.Handler(*data, now), ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	out.printf("serving %s read-only at http://%s/api/home and /api/pieces/{piece}; Ctrl-C stops it\n", filepath.Join(*data, store.File), ln.Addr())
	if out.err != nil {
		return out.err
	}
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
