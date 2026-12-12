//go:build dev

// Command bookings serves the synthetic planner on loopback only.
package main

import (
	"context"
	"github.com/uppertoe/vps-app-kit/serve"
	"github.com/uppertoe/vps-app-template/internal/config"
	"github.com/uppertoe/vps-app-template/internal/store/planner"
	"github.com/uppertoe/vps-app-template/internal/web"
	"log"
	"os"
	"time"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	ctx := context.Background()
	const addr = "127.0.0.1:8186"
	const dir = "./data/bookings"
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	st, err := planner.Open(ctx, dir)
	if err != nil {
		return err
	}
	defer st.Close()
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		return err
	}
	srv, err := web.New(web.Deps{Config: config.Config{PublicURL: "http://" + addr, Zone: zone}, Site: web.Site{Name: "bookings", Title: "South Bay Bookings", Organisation: "South Bay Sailing Club", ContactEmail: "club@club.example.invalid", Planner: true}})
	if err != nil {
		return err
	}
	return serve.RunWith(ctx, serve.Options{Addr: addr, Handler: srv.Handler(), Log: serve.Logger()})
}
