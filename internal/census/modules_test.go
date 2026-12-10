// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package census

import (
	"os"
	"path/filepath"
	"testing"
)

// A dependency jar is the project's own module only when every class
// the application takes from it was compiled from the checkout.
func TestOwnModule(t *testing.T) {
	checkout := t.TempDir()
	for _, f := range []string{
		"core/target/classes/shop/core/Order.class",
		"core/target/classes/shop/core/package-info.class",
		"api/build/classes/java/main/shop/api/OrderController.class",
		"api/build/classes/java/test/shop/api/OrderControllerTest.class",
		"core/target/test-classes/shop/core/OrderTest.class",
		"node_modules/x/target/classes/js/Bundled.class",
	} {
		p := filepath.Join(checkout, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	project, err := ProjectClasses(checkout)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"shop/core/Order":              true,
		"shop/api/OrderController":     true,
		"shop/api/OrderControllerTest": false,
		"shop/core/OrderTest":          false,
		"js/Bundled":                   false,
	} {
		if project[name] != want {
			t.Errorf("ProjectClasses[%s] = %v, want %v", name, project[name], want)
		}
	}
	own := OwnModule(project)
	for _, c := range []struct {
		name    string
		classes []string
		want    bool
	}{
		{"a module of the project", []string{"shop/core/Order", "shop/core/package-info"}, true},
		{"a third-party jar", []string{"org/slf4j/Logger"}, false},
		{"a jar mixing project and foreign classes", []string{"org/slf4j/Logger", "shop/core/Order"}, false},
		{"a jar with nothing but package-info", []string{"shop/core/package-info"}, false},
		{"a jar the application takes no class from", nil, false},
	} {
		if got := own(c.name, c.classes); got != c.want {
			t.Errorf("%s: own = %v, want %v", c.name, got, c.want)
		}
	}
}
