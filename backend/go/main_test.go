package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestServeDrainsActiveRequest(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	draining := make(chan struct{})
	release := make(chan struct{})
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-release:
			io.WriteString(w, "finished")
		case <-r.Context().Done():
		}
	})}
	defer server.Close()
	server.RegisterOnShutdown(func() { close(draining) })

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	served := make(chan error, 1)
	go func() { served <- serve(ctx, server, listener) }()

	client := http.Client{Timeout: 5 * time.Second}
	requested := make(chan struct{})
	var body []byte
	var requestErr error
	go func() {
		defer close(requested)
		res, err := client.Get("http://" + listener.Addr().String())
		if err != nil {
			requestErr = err
			return
		}
		defer res.Body.Close()
		body, requestErr = io.ReadAll(res.Body)
	}()

	deadline := time.After(5 * time.Second)
	select {
	case <-started:
	case <-requested:
		t.Fatalf("request ended before reaching the handler: %v", requestErr)
	case <-deadline:
		t.Fatal("handler did not start")
	}
	stop()
	select {
	case <-draining:
	case <-deadline:
		t.Fatal("server did not start shutdown")
	}
	close(release)
	select {
	case <-requested:
		if requestErr != nil || string(body) != "finished" {
			t.Fatalf("draining request returned %q, %v", body, requestErr)
		}
	case <-deadline:
		t.Fatal("draining request did not finish")
	}
	select {
	case err := <-served:
		if err != nil {
			t.Fatal(err)
		}
	case <-deadline:
		t.Fatal("server did not stop")
	}
}
