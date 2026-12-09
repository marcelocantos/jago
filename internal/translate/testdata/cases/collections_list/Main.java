package cases.collections_list;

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
    public static void main(String[] args) {
        List<String> list = new ArrayList<>();
        list.add("b");
        list.add("a");
        list.add(1, "c");
        list.addAll(List.of("d", "a"));
        System.out.println(list + " " + list.size());
        System.out.println(list.get(2) + list.indexOf("a") + list.lastIndexOf("a") + list.contains("z"));
        System.out.println(list.remove("a") + " " + list.remove("zz") + " " + list.remove(0) + " " + list);
        list.set(0, "C");
        Collections.sort(list);
        System.out.println(list);
        list.sort(Comparator.reverseOrder());
        System.out.println(list);
        list.sort(null);
        System.out.println(list);
        List<String> sub = list.subList(1, 3);
        System.out.println(sub);
        sub.set(0, "X");
        System.out.println(list);
        sub.clear();
        System.out.println(list);
        List<Integer> nums = new ArrayList<>(Arrays.asList(5, 3, 9, 1, 7));
        Collections.reverse(nums);
        System.out.println(nums + " " + Collections.max(nums) + " " + Collections.min(nums));
        nums.removeIf(n -> n > 6);
        System.out.println(nums);
        nums.replaceAll(n -> n * 10);
        System.out.println(nums);
        Iterator<Integer> it = nums.iterator();
        while (it.hasNext()) {
            if (it.next() == 30) {
                it.remove();
            }
        }
        System.out.println(nums);
        try {
            for (Integer n : nums) {
                if (n == 10) {
                    nums.remove(n);
                }
            }
        } catch (ConcurrentModificationException e) {
            System.out.println("CME " + e.getMessage());
        }
        System.out.println(nums);
        List<Integer> two = new ArrayList<>(List.of(1, 2, 3));
        for (Integer n : two) {
            if (n == 2) {
                two.remove(n);
            }
        }
        System.out.println(two);
        try {
            list.get(10);
        } catch (IndexOutOfBoundsException e) {
            System.out.println(e.getMessage());
        }
        try {
            new ArrayList<String>().iterator().next();
        } catch (java.util.NoSuchElementException e) {
            System.out.println("NSE " + e.getMessage());
        }
        List<String> fixed = Arrays.asList("x", "y", "z");
        fixed.set(1, "Y");
        System.out.println(fixed);
        try {
            fixed.add("w");
        } catch (UnsupportedOperationException e) {
            System.out.println("UOE " + e.getMessage());
        }
        List<String> imm = List.of("p", "q");
        try {
            imm.add("r");
        } catch (UnsupportedOperationException e) {
            System.out.println("UOE " + e.getMessage());
        }
        try {
            List.of("a", null);
        } catch (NullPointerException e) {
            System.out.println("NPE in List.of");
        }
        List<String> unmod = Collections.unmodifiableList(list);
        list.add("live");
        System.out.println(unmod + " " + unmod.equals(list) + " " + list.equals(unmod));
        System.out.println(Collections.emptyList() + " " + Collections.singletonList(1) + " " + Collections.nCopies(3, "ab"));
        System.out.println(list.equals(new LinkedList<>(list)) + " " + list.hashCode() + " " + List.of(1, 2).hashCode());
        LinkedList<Integer> ll = new LinkedList<>();
        ll.add(2);
        ll.addFirst(1);
        ll.addLast(3);
        ll.push(0);
        System.out.println(ll + " " + ll.peek() + " " + ll.pop() + " " + ll.pollLast() + " " + ll.getFirst() + " " + ll);
        ListIterator<Integer> li = ll.listIterator();
        while (li.hasNext()) {
            int v = li.next();
            li.set(v * 2);
            if (v == 1) {
                li.add(100);
            }
        }
        System.out.println(ll);
        String[] arr = list.toArray(new String[0]);
        System.out.println(arr.length + " " + arr[0] + " " + Arrays.toString(arr));
        Object[] objs = list.toArray();
        System.out.println(objs.length);
        int[] prim = {3, 1, 2};
        Arrays.sort(prim);
        System.out.println(Arrays.toString(prim) + " " + Arrays.stream(prim).sum());
        String[] names = {"delta", "Alpha", "charlie", "Bravo"};
        Arrays.sort(names);
        System.out.println(Arrays.toString(names));
        Arrays.sort(names, String.CASE_INSENSITIVE_ORDER.reversed());
        System.out.println(Arrays.asList(names));
        List<List<Integer>> nested = new ArrayList<>();
        nested.add(new ArrayList<>(List.of(1)));
        nested.add(nested.get(0));
        nested.get(1).add(2);
        System.out.println(nested + " " + (nested.get(0) == nested.get(1)));
        List<Object> self = new ArrayList<>();
        self.add(self);
        System.out.println(self);
        System.out.println(list.isEmpty() + " " + new ArrayList<>().isEmpty() + " " + list.containsAll(List.of("live")));
        list.clear();
        System.out.println(list);
    }
}
