import java.util.*;
import java.util.function.*;
public class Stale {
  interface T { Object run(List<Object> l) throws Exception; }
  static String r(T t, boolean stale) {
    ArrayList<Object> root = new ArrayList<>(List.of(1,2,3,4,5));
    List<Object> sub = root.subList(1,4);
    if (stale) root.add(9);
    try { Object o = t.run(sub); return "ok " + o; } catch (Throwable e) { return e.getClass().getSimpleName()+":"+e.getMessage(); }
  }
  public static void main(String[] a) {
    String[] names = {"removeAll(null)","retainAll(null)","removeIf(null)","replaceAll(null)","addAll(null)","addAll(1,null)","addAll(9,null)","forEach(null)","sort(cmp)","containsAll(null)","toArray(null)","addAll(1,empty)","addAll(9,empty)","listIterator(9)","subList(0,9)","get(9)","remove(9)","add(9,x)","set(9,x)","size","isEmpty","indexOf","equals(list)","hashCode","toString","iterator","clear","removeFirst","getFirst","stream","contains"};
    T[] ts = new T[]{ l->l.removeAll(null), l->l.retainAll(null), l->l.removeIf(null), l->{l.replaceAll(null);return 0;}, l->l.addAll(null), l->l.addAll(1,null), l->l.addAll(9,null), l->{l.forEach(null);return 0;}, l->{l.sort((x,y)->0);return 0;}, l->l.containsAll(null), l->l.toArray((Object[])null), l->l.addAll(1,List.of()), l->l.addAll(9,List.of()), l->l.listIterator(9), l->l.subList(0,9), l->l.get(9), l->l.remove(9), l->{l.add(9,"x");return 0;}, l->l.set(9,"x"), l->l.size(), l->l.isEmpty(), l->l.indexOf(3), l->l.equals(List.of(2,3,4)), l->l.hashCode(), l->l.toString(), l->l.iterator().hasNext(), l->{l.clear();return 0;}, l->l.removeFirst(), l->l.getFirst(), l->l.stream().count(), l->l.contains(3)};
    for (int i=0;i<ts.length;i++) System.out.println(names[i]+": fresh="+r(ts[i],false)+" stale="+r(ts[i],true));
  }
}
