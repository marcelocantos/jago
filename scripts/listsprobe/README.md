# listsprobe

Probes of what JDK 21 does that the list and deque generators cannot see
or have not reached, run while ArrayList, LinkedList and ArrayDeque were
rewritten clean-room (🎯T36, D-lists). Each is a single-file Java program
that prints what the JVM did; the expected values in
`rt/java/arraylist_test.go` and the behaviour in the generators were read
from these. Run with `java --add-opens java.base/java.util=ALL-UNNAMED X.java`
(the `--add-opens` only for the two that read a private field by
reflection).

| probe | measures |
|---|---|
| `Cap.java` | the length of an ArrayList's backing array (its capacity) after construction, add, addAll, clear, removeIf, subList.clear: reflection on the `elementData` field |
| `Stale.java` | what each method of a sub-list does after its root list changed (exception class and message, null before comodification check) |
| `Sp.java`, `Sp2.java` | `stream().forEach` and short-circuit terminals over an ArrayList, a LinkedList and a sub-list that is changed from inside the traversal |
| `Liar.java` | a collection whose `size()` disagrees with its `toArray()` given to `addAll` and the copy constructors; the growth sequence of 2,000 adds |
