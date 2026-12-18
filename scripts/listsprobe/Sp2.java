import java.util.*;
import java.util.function.*;
public class Sp2 {
  static String t(java.util.concurrent.Callable<Object> c){ try { return "ok "+c.call(); } catch(Throwable e){ return e.getClass().getSimpleName(); } }
  static void run(String n, Function<ArrayList<Object>,List<Object>> mk, BiConsumer<ArrayList<Object>,List<Object>> mut, int at) {
    ArrayList<Object> root=new ArrayList<>(List.of(1,2,3,4,5)); List<Object> s=mk.apply(root);
    int[] c={0}; StringBuilder b=new StringBuilder();
    String r=t(()->{ s.stream().forEach(x->{ b.append(x); if(++c[0]==at) mut.accept(root,s);}); return b;});
    System.out.println(n+": "+r+" "+b+" root="+root+" sub="+t(()->s.toString()));
  }
  public static void main(String[] a){
    Function<ArrayList<Object>,List<Object>> mk=r->r.subList(1,4);
    run("root add", mk,(r,s)->r.add(9),1);
    run("root add last", mk,(r,s)->r.add(9),3);
    run("root set", mk,(r,s)->r.set(2,"s"),1);
    run("root remove", mk,(r,s)->r.remove(4),1);
    run("root clear", mk,(r,s)->r.clear(),2);
    run("root clear at 3", mk,(r,s)->r.clear(),3);
    run("sub add", mk,(r,s)->s.add(9),1);
    run("sub remove", mk,(r,s)->s.remove(0),1);
    run("sub set", mk,(r,s)->s.set(0,"s"),1);
    run("sub clear", mk,(r,s)->s.clear(),2);
  }
}
