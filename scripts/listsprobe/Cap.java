import java.lang.reflect.*;
import java.util.*;
public class Cap {
  static int cap(ArrayList<?> l) throws Exception { Field f = ArrayList.class.getDeclaredField("elementData"); f.setAccessible(true); return ((Object[]) f.get(l)).length; }
  static String seq(ArrayList<Object> l, int n) throws Exception { StringBuilder sb=new StringBuilder(); int last=-1; for(int i=0;i<n;i++){ l.add(i); int c=cap(l); if(c!=last){sb.append(i+1).append(":").append(c).append(" "); last=c;} } return sb.toString(); }
  public static void main(String[] a) throws Exception {
    System.out.println("default add: "+seq(new ArrayList<>(),200));
    System.out.println("cap0 add: "+seq(new ArrayList<>(0),50));
    System.out.println("cap1 add: "+seq(new ArrayList<>(1),50));
    System.out.println("cap5 add: "+seq(new ArrayList<>(5),50));
    System.out.println("new empty: "+cap(new ArrayList<>())+" cap0: "+cap(new ArrayList<>(0)));
    for (int n : new int[]{0,1,3,10,11,25}) { ArrayList<Object> c=new ArrayList<>(); for(int i=0;i<n;i++)c.add(i); System.out.println("copy of "+n+": "+cap(new ArrayList<>(c))); }
    // addAll to various
    for (int base : new int[]{-1,0,3}) for (int n : new int[]{0,1,2,9,10,11,30}) {
      ArrayList<Object> l = base<0? new ArrayList<>() : new ArrayList<>(base); List<Object> src=new ArrayList<>(); for(int i=0;i<n;i++)src.add(i);
      l.addAll(src); System.out.print("addAll base"+base+"+"+n+"="+cap(l)+" ");
      ArrayList<Object> l2 = base<0? new ArrayList<>() : new ArrayList<>(base); l2.add(1); l2.add(2); l2.addAll(src); System.out.print("[2+"+n+"="+cap(l2)+"] ");
      ArrayList<Object> l3 = base<0? new ArrayList<>() : new ArrayList<>(base); l3.add(1); l3.add(2); l3.addAll(1, src); System.out.print("[at1 2+"+n+"="+cap(l3)+"] ");
    }
    System.out.println();
    ArrayList<Object> l=new ArrayList<>(); for(int i=0;i<30;i++)l.add(i); System.out.println("30: "+cap(l)); l.clear(); System.out.println("cleared: "+cap(l)); l.add(1); System.out.println("after: "+cap(l));
    l=new ArrayList<>(); for(int i=0;i<30;i++)l.add(i); l.removeIf(x->(Integer)x>3); System.out.println("removeIf: "+cap(l)+" size "+l.size());
    l=new ArrayList<>(); for(int i=0;i<30;i++)l.add(i); l.subList(2,5).clear(); System.out.println("sub clear: "+cap(l));
    l=new ArrayList<>(); for(int i=0;i<10;i++)l.add(i); l.add(3, 99); System.out.println("add(3,x) at 10: "+cap(l));
    l=new ArrayList<>(); l.add(0, 5); System.out.println("add(0,x) empty: "+cap(l));
    l=new ArrayList<>(); l.addAll(0, List.of(1,2,3)); System.out.println("addAll(0,3) empty: "+cap(l));
    l=new ArrayList<>(); l.addFirst(1); System.out.println("addFirst: "+cap(l)); l=new ArrayList<>(); l.addLast(1);System.out.println("addLast: "+cap(l));
    l=new ArrayList<>(List.of(1,2,3)); l.sort(null); System.out.println("copy3 sort: "+cap(l)); l.add(4); System.out.println("copy3 add: "+cap(l));
    l=new ArrayList<>(); for(int i=0;i<10;i++)l.add(i); List<Object> sb=l.subList(2,6); sb.add(7); System.out.println("sublist add at cap10: "+cap(l)+" size "+l.size());
    // large
    l=new ArrayList<>(); for(int i=0;i<2000;i++)l.add(i); System.out.println("2000: "+cap(l));
    l=new ArrayList<>(3); l.addAll(Collections.nCopies(1000, 1)); System.out.println("cap3 + 1000: "+cap(l));
  }
}
