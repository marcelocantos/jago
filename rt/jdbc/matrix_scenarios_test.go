// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
)

// The twin of the recorder's BinaryMatrix: the same definition
// (binary-matrix.json, read by both), the same statement executed six
// times on one connection, every getter and getObject(Class) read on
// every row of the first (text) and sixth (binary) execution.

type matrixType struct {
	Name   string    `json:"name"`
	SQL    string    `json:"sql"`
	Values []*string `json:"values"`
}

type matrixDefinition struct {
	Getters []string     `json:"getters"`
	Classes []string     `json:"classes"`
	Types   []matrixType `json:"types"`
}

func loadMatrix() *matrixDefinition {
	data, err := os.ReadFile(filepath.Join(jdbctest.TestdataDir(), "recorder", "src", "main", "resources", "binary-matrix.json"))
	if err != nil {
		panic(err)
	}
	def := &matrixDefinition{}
	if err := json.Unmarshal(data, def); err != nil {
		panic(err)
	}
	return def
}

// matrixSQL is BinaryMatrix.sql.
func matrixSQL(t matrixType) string {
	var b strings.Builder
	b.WriteString("SELECT v FROM (VALUES ")
	for i, v := range t.Values {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("(" + strconv.Itoa(i+1) + ", CAST(")
		if v == nil {
			b.WriteString("NULL")
		} else {
			b.WriteString("'" + strings.ReplaceAll(*v, "'", "''") + "'")
		}
		b.WriteString(" AS " + t.SQL + "))")
	}
	b.WriteString(") AS m(i, v) ORDER BY i")
	return b.String()
}

// classAndValue is BinaryMatrix.classAndValue: an ArrayList of the
// value's class name and the value.
func classAndValue(v any) any {
	out := java.NewArrayList()
	if s, ok := v.(string); v == nil || ok && s == java.NullString {
		out.Add("null")
		out.Add(nil)
		return out
	}
	out.Add(java.GetClass(v).GetName())
	out.Add(v)
	return out
}

// matrixClass is the class literal: java.sql.Array is an interface,
// which its toString says.
func matrixClass(name string) *java.Class {
	if name == "java.sql.Array" {
		return java.JDKInterface(name)
	}
	return java.JDKClass(name)
}

func matrixScenarios() map[string]jdbctest.Scenario {
	def := loadMatrix()
	getter := map[string]func(rs *jdbc.ResultSet, column string) any{}
	for _, g := range getters {
		getter[g.name] = g.value
	}
	out := map[string]jdbctest.Scenario{}
	for _, t := range def.Types {
		sql := matrixSQL(t)
		out["jdbc/r3-binary-matrix-"+t.Name] = func(c *jdbctest.Ctx) {
			c.JDBC.ExecuteConnectionCallback(c.Th, func(th *java.Thread, con *jdbc.Connection) any {
				for exec := 1; exec <= 6; exec++ {
					phase := ""
					switch exec {
					case 1:
						phase = "text"
					case 6:
						phase = "binary"
					}
					ps := con.PrepareStatement(sql)
					rs := ps.ExecuteQuery()
					if phase != "" {
						row := 0
						for rs.Next() {
							row++
							prefix := strconv.Itoa(row) + "/" + phase + "/"
							for _, g := range def.Getters {
								get := getter[g]
								c.Step(prefix+g, func() any { return classAndValue(get(rs, "v")) })
							}
							for _, k := range def.Classes {
								class := matrixClass(k)
								c.Step(prefix+"getObject("+k+")", func() any { return classAndValue(rs.GetObjectClassL("v", class)) })
							}
						}
					}
					rs.Close()
					ps.Close()
				}
				return nil
			})
		}
	}
	return out
}
