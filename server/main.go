package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	static := flag.String("web", "web/dist", "built web app directory")
	workers := flag.Int("workers", 2, "maximum concurrent analysis jobs")
	uploadMB := flag.Int64("upload-mb", 30, "maximum uploaded file size in MiB")
	workbookMB := flag.Int64("workbook-mb", 128, "maximum uncompressed workbook size in MiB")
	ttl := flag.Duration("ttl", 2*time.Hour, "time before uploads and finished jobs expire")
	flag.Parse()
	if *workers < 1 || *workers > 12 || *uploadMB < 1 || *uploadMB > 500 || *workbookMB < 1 ||
		*workbookMB > 2000 || *ttl < time.Minute || *ttl > 7*24*time.Hour {
		log.Fatal("choose valid worker, file-size, and expiry limits")
	}
	a, err := newApp(*workers, *uploadMB<<20, *workbookMB<<20, *ttl)
	if err != nil {
		log.Fatal(err)
	}
	defer a.close()
	var front http.Handler
	if *static != "" {
		front = http.FileServer(http.Dir(*static))
	}
	writeTimeout := 2 * time.Minute
	if cloudEnabled() {
		writeTimeout = 280 * time.Second
	}
	server := &http.Server{
		Addr: *addr, Handler: a.routes(front), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 2 * time.Minute, WriteTimeout: writeTimeout, IdleTimeout: 60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	finished := make(chan error, 1)
	go func() {
		finished <- server.ListenAndServe()
	}()
	log.Printf("Peak Time Checker is listening on http://%s", *addr)
	select {
	case err := <-finished:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server stopped: %v", err)
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			server.Close()
		}
	}
}
