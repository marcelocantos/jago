// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package tx_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
)

// TestJPAWiringAgainstWitness holds the model's transaction manager
// bean for a JPA service to what Spring Boot registered when `jago
// witness` booted the JPA recorder (testdata/conditions/boot-<line>-jpa.json):
// Boot's JPA configuration registers the transaction manager, declared
// as PlatformTransactionManager and built as a JpaTransactionManager,
// and DataSourceTransactionManagerAutoConfiguration backs off; the model
// builds that bean with jdbc.NewJpaTransactionManager. The
// EntityManagerFactory and the shared EntityManager have no model.
func TestJPAWiringAgainstWitness(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "conditions", "boot-"+jdbctest.BootLine()+"-jpa.json"))
	if err != nil {
		t.Fatal(err)
	}
	var witnessed struct {
		Beans map[string]struct {
			Type          string `json:"type"`
			FactoryBean   string `json:"factory_bean"`
			FactoryMethod string `json:"factory_method"`
		} `json:"beans"`
		Conditions map[string]struct {
			Match bool `json:"match"`
		} `json:"conditions"`
	}
	if err := json.Unmarshal(data, &witnessed); err != nil {
		t.Fatal(err)
	}
	tm, ok := witnessed.Beans["transactionManager"]
	if !ok || tm.Type != "org.springframework.orm.jpa.JpaTransactionManager" || tm.FactoryMethod != "transactionManager" ||
		!strings.Contains(tm.FactoryBean, "HibernateJpaConfiguration") {
		t.Errorf("transactionManager bean: %+v", tm)
	}
	jpaMatched, dstmBackedOff := false, false
	for name, c := range witnessed.Conditions {
		switch {
		case strings.HasSuffix(name, "JpaBaseConfiguration#transactionManager"):
			jpaMatched = c.Match
		case strings.Contains(name, "DataSourceTransactionManagerAutoConfiguration") && strings.HasSuffix(name, "#transactionManager"):
			dstmBackedOff = !c.Match
		}
	}
	if !jpaMatched || !dstmBackedOff {
		t.Errorf("JPA transaction manager registered: %v; DataSourceTransactionManager backed off: %v", jpaMatched, dstmBackedOff)
	}

	model, err := os.ReadFile(filepath.Join("..", "..", "packs", "models", "spring-tx.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Types map[string]any `yaml:"types"`
		Beans []struct {
			Type string `yaml:"type"`
			Go   string `yaml:"go"`
		} `yaml:"beans"`
	}
	if err := yaml.Unmarshal(model, &doc); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, b := range doc.Beans {
		if b.Type == "org/springframework/transaction/PlatformTransactionManager" && strings.HasPrefix(b.Go, "jdbc.NewJpaTransactionManager(") {
			found = true
		}
	}
	if !found {
		t.Error("spring-tx.yaml has no PlatformTransactionManager bean built by jdbc.NewJpaTransactionManager")
	}
	for _, unmodelled := range []string{"jakarta/persistence/EntityManagerFactory", "jakarta/persistence/EntityManager"} {
		if _, ok := doc.Types[unmodelled]; ok {
			t.Errorf("%s is modelled; the pack does not implement it", unmodelled)
		}
	}
}
