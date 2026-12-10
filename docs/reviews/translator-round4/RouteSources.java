import java.lang.invoke.MethodType;
import java.lang.reflect.*;
import java.nio.file.*;
import java.util.*;

// Builds source-only dispatch probes. main deliberately never invokes arbitrary JDK operations.
class RouteSources {
    static String type(Class<?> c) { return c.getCanonicalName(); }
    static String declaration(Class<?>[] types) {
        var parts = new ArrayList<String>();
        for (int i=0;i<types.length;i++) parts.add(type(types[i])+" p"+i);
        return String.join(",",parts);
    }
    static List<Class<?>> parents(Class<?> c) {
        var result = new ArrayList<Class<?>>();
        if(c.getSuperclass()!=null) result.add(c.getSuperclass());
        result.addAll(List.of(c.getInterfaces()));
        return result;
    }
    public static void main(String[] args) throws Exception {
        var root=Path.of(args[1]);
        var owners=new TreeMap<String,List<String>>();
        for(var d:Files.readAllLines(Path.of(args[0]))) owners.computeIfAbsent(d.split("\\.")[0],k->new ArrayList<>()).add(d);
        for(var entry:owners.entrySet()){
            var c=Class.forName(entry.getKey().replace('/','.'));
            var pkg="deny_"+c.getSimpleName().toLowerCase(Locale.ROOT);
            var lines=new ArrayList<String>();
            lines.add("package cases."+pkg+";");
            lines.add("public class Main {");
            lines.add(" public static void main(String[] args){ System.out.println(\"source routes\"); }");
            int i=0;
            for(String d:entry.getValue()){
                String m=d.substring(d.indexOf('.')+1).split("\\(")[0], n="r"+(++i);
                String owner=type(c);
                if(m.startsWith("lambda:")) { lines.add(" static "+owner+" "+n+"sam(){ return task -> task.run(); } // "+d); continue; }
                var field=!d.contains("(");
                boolean ctor=m.equals("<init>");
                var pt=field?new Class<?>[0]:MethodType.fromMethodDescriptorString(d.substring(d.indexOf('(')),null).parameterArray();
                if(ctor && !Modifier.isPublic(c.getDeclaredConstructor(pt).getModifiers())) {
                    lines.add(" static class Protected"+n+" extends "+owner+" { Protected"+n+"("+declaration(pt)+"){super("+String.join(",",java.util.stream.IntStream.range(0,pt.length).mapToObj(j->"p"+j).toList())+");}} // "+d); continue;
                }
                boolean stat=field || !ctor && Modifier.isStatic(c.getMethod(m,pt).getModifiers());
                var exprs=new ArrayList<String>();
                for(int j=0;j<pt.length;j++)exprs.add("p"+j);
                var pars=declaration(pt);
                var argv=String.join(",",exprs);
                var recv=stat?owner:"v";
                var code=field?"Object val="+owner+"."+m+";":(ctor?"new "+owner:recv+"."+m)+"("+argv+");";
                var params=stat||ctor?pars:owner+" v"+(pars.isEmpty()?"":","+pars);
                lines.add(" interface F"+n+" {void apply("+pars+") throws Throwable;}");
                lines.add(" static void "+n+"direct("+params+") throws Throwable {"+code+"} // "+d);
                lines.add(" static void "+n+"lambda("+params+") throws Throwable {Action f=()->{"+code+"}; f.run();} // "+d);
                if(!field)lines.add(" static void "+n+"ref("+params+") throws Throwable {F"+n+" f="+(ctor?owner+"::new":recv+"::"+m)+"; f.apply("+argv+");} // "+d);
                var generic=stat||ctor?"<T> void "+n+"generic("+pars+")":"<T extends "+owner+"> void "+n+"generic(T v"+(pars.isEmpty()?"":","+pars)+")";
                lines.add(" static "+generic+" throws Throwable {"+code+"} // "+d);
                if(!stat&&!ctor)for(var sup:parents(c)){
                    if(!Modifier.isPublic(sup.getModifiers()))continue;
                    try {sup.getMethod(m,pt);}catch(NoSuchMethodException e){continue;}
                    lines.add(" static void "+n+"parent"+lines.size()+"("+type(sup)+" v"+(pars.isEmpty()?"":","+pars)+") throws Throwable {"+code+"} // "+d);
                }
            }
            lines.add(" interface Action {void run() throws Throwable;}");
            lines.add("}");
            var dir=root.resolve(pkg);Files.createDirectories(dir);Files.write(dir.resolve("Main.java"),lines);
        }
    }
}
