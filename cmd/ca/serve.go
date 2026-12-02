package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/page"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func init() {
	addCommand("serve", command{
		synopsis: "ca serve [--port N]",
		note:     "serve answers the decision page's screens as JSON on 127.0.0.1 only (default port 8047): /api/home, /api/pieces/{piece} and the Batch read, /api/batches/{batch}/check-ins/{check_in} and .../labels. Its one write, POST .../calls, saves a Call into store.sqlite and commits store.sql like any write; --no-push only commits",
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
	noPush := fs.Bool("no-push", false, "commit store.sql in --data after a Call but do not push it")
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
	h := page.Handler(*data, now)
	h.Save = saveCall(*data, !*noPush, out)
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	out.printf("serving %s at http://%s/api/home; only a Call writes; Ctrl-C stops it\n", filepath.Join(*data, store.File), ln.Addr())
	if out.err != nil {
		return out.err
	}
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func saveCall(data string, push bool, out *printer) func(store.Call) (int64, string, error) {
	return func(c store.Call) (int64, string, error) {
		var id int64
		var backup bytes.Buffer
		err := locked(data, "serve (saving a Call)", func() error {
			db, err := store.OpenRecord(data)
			if err != nil {
				return err
			}
			defer func() { _ = db.Close() }()
			if id, err = store.InsertCall(db, c); err != nil {
				return err
			}
			if err := dumpAndSave(&printer{w: &backup}, db, data, push, false, fmt.Sprintf("call %s %s", c.Batch, c.CheckIn)); err != nil {
				return fmt.Errorf("call %d is in %s: %w", id, store.File, err)
			}
			out.printf("saved call %d for %s %s\n%s", id, c.Batch, c.CheckIn, backup.String())
			return nil
		})
		return id, strings.TrimSpace(backup.String()), err
	}
}
