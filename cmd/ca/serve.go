package main

import (
	"bytes"
	"context"
	"database/sql"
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
		note:     "serve answers the decision page on 127.0.0.1 only (default port 8047): open http://127.0.0.1:8047/ in a browser. Each screen is also JSON: /api/home, /api/pieces/{piece} and the Batch read, /api/batches/{batch}/check-ins/{check_in} and .../labels. Each step gives numbers_digest. Its one write, POST .../calls, saves a Call into store.sqlite and commits store.sql like any write, only if both steps still match the step1_digest and step2_digest it sends; --no-push only commits. It applies any migrations the store lacks when it starts",
		line:     110,
		noteLine: 60,
		run:      serve,
	})
}

func listen(port int) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

func serve(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error {
	h, ln, err := prepareServe(fs, data, args, out, now)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	out.printf("serving %s at http://%s/ (JSON under /api); only a Call writes; Ctrl-C stops it\n", filepath.Join(*data, store.File), ln.Addr())
	if out.err != nil {
		return out.err
	}
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func prepareServe(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) (*page.Server, net.Listener, error) {
	port := fs.Int("port", 8047, "port on 127.0.0.1; 0 picks a free one")
	noPush := fs.Bool("no-push", false, "commit store.sql in --data after a Call but do not push it")
	if _, err := parse(fs, args, 0); err != nil {
		return nil, nil, err
	}
	db, err := store.Open(*data)
	if err != nil {
		return nil, nil, err
	}
	pending, err := store.NeedsMigration(db)
	_ = db.Close()
	if err != nil {
		return nil, nil, err
	}
	if pending {
		if err := locked(*data, "serve (applying migrations)", func() error {
			db, err := store.OpenRecord(*data)
			if err != nil {
				return err
			}
			return db.Close()
		}); err != nil {
			return nil, nil, err
		}
	}
	ln, err := listen(*port)
	if err != nil {
		return nil, nil, err
	}
	h := page.Handler(*data, now)
	h.Save = saveCall(*data, !*noPush, out)
	return h, ln, nil
}

func saveCall(data string, push bool, out *printer) func(string, string, func(*sql.DB) (int64, error)) (int64, string, error) {
	return func(batch, checkIn string, write func(*sql.DB) (int64, error)) (int64, string, error) {
		var id int64
		var backup bytes.Buffer
		ran := false
		err := locked(data, "serve (saving a Call)", func() error {
			ran = true
			db, err := store.OpenRecord(data)
			if err != nil {
				return err
			}
			defer func() { _ = db.Close() }()
			if id, err = write(db); err != nil {
				return err
			}
			if err := dumpAndSave(&printer{w: &backup}, db, data, push, false, fmt.Sprintf("call %s %s", batch, checkIn)); err != nil {
				return fmt.Errorf("call %d is in %s: %w", id, store.File, err)
			}
			out.printf("saved call %d for %s %s\n%s", id, batch, checkIn, backup.String())
			return nil
		})
		if err != nil && !ran {
			err = page.Busy(err)
		}
		return id, strings.TrimSpace(backup.String()), err
	}
}
