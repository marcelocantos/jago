// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package classfile

import "testing"

func methodCode(t *testing.T, c *Class, name string) *Code {
	t.Helper()
	for _, m := range c.Methods {
		if m.Name == name && m.Code != nil {
			return m.Code
		}
	}
	t.Fatalf("no method %s", name)
	return nil
}

func TestSlotEffectsStraightStore(t *testing.T) {
	c := compileOne(t, "Work", `
		class Remote {}
		class Repo {}
		class Work {
			Remote remote;
			Repo repo;
			Work(Remote remote, Repo repo) {
				this.remote = remote;
				this.repo = repo;
			}
		}`)
	code := methodCode(t, c, "<init>")
	if code.SlotEffects == nil {
		t.Fatal("straight-line constructor was unproved")
	}
	if len(code.SlotEffects) != 2 {
		t.Fatalf("slots: %+v", code.SlotEffects)
	}
	remote, repo := code.SlotEffects[1], code.SlotEffects[2]
	if remote.Escapes || len(remote.Stores) != 1 || remote.Stores[0].Name != "remote" || remote.Stores[0].Owner != "Work" {
		t.Fatalf("remote: %+v", remote)
	}
	if repo.Escapes || len(repo.Stores) != 1 || repo.Stores[0].Name != "repo" {
		t.Fatalf("repo: %+v", repo)
	}
	again := compileOne(t, "Work", `
		class Remote {}
		class Repo {}
		class Work {
			Remote remote;
			Repo repo;
			Work(Remote remote, Repo repo) {
				this.remote = remote;
				this.repo = repo;
			}
		}`)
	if methodCode(t, c, "<init>").Digest != methodCode(t, again, "<init>").Digest {
		t.Fatal("slot proof changed the digest")
	}
}

func TestSlotEffectsUnproved(t *testing.T) {
	branch := compileOne(t, "Work", `
		class Remote {}
		class Work {
			Remote remote;
			Work(Remote remote) {
				if (remote == null) throw new IllegalArgumentException();
				this.remote = remote;
			}
		}`)
	if methodCode(t, branch, "<init>").SlotEffects != nil {
		t.Fatal("a join was proved")
	}
	caught := compileOne(t, "Work", `
		class Remote {}
		class Work {
			Remote remote;
			Work(Remote remote) {
				try { this.remote = remote; } catch (RuntimeException e) { throw e; }
			}
		}`)
	if methodCode(t, caught, "<init>").SlotEffects != nil {
		t.Fatal("a handler was proved")
	}
	dyn := compileOne(t, "Work", `
		class Work {
			static Runnable make(Object value) { return () -> value.toString(); }
		}`)
	if methodCode(t, dyn, "make").SlotEffects != nil {
		t.Fatal("invokedynamic was proved")
	}
}

func TestSlotEffectsEscapeAndDrop(t *testing.T) {
	call := compileOne(t, "Work", `
		class Remote { void fetch() {} }
		class Repo {}
		class Work {
			Repo repo;
			Work(Remote remote, Repo repo) {
				remote.fetch();
				this.repo = repo;
			}
		}`)
	code := methodCode(t, call, "<init>")
	if code.SlotEffects == nil || !code.SlotEffects[1].Escapes || code.SlotEffects[2].Escapes {
		t.Fatalf("call: %+v", code.SlotEffects)
	}
	drop := compileOne(t, "Work", `
		class Remote {}
		class Repo {}
		class Work {
			Repo repo;
			Work(Remote unused, Repo repo) { this.repo = repo; }
		}`)
	code = methodCode(t, drop, "<init>")
	if code.SlotEffects == nil || code.SlotEffects[1].Escapes || len(code.SlotEffects[1].Stores) != 0 || code.SlotEffects[2].Escapes || len(code.SlotEffects[2].Stores) != 1 {
		t.Fatalf("drop: %+v", code.SlotEffects)
	}
	ret := compileOne(t, "Hold", `
		class Hold {
			static Object keep(String name, Object value) { return value; }
		}`)
	code = methodCode(t, ret, "keep")
	if code.SlotEffects == nil {
		t.Fatal("static return was unproved")
	}
	if _, isParam := code.SlotEffects[0]; !isParam || code.SlotEffects[0].Escapes || !code.SlotEffects[1].Escapes {
		t.Fatalf("static slots treated this as slot 0: %+v", code.SlotEffects)
	}
	box := compileOne(t, "Hold", `
		class Box { Object value; }
		class Hold {
			static void put(Box box, Object value) { box.value = value; }
		}`)
	code = methodCode(t, box, "put")
	if code.SlotEffects == nil || !code.SlotEffects[0].Escapes || !code.SlotEffects[1].Escapes {
		t.Fatalf("store into another object: %+v", code.SlotEffects)
	}
}
