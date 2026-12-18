import java.util.*;
import java.util.stream.*;
public class Sp {
  static String t(java.util.concurrent.Callable<Object> c){ try { return "ok "+c.call(); } catch(Throwable e){ return e.getClass().getSimpleName(); } }
  public static void main(String[] a){
    LinkedList<Object> e=new LinkedList<>(); 
    System.out.println("fresh empty ll forEach: "+t(()->{e.stream().forEach(x->{});return 0;}));
    e.add(1); e.remove();
    System.out.println("emptied ll forEach: "+t(()->{e.stream().forEach(x->{});return 0;}));
    System.out.println("emptied ll count: "+t(()->e.stream().count()));
    System.out.println("emptied ll collect: "+t(()->e.stream().collect(Collectors.toList())));
    System.out.println("emptied ll findFirst: "+t(()->e.stream().findFirst()));
    System.out.println("emptied ll anyMatch: "+t(()->e.stream().anyMatch(x->true)));
    System.out.println("emptied ll toArray: "+t(()->e.stream().toArray().length));
    ArrayList<Object> al=new ArrayList<>(List.of(1,2,3)); al.clear();
    System.out.println("emptied al forEach: "+t(()->{al.stream().forEach(x->{});return 0;}));
    LinkedList<Object> l3=new LinkedList<>(List.of(1,2,3,4));
    System.out.println("ll add during forEach: "+t(()->{StringBuilder b=new StringBuilder(); l3.stream().forEach(x->{b.append(x);if(x.equals(2))l3.add(9);}); return b;})+" "+l3);
    LinkedList<Object> l4=new LinkedList<>(List.of(1,2,3,4));
    System.out.println("ll remove first during forEach: "+t(()->{StringBuilder b=new StringBuilder(); l4.stream().forEach(x->{b.append(x);if(x.equals(1))l4.remove(1);}); return b;})+" "+l4);
    LinkedList<Object> l5=new LinkedList<>(List.of(1,2,3,4));
    System.out.println("ll anyMatch mutate: "+t(()->{StringBuilder b=new StringBuilder(); boolean r=l5.stream().anyMatch(x->{b.append(x);if(x.equals(1))l5.add(7);return false;}); return b+" "+r;})+" "+l5);
    LinkedList<Object> l6=new LinkedList<>(List.of(1,2,3,4));
    System.out.println("ll findFirst mutate: "+t(()->{StringBuilder b=new StringBuilder(); Object r=l6.stream().peek(x->{b.append(x);l6.add(7);}).findFirst(); return b+" "+r;})+" "+l6);
    ArrayList<Object> a2=new ArrayList<>(List.of(1,2,3,4));
    System.out.println("al anyMatch mutate: "+t(()->{StringBuilder b=new StringBuilder(); boolean r=a2.stream().anyMatch(x->{b.append(x);if(x.equals(1))a2.add(7);return false;}); return b+" "+r;})+" "+a2);
    ArrayList<Object> a3=new ArrayList<>(List.of(1,2,3,4));
    System.out.println("al forEach add: "+t(()->{StringBuilder b=new StringBuilder(); a3.stream().forEach(x->{b.append(x);if(x.equals(2))a3.add(7);}); return b;})+" "+a3);
    ArrayList<Object> a4=new ArrayList<>(List.of(1,2,3,4));
    System.out.println("al forEach remove: "+t(()->{StringBuilder b=new StringBuilder(); a4.stream().forEach(x->{b.append(x);if(x.equals(1))a4.remove(1);}); return b;})+" "+a4);
    ArrayList<Object> a5=new ArrayList<>(List.of(1,2,3,4));
    System.out.println("al forEach set: "+t(()->{StringBuilder b=new StringBuilder(); a5.stream().forEach(x->{b.append(x);if(x.equals(1))a5.set(2,"s");}); return b;})+" "+a5);
  }
}
