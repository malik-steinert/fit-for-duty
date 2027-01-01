// Package app is the whole server of Fit for Duty: the diary, its database, the API and the interface it serves.
package app

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // TZ works in an image that contains nothing but this program
)

// Main runs the program with the arguments after its name: none serves the diary, "healthcheck" asks a running one,
// "reset-password NAME" gives an account a new password, "version" says which release this is.
func Main(args []string) error {
	if len(args) == 0 {
		return run()
	}
	var err error
	switch args[0] {
	case "healthcheck":
		err = healthcheck()
	case "reset-password":
		err = resetPassword(args[1:], os.Stdout)
	case "version":
		fmt.Println(Version)
	default:
		err = fmt.Errorf("usage: %s [healthcheck | reset-password NAME | version]", os.Args[0])
	}
	return err
}

func run() error {
	settings, err := loadSettings() // before giving up root, secret files may be readable by root only
	if err != nil {
		return err
	}
	syscall.Umask(0o077) // the diary and its copies are nobody else's business
	if err := dropRoot(settings.Database.Path); err != nil {
		return err
	}
	store, err := OpenStore(settings.Database)
	if err != nil {
		return err
	}
	defer store.Close()

	site := NewApp(store, settings.Auth, settings.AI, settings.Sealer, settings.Products)
	server := &http.Server{
		Addr:              settings.Addr,
		Handler:           site,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	server.RegisterOnShutdown(site.Close) // or stopping would wait for every page that is open somewhere
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	log.Printf("listening on %s, database: %s", server.Addr, settings.Database.Type)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	grace, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return server.Shutdown(grace)
}

// healthcheck is for Docker, the image has no shell and no curl.
func healthcheck() error {
	host, port, err := net.SplitHostPort(envOr("FFD_ADDR", "127.0.0.1:8080"))
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	client := http.Client{Timeout: 5 * time.Second}
	response, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return err
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", response.StatusCode)
	}
	return nil
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
