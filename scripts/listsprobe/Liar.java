import java.lang.reflect.*;
import java.util.*;
public class Liar {
  static final class L extends AbstractCollection<Object> {
    final Object[] items; final int sz;
    L(Object[] i,int s){items=i;sz=s;}
    public int size(){return sz;}
    public Iterator<Object> iterator(){return Arrays.asList(items).iterator();}
    public Object[] toArray(){return items.clone();}
  }
  static int cap(ArrayList<?> l) throws Exception { Field f = ArrayList.class.getDeclaredField("elementData"); f.setAccessible(true); return ((Object[]) f.get(l)).length; }
  public static void main(String[] a) throws Exception {
    for (int sz : new int[]{0,2,5}) {
      L c=new L(new Object[]{"a","b","c"},sz);
      ArrayList<Object> l=new ArrayList<>(); String r1; try{ r1=""+l.addAll(c); }catch(Throwable e){r1=e.toString();}
      ArrayList<Object> m=null; String r2; try{ m=new ArrayList<>(c); r2=m+" cap "+cap(m);}catch(Throwable e){r2=e.toString();}
      LinkedList<Object> k=new LinkedList<>(); String r3; try{ r3=k.addAll(c)+" "+k;}catch(Throwable e){r3=e.toString();}
      ArrayDeque<Object> d=null; String r4; try{ d=new ArrayDeque<>(c); r4=""+d;}catch(Throwable e){r4=e.toString();}
      System.out.println("sz "+sz+": addAll "+r1+" "+l+" | copy "+r2+" | ll "+r3+" | deque "+r4);
    }
    ArrayList<Object> l=new ArrayList<>(); int last=-1; StringBuilder sb=new StringBuilder();
    for(int i=0;i<2000;i++){l.add(i);int c=cap(l); if(c!=last){sb.append(i+1+":"+c+" ");last=c;}}
    System.out.println(sb);
  }
}
