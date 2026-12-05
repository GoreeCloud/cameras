package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/GoreeCloud/cameras/internal/nvr"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:8789", "loopback address")
	data := flag.String("data", "data", "private recording directory")
	web := flag.String("web-dir", "apps/web/dist", "built static web root")
	flag.Parse()
	if !nvr.LoopbackAddress(*addr) {
		log.Fatal("only IPv4 loopback allowed in preview")
	}
	store, e := nvr.OpenStore(*data)
	if e != nil {
		log.Fatal(e)
	}
	h, e := nvr.Handler(store, os.Getenv("CAMERAS_TOKEN"), *addr, *web)
	if e != nil {
		log.Fatal(e)
	}
	s := nvr.Server(h, *addr)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.Shutdown(c)
	}()
	fmt.Println("GoreeCloud Cameras " + nvr.Version + " synthetic-only at http://" + *addr)
	if e = s.ListenAndServe(); !errors.Is(e, http.ErrServerClosed) {
		log.Fatal(e)
	}
}
