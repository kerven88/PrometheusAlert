package main

import (
	"PrometheusAlert/internal/monitorconfig"
	"flag"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:9095", "HTTP listen address")
	dir := flag.String("dir", "", "absolute path to the configuration directory")
	reloadURL := flag.String("reload-url", "", "Prometheus or Alertmanager base URL")
	flag.Parse()
	api, err := monitorconfig.NewAPI(*dir, os.Getenv("MONITOR_CONFIG_TOKEN"), *reloadURL, os.Getenv("MONITOR_RELOAD_TOKEN"))
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/configs", api)
	server := &http.Server{
		Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second,
	}
	log.Printf("Listening on %s", *addr)
	log.Fatal(server.ListenAndServe())
}
