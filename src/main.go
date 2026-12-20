package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"mcgrid/app"
	"mcgrid/iface"
	"mcgrid/infra"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	addr := env("MCGRID_ADDR", "127.0.0.1:8080")
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	a, err := app.New(infra.FileStore{Path: filepath.Join(env("MCGRID_DATA", "data"), "stations.json")}, infra.V2{}, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{
		Addr: addr, Handler: iface.Handler(a, os.Getenv("MCGRID_ADMIN_PASSWORD")),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
	}
	go func() {
		log.Printf("MCGrid http://%s", srv.Addr)
		if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Println(err)
			cancel()
		}
	}()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			a.Tick(time.Now())
		case <-ctx.Done():
			timeout, stop := context.WithTimeout(context.Background(), 10*time.Second)
			defer stop()
			if err := srv.Shutdown(timeout); err != nil {
				log.Println(err)
			}
			if err := a.CloseAt(time.Now()); err != nil {
				log.Println(err)
			}
			return
		}
	}
}
