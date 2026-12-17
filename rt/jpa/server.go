// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"crypto/sha256"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/jdbc"
)

// Serve starts the standalone read module for the witnessed library line.
func Serve(reads []Read) error {
	if len(os.Args) == 2 && os.Args[1] == "--jago.identity" {
		file, err := os.Executable()
		if err != nil {
			return err
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		fmt.Printf("%x\n", sha256.Sum256(b))
		return nil
	}
	if len(reads) == 0 {
		return fmt.Errorf("no JPA reads")
	}
	// The 42.7.15 read path matches 42.7.14. No batch writes are admitted.
	versions := jdbc.LibraryVersions{SpringFramework: "7.1.0", PgJDBC: "42.7.14"}
	if reads[0].Hibernate6 {
		versions.SpringFramework = "6.2.19"
	}
	if err := jdbc.UseLibraryVersions(&versions); err != nil {
		return err
	}
	for _, key := range []string{"HTTP_ADDR", "JDBC_URL", "DB_USER", "DB_PASSWORD"} {
		if os.Getenv(key) == "" {
			return fmt.Errorf("missing %s", key)
		}
	}
	env, err := config.Load(&config.Args{Defaults: map[string]string{
		"spring.datasource.url":      os.Getenv("JDBC_URL"),
		"spring.datasource.username": os.Getenv("DB_USER"),
		"spring.datasource.password": os.Getenv("DB_PASSWORD"),
		"spring.jpa.open-in-view":    "false", "spring.jpa.hibernate.ddl-auto": "none",
		"spring.config.location": "optional:classpath:/",
	}})
	if err != nil {
		return err
	}
	ds, err := jdbc.NewDataSource(env)
	if err != nil {
		return err
	}
	defer func() {
		if err := ds.Close(); err != nil {
			log.Print(err)
		}
	}()
	tm, err := jdbc.NewJpaTransactionManager(ds, env)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /_jago/ready", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	Register(mux, jdbc.NewTemplate(ds), tm, reads)
	server := http.Server{Addr: os.Getenv("HTTP_ADDR"), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	return server.ListenAndServe()
}
