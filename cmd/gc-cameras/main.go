package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/GoreeCloud/cameras/internal/nvr"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"
)

func main() {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "gc-cameras [-data dir] [-url http://127.0.0.1:8789] fixture-record | status | cameras | recordings")
	}
	data := flag.String("data", "data", "private fixture directory")
	endpoint := flag.String("url", "http://127.0.0.1:8789", "local endpoint")
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	switch flag.Arg(0) {
	case "fixture-record":
		s, e := nvr.OpenStore(*data)
		if e != nil {
			log.Fatal(e)
		}
		r, e := s.RecordFixture(context.Background())
		if e != nil {
			log.Fatal(e)
		}
		json.NewEncoder(os.Stdout).Encode(r)
	case "status", "cameras", "recordings":
		u, e := url.Parse(*endpoint)
		if e != nil || u.Scheme != "http" || !nvr.LoopbackAddress(u.Host) || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			log.Fatal("use exact loopback HTTP endpoint")
		}
		token := os.Getenv("CAMERAS_TOKEN")
		if len(token) < 32 {
			log.Fatal("CAMERAS_TOKEN required")
		}
		req, e := http.NewRequest("GET", u.String()+"/api/v1/"+flag.Arg(0), nil)
		if e != nil {
			log.Fatal(e)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{Proxy: nil}}
		res, e := client.Do(req)
		if e != nil {
			log.Fatal(e)
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			log.Fatalf("request failed: %d", res.StatusCode)
		}
		if _, e = io.Copy(os.Stdout, io.LimitReader(res.Body, 2<<20)); e != nil {
			log.Fatal(e)
		}
	default:
		flag.Usage()
		os.Exit(2)
	}
}
