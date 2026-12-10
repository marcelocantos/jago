package cases.iterators_views_reviewer;

import java.util.*;

public class Main {
    public static void main(String[] args) {
        // Iterator.remove & IllegalStateException
        List<String> list = new ArrayList<>(Arrays.asList("a", "b", "c", "d"));
        Iterator<String> it = list.iterator();
        try {
            it.remove();
        } catch (IllegalStateException e) {
            System.out.println("rem-before-next: " + e.getClass().getSimpleName());
        }
        while (it.hasNext()) {
            String s = it.next();
            if (s.equals("b")) {
                it.remove();
                try {
                    it.remove();
                } catch (IllegalStateException e) {
                    System.out.println("rem-twice: " + e.getClass().getSimpleName());
                }
            }
        }
        System.out.println("after it.remove: " + list);

        // ListIterator forward, backward, set, add, remove
        ListIterator<String> li = list.listIterator();
        System.out.println("li start: nextIdx=" + li.nextIndex() + " prevIdx=" + li.previousIndex() + " hasPrev=" + li.hasPrevious());
        String first = li.next();
        li.set(first.toUpperCase());
        li.add("X");
        String second = li.next();
        System.out.println("li fwd: " + first + "," + second + " nextIdx=" + li.nextIndex());
        System.out.println("li prev: " + li.previous() + " prev2=" + li.previous());
        li.remove();
        System.out.println("after li: " + list);

        // subList live view propagation & structural CME
        List<Integer> nums = new ArrayList<>(Arrays.asList(0, 1, 2, 3, 4, 5));
        List<Integer> sub = nums.subList(1, 4); // [1, 2, 3]
        sub.set(1, 20);
        sub.add(99);
        System.out.println("sub=" + sub + " parent=" + nums);
        nums.add(6); // structural mod on parent!
        try {
            sub.size();
            System.out.println("sub after parent mod: NO CME");
        } catch (ConcurrentModificationException e) {
            System.out.println("sub CME: " + e.getClass().getSimpleName());
        }

        // Collections.unmodifiable* live view
        List<String> backing = new ArrayList<>(Arrays.asList("one"));
        List<String> unmod = Collections.unmodifiableList(backing);
        backing.add("two");
        System.out.println("unmod sees backing update: " + unmod);
        try {
            unmod.add("three");
        } catch (UnsupportedOperationException e) {
            System.out.println("unmod UOE: " + e.getClass().getSimpleName());
        }
    }
}
