import java.lang.reflect.Field;
import java.nio.file.*;
import java.util.*;

/**
 * JVM probe for java.util.TreeMap's tree (🎯T36, the TreeMap rewrite).
 * Which node holds which key and value is visible to a program in one way
 * only: an entry kept from entrySet() is the node itself, so it changes
 * when the map moves another key's contents into the node. That depends on
 * the shape of the tree, so this reads the shape by reflection from the
 * running JVM (run it with --add-opens java.base/java.util=ALL-UNNAMED): the
 * values of the fields of a live map, not source text.
 *
 * A probe line is operations separated by spaces:
 *   +K  put(K, counter)     -K  remove(K)       f pollFirstEntry    l pollLastEntry
 *   h   keep the entries of entrySet() (live nodes)
 *   BN  m = new TreeMap(sorted map of 0..N-1)   PN  m = new TreeMap(); m.putAll(sorted map of 0..N-1)
 *   iK  remove the entry at position K through the entrySet iterator
 *   c   clear      HK  headMap(K).clear()      TK  tailMap(K).clear()
 *   sA:B:C:D  m.subMap(A, true, B, false).clear()-style: clears subMap(A,B) then descendingMap().headMap(C).clear() etc. is not used; see code
 * After every operation one line: a hash of the shape and a hash of what
 * the kept entries show. The last line is the whole shape and the kept entries.
 */
public class T {
    static Field fRoot, fLeft, fRight, fKey, fValue, fColor;
    static int counter;
    static TreeMap<Integer, Integer> m = new TreeMap<>();
    static List<Map.Entry<Integer, Integer>> held = new ArrayList<>();

    static void shape(Object n, StringBuilder sb) throws Exception {
        if (n == null) { sb.append('-'); return; }
        sb.append('(').append(fKey.get(n)).append(':').append(fValue.get(n)).append((boolean) fColor.get(n) ? 'B' : 'R').append(' ');
        shape(fLeft.get(n), sb); sb.append(' ');
        shape(fRight.get(n), sb); sb.append(')');
    }

    static String shape() throws Exception {
        StringBuilder sb = new StringBuilder();
        shape(fRoot.get(m), sb);
        return sb.toString();
    }

    static String heldStr() {
        StringBuilder sb = new StringBuilder();
        for (Map.Entry<Integer, Integer> e : held) sb.append(e.getKey()).append('=').append(e.getValue()).append(',');
        return sb.toString();
    }

    static TreeMap<Integer, Integer> sorted(int n) {
        TreeMap<Integer, Integer> s = new TreeMap<>();
        for (int i = 0; i < n; i++) s.put(i, counter++);
        return s;
    }

    static String run(String line) throws Exception {
        counter = 0;
        m = new TreeMap<>();
        held = new ArrayList<>();
        StringBuilder out = new StringBuilder();
        for (String op : line.trim().split("\\s+")) {
            char c = op.charAt(0);
            String arg = op.substring(1);
            switch (c) {
                case '+': m.put(Integer.parseInt(arg), counter++); break;
                case '-': m.remove(Integer.parseInt(arg)); break;
                case 'f': m.pollFirstEntry(); break;
                case 'l': m.pollLastEntry(); break;
                case 'h': held = new ArrayList<>(m.entrySet()); break;
                case 'B': m = new TreeMap<>(sorted(Integer.parseInt(arg))); break;
                case 'P': m = new TreeMap<>(); m.putAll(sorted(Integer.parseInt(arg))); break;
                case 'i': {
                    int k = Integer.parseInt(arg);
                    Iterator<Map.Entry<Integer, Integer>> it = m.entrySet().iterator();
                    for (int j = 0; j <= k && it.hasNext(); j++) it.next();
                    try { it.remove(); } catch (IllegalStateException e) { }
                    break;
                }
                case 'c': m.clear(); break;
                case 'H': m.headMap(Integer.parseInt(arg)).clear(); break;
                case 'T': m.tailMap(Integer.parseInt(arg)).clear(); break;
                default: throw new RuntimeException("op " + op);
            }
            out.append(Integer.toHexString(shape().hashCode())).append('/').append(Integer.toHexString(heldStr().hashCode())).append(' ');
        }
        return out + "\n  " + shape() + "\n  " + heldStr();
    }

    public static void main(String[] args) throws Exception {
        Class<?> tm = TreeMap.class;
        fRoot = tm.getDeclaredField("root"); fRoot.setAccessible(true);
        Class<?> en = Class.forName("java.util.TreeMap$Entry");
        fLeft = en.getDeclaredField("left"); fRight = en.getDeclaredField("right");
        fKey = en.getDeclaredField("key"); fValue = en.getDeclaredField("value"); fColor = en.getDeclaredField("color");
        for (Field f : new Field[]{fLeft, fRight, fKey, fValue, fColor}) f.setAccessible(true);
        boolean full = false;
        String file = null;
        for (String a : args) { if (a.equals("-f")) full = true; else file = a; }
        for (String line : Files.readAllLines(Path.of(file))) {
            if (line.isBlank()) continue;
            String r = run(line);
            System.out.println(full ? r : r.substring(0, r.indexOf('\n')).trim().hashCode() + " " + r.substring(r.lastIndexOf("\n  ") + 3).hashCode() + " " + r.substring(r.indexOf("\n  ") + 3, r.lastIndexOf("\n  ")).hashCode());
        }
    }
}
