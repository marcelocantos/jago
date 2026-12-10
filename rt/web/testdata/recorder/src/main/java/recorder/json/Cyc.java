// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

/** A linked object: its self and next may close a cycle. */
public class Cyc {
    private String name;
    private Cyc self;
    private Cyc next;

    public String getName() { return name; }
    public void setName(String name) { this.name = name; }
    public Cyc getSelf() { return self; }
    public void setSelf(Cyc self) { this.self = self; }
    public Cyc getNext() { return next; }
    public void setNext(Cyc next) { this.next = next; }
}
