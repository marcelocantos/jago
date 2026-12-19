// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// latestart answers GET /start and then starts a workflow after the
// response, so the last step's history read can miss it.
package main

import (
	"context"
	"flag"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

func main() {
	port := flag.String("port", "", "")
	target := flag.String("temporal", "", "")
	ns := flag.String("namespace", "default", "")
	delay := flag.Duration("delay", 800*time.Millisecond, "")
	onStop := flag.Bool("on-stop", false, "")
	none := flag.Bool("none", false, "")
	flag.Parse()

	c, err := client.Dial(client.Options{HostPort: *target, Namespace: *ns})
	if err != nil {
		os.Exit(1)
	}
	defer c.Close()
	w := worker.New(c, "late", worker.Options{})
	w.RegisterWorkflowWithOptions(func(ctx workflow.Context) error { return nil }, workflow.RegisterOptions{Name: "Late"})
	if err := w.Start(); err != nil {
		os.Exit(1)
	}
	defer w.Stop()

	start := func(id string) {
		_, _ = c.ExecuteWorkflow(context.Background(), client.StartWorkflowOptions{
			ID: id, TaskQueue: "late",
		}, "Late")
	}

	http.HandleFunc("/jago-ready", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	})
	http.HandleFunc("/start", func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(200)
		rw.Write([]byte("ok"))
		if *none || *onStop {
			return
		}
		go func() {
			time.Sleep(*delay)
			start("late")
		}()
	})

	srv := &http.Server{Addr: "127.0.0.1:" + *port}
	go srv.ListenAndServe()
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGTERM, syscall.SIGINT)
	<-ch
	if *onStop {
		start("after-stop")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
}
