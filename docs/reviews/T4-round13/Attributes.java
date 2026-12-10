package review;

import java.nio.file.*;
import java.util.*;
import org.objectweb.asm.*;
import org.objectweb.asm.commons.*;
import org.objectweb.asm.tree.*;

/** Visits the class structure twice: all typed references, then located annotation values. */
public class Attributes {
    static String owner;
    static final Map<String,Map<String,String>> elements = new HashMap<>();
    static String element(String type, Object name) {
        Map<String,String> methods = elements.computeIfAbsent(type,t -> {
            var result = new HashMap<String,String>();
            try (var in=Attributes.class.getClassLoader().getResourceAsStream(t+".class")) {
                if(in!=null) new ClassReader(in).accept(new ClassVisitor(Opcodes.ASM9) {
                    @Override public MethodVisitor visitMethod(int access,String n,String desc,String sig,String[] exceptions) {
                        result.put(n,desc); return null;
                    }
                },ClassReader.SKIP_CODE);
            } catch(java.io.IOException ex) { throw new java.io.UncheckedIOException(ex); }
            return result;
        });
        return type+"."+name+methods.getOrDefault(name,"[unavailable]");
    }
    static void row(String location, String kind, String value) {
        System.out.println(owner + "\t" + location + "\t" + kind + "\t" + value);
    }
    static void annotations(String where, List<? extends AnnotationNode> annotations) {
        if (annotations == null) return;
        for (AnnotationNode a : annotations) {
            String type = Type.getType(a.desc).getInternalName();
            row(where, "annotation", type);
            if (a.values == null) continue;
            for (int i=0;i<a.values.size();i+=2) {
                row(where,"element",element(type,a.values.get(i)));
                value(where,a.values.get(i+1));
            }
        }
    }
    static void value(String where, Object v) {
        if (v instanceof String[] e) row(where,"enum",Type.getType(e[0]).getInternalName()+"."+e[1]+e[0]);
        if (v instanceof AnnotationNode a) annotations(where,List.of(a));
        if (v instanceof List<?> a) for (Object x : a) value(where,x);
    }
    @SafeVarargs static void all(String where, List<? extends AnnotationNode>... lists) {
        for (var a : lists) annotations(where,a);
    }
    public static void main(String[] args) throws Exception {
        try (var paths=Files.walk(Path.of(args[0]))) {
            for(var file : paths.filter(p->p.toString().endsWith(".class")).sorted().toList()) {
                var r=new ClassReader(Files.readAllBytes(file));
                owner=r.getClassName();
                var refs=new TreeSet<String>();
                r.accept(new ClassRemapper(new ClassWriter(0),new Remapper(Opcodes.ASM9) {
                    @Override public String map(String name) { refs.add(name); return name; }
                }),0);
                for(var type:refs) row("-","type",type);
                var c=new ClassNode(); r.accept(c,0);
                all("",c.visibleAnnotations,c.invisibleAnnotations);
                all("<type>",c.visibleTypeAnnotations,c.invisibleTypeAnnotations);
                if(c.recordComponents!=null) for(var f:c.recordComponents)
                    all("<record>",f.visibleAnnotations,f.invisibleAnnotations,f.visibleTypeAnnotations,f.invisibleTypeAnnotations);
                for(var f:c.fields) all(f.name+f.desc,f.visibleAnnotations,f.invisibleAnnotations,f.visibleTypeAnnotations,f.invisibleTypeAnnotations);
                for(var m:c.methods) {
                    String site=m.name+m.desc;
                    all(site,m.visibleAnnotations,m.invisibleAnnotations,m.visibleTypeAnnotations,m.invisibleTypeAnnotations,
                        m.visibleLocalVariableAnnotations,m.invisibleLocalVariableAnnotations);
                    for(var params:Arrays.asList(m.visibleParameterAnnotations,m.invisibleParameterAnnotations))
                        if(params!=null) for(var a:params) annotations(site,a);
                    for(var h:m.tryCatchBlocks) all(site,h.visibleTypeAnnotations,h.invisibleTypeAnnotations);
                    for(var i:m.instructions) all(site,i.visibleTypeAnnotations,i.invisibleTypeAnnotations);
                    value(site,m.annotationDefault);
                }
            }
        }
    }
}
