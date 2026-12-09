package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/escapist001/shtrikhpara/internal/studioserver"
)

func main() {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	addr := flag.String("addr", "127.0.0.1:8077", "listen address on loopback")
	data := flag.String("data", filepath.Join(cache, "shtrikhpara-studio"), "data directory when using disk storage")
	dist := flag.String("dist", "", "optional directory with built web application")
	database := flag.String("database-url", os.Getenv("STUDIO_DATABASE_URL"), "PostgreSQL connection string (or STUDIO_DATABASE_URL)")
	flag.Parse()
	if err := run(*addr, *data, *dist, *database); err != nil {
		log.Fatal(err)
	}
}

func run(addr, data, dist, database string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || (host != "localhost" && !net.ParseIP(host).IsLoopback()) {
		return errors.New("studio-server must listen on a loopback address")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var store *studioserver.Store
	if database != "" {
		dbContext, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		store, err = studioserver.OpenPostgres(dbContext, database)
	} else {
		store, err = studioserver.OpenDisk(data)
	}
	if err != nil {
		return err
	}
	defer store.Close()
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	server := http.Server{
		Handler:           studioserver.NewHandler(store, dist),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	fmt.Printf("Studio available at http://%s\n", listener.Addr())
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
