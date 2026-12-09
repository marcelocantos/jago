//go:build t4review

// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Partial model for the T4 round-2 review. Dynamic arguments sit at
// indexes other than 0. Excluded from ordinary builds.
// Run: GOWORK=off go run -tags t4review ./docs/reviews/T4-round2/modelcheck.go <jar>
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
			"org/springframework/util/ReflectionUtils": {
				Members: map[string]packs.ModelMember{
					"findMethod(Ljava/lang/Class;Ljava/lang/String;)Ljava/lang/reflect/Method;":                   {Dynamic: []int{1}},
					"findMethod(Ljava/lang/Class;Ljava/lang/String;[Ljava/lang/Class;)Ljava/lang/reflect/Method;": {Dynamic: []int{1}},
					"findField(Ljava/lang/Class;Ljava/lang/String;)Ljava/lang/reflect/Field;":                     {Dynamic: []int{1}},
					"findField(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/Class;)Ljava/lang/reflect/Field;":    {Dynamic: []int{2}},
				},
			},
			"org/springframework/util/StringUtils": {
				Members: map[string]packs.ModelMember{
					"replace(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;":                     {Dynamic: []int{2}},
					"split(Ljava/lang/String;Ljava/lang/String;)[Ljava/lang/String;":                                        {Dynamic: []int{1}},
					"delimitedListToStringArray(Ljava/lang/String;Ljava/lang/String;)[Ljava/lang/String;":                   {Dynamic: []int{1}},
					"delimitedListToStringArray(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)[Ljava/lang/String;": {Dynamic: []int{2}},
				},
			},
			"org/springframework/util/ClassUtils": {
				Members: map[string]packs.ModelMember{
					"addResourcePathToPackagePath(Ljava/lang/Class;Ljava/lang/String;)Ljava/lang/String;": {Dynamic: []int{1}},
				},
			},
		},
		Pack: map[string]string{
			"org/springframework/util/ReflectionUtils": "round2",
			"org/springframework/util/StringUtils":     "round2",
			"org/springframework/util/ClassUtils":      "round2",
		},
	}
	rep := sweep.Run(app, cat, model)
	fmt.Println("MEMBERS")
	for _, m := range rep.SeamMembers {
		fmt.Printf("  %s\tstatus=%s\tpack=%s\treason=%s\n", m.Member, m.Status, m.Pack, m.OpenReason)
		for _, w := range m.Sites {
			fmt.Printf("    site %s %s line %d pc %d\n", w.Class, w.Member, w.Line, w.PC)
		}
	}
	fmt.Println("TYPES")
	for _, t := range rep.SeamTypes {
		fmt.Printf("  %s\tstatus=%s\tpack=%s\tuses=%v\n", t.Type, t.Status, t.Pack, t.Uses)
	}
}
