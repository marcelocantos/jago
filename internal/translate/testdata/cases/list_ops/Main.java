package cases.list_ops;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.Comparator;
import java.util.ConcurrentModificationException;
import java.util.Iterator;
import java.util.LinkedList;
import java.util.List;
import java.util.ListIterator;

public class Main {
    static void attempt(String what, Runnable r) {
        try {
            r.run();
            System.out.println(what + ": ok");
        } catch (RuntimeException e) {
            System.out.println(what + ": " + e.getClass().getSimpleName() + (e.getMessage() == null ? "" : ": " + e.getMessage()));
        }
    }

    public static void main(String[] args) {
        List<Integer> list = new ArrayList<>(List.of(5, 3, 8, 1, 9, 2));
        list.add(2, 100);
        list.addAll(0, List.of(-1, -2));
        list.set(4, 42);
        Integer removed = list.remove(0);
        boolean gone = list.remove(Integer.valueOf(9));
        System.out.println(list + " " + removed + " " + gone + " " + list.size() + " " + list.indexOf(42) + " " + list.lastIndexOf(7) + " " + list.contains(8) + " " + list.containsAll(List.of(1, 2)) + " " + list.isEmpty() + " " + list.get(list.size() - 1) + " " + list.hashCode() + " " + list.equals(Arrays.asList(-2, 5, 3, 42, 8, 1, 2)) + " " + list.equals(new LinkedList<>(list)));
        List<Integer> view = list.subList(1, 4);
        view.set(0, 55);
        view.add(66);
        list.set(2, 33);
        System.out.println(view + " " + list + " " + view.size() + " " + view.indexOf(66) + " " + view.contains(8));
        view.clear();
        System.out.println(view + " " + list);
        list.addAll(List.of(7, 7, 4, 6));
        list.removeIf(x -> x == 7);
        list.replaceAll(x -> x * 2);
        list.retainAll(List.of(-4, 16, 2, 8, 12, 4));
        list.sort(null);
        System.out.println(list + " " + Collections.binarySearch(list, 8) + " " + Collections.binarySearch(list, 5) + " " + Collections.max(list) + Collections.min(list));
        Collections.reverse(list);
        Collections.swap(list, 0, list.size() - 1);
        Collections.rotate(list, 2);
        List<Integer> copies = new ArrayList<>(Collections.nCopies(3, 0));
        Collections.fill(copies, 9);
        Collections.addAll(copies, 1, 2, 3);
        System.out.println(list + " " + copies + " " + Collections.frequency(copies, 9) + " " + Collections.disjoint(list, copies) + " " + Collections.emptyList() + Collections.singletonList("one") + Collections.singleton(1) + Collections.emptyMap() + " " + Collections.unmodifiableList(copies).get(0));
        Object[] objs = list.toArray();
        Integer[] ints = list.toArray(new Integer[0]);
        Integer[] exact = list.toArray(new Integer[list.size() + 2]);
        System.out.println(objs.length + " " + ints.length + " " + Arrays.toString(exact) + " " + Arrays.asList(1, 2, 3) + " " + Arrays.asList(ints).size() + " " + List.copyOf(list).equals(list) + " " + List.of().isEmpty() + " " + new ArrayList<>(list).equals(list));

        ListIterator<Integer> it = list.listIterator();
        StringBuilder trace = new StringBuilder();
        while (it.hasNext()) {
            int idx = it.nextIndex();
            int v = it.next();
            if (v == 8) {
                it.remove();
            } else if (v == 2) {
                it.set(22);
                it.add(23);
            }
            trace.append(idx).append(':').append(v).append(' ');
        }
        while (it.hasPrevious()) {
            trace.append(it.previous()).append('<');
        }
        System.out.println(trace + " " + list);

        attempt("get", () -> list.get(99));
        attempt("set", () -> list.set(-1, 0));
        attempt("add", () -> list.add(99, 0));
        attempt("remove", () -> new ArrayList<Integer>().remove(0));
        attempt("subList", () -> list.subList(2, 1));
        attempt("subList2", () -> list.subList(0, 99));
        attempt("immutable add", () -> List.of(1).add(2));
        attempt("immutable set", () -> List.of(1).set(0, 2));
        attempt("unmodifiable", () -> Collections.unmodifiableList(list).remove(0));
        attempt("asList add", () -> Arrays.asList(1, 2).add(3));
        attempt("List.of null", () -> List.of(1, null));
        attempt("contains null", () -> List.of(1).contains(null));
        attempt("iterator next", () -> new ArrayList<Integer>().iterator().next());
        attempt("iterator remove", () -> list.iterator().remove());
        attempt("cme", () -> {
            for (Integer v : list) {
                if (v == 4) {
                    list.remove(v);
                }
            }
        });
        attempt("cme sublist", () -> {
            List<Integer> sub = list.subList(0, 1);
            list.add(1000);
            sub.size();
        });
        attempt("no cme on last-but-one", () -> {
            List<String> l = new ArrayList<>(List.of("a", "b", "c"));
            for (String s : l) {
                if (s.equals("b")) {
                    l.remove(s);
                }
            }
        });
        Iterator<Integer> safe = list.iterator();
        while (safe.hasNext()) {
            if (safe.next() % 2 == 0) {
                safe.remove();
            }
        }
        System.out.println(list + " " + (new ConcurrentModificationException().getMessage() == null));
        List<String> names = new ArrayList<>(List.of("delta", "Alpha", "charlie", "Bravo"));
        names.sort(Comparator.naturalOrder());
        String natural = names.toString();
        names.sort(String::compareToIgnoreCase);
        names.add(null);
        names.add(1, null);
        System.out.println(natural + " " + names + " " + names.indexOf(null) + " " + names.lastIndexOf(null) + " " + names.contains(null) + " " + names.remove(null) + " " + names);
        List<List<Integer>> nested = new ArrayList<>();
        for (int i = 0; i < 3; i++) {
            nested.add(new ArrayList<>());
            for (int j = 0; j <= i; j++) {
                nested.get(i).add(i * j);
            }
        }
        nested.get(1).addAll(nested.get(2));
        System.out.println(nested + " " + nested.get(2).equals(List.of(0, 2, 4)) + " " + nested.contains(List.of(0)));
    }
}
