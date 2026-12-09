//go:build t4review

// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Partial-model probe for the T4 review. Excluded from ordinary builds.
// Run: GOWORK=off go run -tags t4review ./docs/reviews/T4/modelcheck.go <jar>
package main

import (
	"fmt"
	"os"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/sweep"
	"github.com/marcelocantos/jago/packs"
)

func main() {
	app, err := appjar.Load(os.Args[1], nil)
	if err != nil {
		panic(err)
	}
	cat, err := packs.LoadCatalog()
	if err != nil {
		panic(err)
	}
	model := &packs.Model{
		Types: map[string]packs.ModelType{
			"org/springframework/util/Assert": {
				Members: map[string]packs.ModelMember{
					"notNull(Ljava/lang/Object;Ljava/lang/String;)V": {},
				},
			},
			"org/springframework/util/ClassUtils": {
				Members: map[string]packs.ModelMember{
					"forName(Ljava/lang/String;Ljava/lang/ClassLoader;)Ljava/lang/Class;":          {Dynamic: []int{0}},
					"resolveClassName(Ljava/lang/String;Ljava/lang/ClassLoader;)Ljava/lang/Class;": {Dynamic: []int{0}},
				},
			},
			"org/springframework/util/StringUtils": {
				Members: map[string]packs.ModelMember{
					"trimWhitespace(Ljava/lang/String;)Ljava/lang/String;": {Dynamic: []int{0}},
				},
			},
		},
		Pack: map[string]string{
			"org/springframework/util/Assert":      "review",
			"org/springframework/util/ClassUtils":  "review",
			"org/springframework/util/StringUtils": "review",
		},
	}
	rep := sweep.Run(app, cat, model)
	fmt.Println("MEMBERS")
	for _, m := range rep.SeamMembers {
		fmt.Printf("  %s\tstatus=%s\tpack=%s\treason=%s\n", m.Member, m.Status, m.Pack, m.OpenReason)
	}
	fmt.Println("TYPES")
	for _, t := range rep.SeamTypes {
		fmt.Printf("  %s\tstatus=%s\tpack=%s\tuses=%v\n", t.Type, t.Status, t.Pack, t.Uses)
	}
}
