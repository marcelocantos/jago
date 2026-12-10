package review;

import java.io.*;
import java.nio.file.*;
import java.util.*;
import java.util.jar.*;
import org.objectweb.asm.*;
import org.objectweb.asm.tree.*;
import org.objectweb.asm.tree.analysis.*;

/** Enumerate the consumers and operands in the installed framework bytecode before reading the catalogue. */
public class Catalogue {
    static final SortedMap<String,ClassNode> types = new TreeMap<>();
    static final Map<String,String> jars = new HashMap<>();
    static final Set<String> factories = new TreeSet<>();
    static final Set<String> rows = new TreeSet<>();
    static final Set<String> lookups = Set.of("getBean", "getBeansOfType", "getBeanProvider",
        "getBeanNamesForType", "beanNamesForTypeIncludingAncestors", "beansOfTypeIncludingAncestors",
        "getBeanIfAvailable", "getBeanIfUnique", "loadFactories", "loadFactoryNames", "load");
    static boolean framework(String s) {
        return s.startsWith("org/springframework/") || s.startsWith("jakarta/") || s.startsWith("javax/");
    }
    static void record(String family, String t, ClassNode c, MethodNode m, int line, String consumer) {
        rows.add(String.join("\t",family,t,jars.get(c.name),c.name,m.name,Integer.toString(line),consumer));
    }
    static void inspect(ClassNode c, MethodNode m) throws AnalyzerException {
        if (m.instructions.size()==0) return;
        Frame<SourceValue>[] frames=null;
        int line=0;
        for (int i=0;i<m.instructions.size();i++) {
            var ins=m.instructions.get(i);
            if(ins instanceof LineNumberNode ln) line=ln.line;
            if(ins instanceof LdcInsnNode ldc && ldc.cst instanceof Type t && t.getSort()==Type.OBJECT) {
                var a=types.get(t.getInternalName());
                if(a!=null && framework(a.name) && (a.access&Opcodes.ACC_ANNOTATION)!=0)
                    record("annotation-literal",a.name,c,m,line,"ldc");
            }
            if(!(ins instanceof MethodInsnNode call) || !lookups.contains(call.name) ||
                !call.owner.startsWith("org/springframework/")) continue;
            Type[] args=Type.getArgumentTypes(call.desc);
            for (int p=0;p<args.length;p++) {
                if(!args[p].getDescriptor().equals("Ljava/lang/Class;")) continue;
                if(frames==null) frames=new Analyzer<>(new SourceInterpreter()).analyze(c.name,m);
                var f=frames[i];
                if(f==null) continue;
                for(var src:f.getStack(f.getStackSize()-args.length+p).insns) {
                    if(!(src instanceof LdcInsnNode l) || !(l.cst instanceof Type t) || t.getSort()!=Type.OBJECT) continue;
                    var target=types.get(t.getInternalName());
                    if(target!=null && framework(target.name) && (target.access&Opcodes.ACC_INTERFACE)!=0 &&
                       (target.access&Opcodes.ACC_ANNOTATION)==0)
                        record("interface-lookup",target.name,c,m,line,call.owner+"."+call.name);
                }
            }
        }
        // A context can supply a bean or a collection of beans as a typed
        // factory, setter, or constructor argument without emitting a class literal.
        boolean injection = m.visibleAnnotations!=null && m.visibleAnnotations.stream().anyMatch(a ->
            Set.of("Lorg/springframework/context/annotation/Bean;",
                   "Lorg/springframework/beans/factory/annotation/Autowired;",
                   "Ljakarta/inject/Inject;","Ljavax/inject/Inject;").contains(a.desc));
        if(injection || m.name.equals("<init>")) {
            String sig=m.signature==null ? m.desc : m.signature;
            var matches=java.util.regex.Pattern.compile("L([^:;<(]+)(?:;|<)").matcher(sig.substring(sig.indexOf('(')+1,sig.indexOf(')')));
            while(matches.find()) {
                var t=types.get(matches.group(1));
                if(t!=null && framework(t.name) && (t.access&Opcodes.ACC_INTERFACE)!=0 && (t.access&Opcodes.ACC_ANNOTATION)==0)
                    record(injection?"injection-parameter":"constructor-parameter",t.name,c,m,0,"parameter");
            }
        }
        if (m.signature!=null) {
            var matches=java.util.regex.Pattern.compile("Lorg/springframework/beans/factory/ObjectProvider<L([^;<]+);").matcher(m.signature);
            while(matches.find()) {
                var t=types.get(matches.group(1));
                if(t!=null && framework(t.name) && (t.access&Opcodes.ACC_INTERFACE)!=0)
                    record("provider-signature",t.name,c,m,0,"ObjectProvider");
            }
        }
    }
    public static void main(String[] args) throws Exception {
        try(var libs=Files.list(Path.of(args[0]))) {
            for(var p:libs.sorted().toList()) try(var jar=new JarFile(p.toFile())) {
                for(var e:Collections.list(jar.entries())) {
                    String n=e.getName();
                    if(n.equals("META-INF/spring.factories")) {
                        var entries=new Properties();
                        try(var in=jar.getInputStream(e)) { entries.load(in); }
                        for(String key:entries.stringPropertyNames()) factories.add(p.getFileName()+"\t"+key.replace('.','/'));
                    }
                    if(!n.endsWith(".class") || n.startsWith("META-INF/")) continue;
                    // Include EE providers as consumers of these APIs.
                    if(!framework(n) && !n.startsWith("org/apache/catalina/") && !n.startsWith("org/hibernate/") &&
                       !n.startsWith("org/apache/tomcat/")) continue;
                    var node=new ClassNode();
                    try(var in=jar.getInputStream(e)) {new ClassReader(in).accept(node,ClassReader.SKIP_FRAMES);}
                    types.putIfAbsent(node.name,node);
                    jars.putIfAbsent(node.name,p.getFileName().toString());
                }
            }
        }
        for(String item:factories) {
            String[] f=item.split("\t");
            var t=types.get(f[1]);
            if(t!=null && framework(t.name) && (t.access&Opcodes.ACC_INTERFACE)!=0 && (t.access&Opcodes.ACC_ANNOTATION)==0)
                rows.add(String.join("\t","factory-key",t.name,f[0],"META-INF/spring.factories","-", "0","registrations"));
        }
        for(String obs:Files.readAllLines(Path.of(args[1]))) {
            String[] f=obs.split("\\t");
            if(f.length<4 || !f[1].equals("interface")) continue;
            String name=f[3].replace('.','/');
            var t=types.get(name);
            if(t!=null && framework(name) && (t.access&Opcodes.ACC_INTERFACE)!=0 && (t.access&Opcodes.ACC_ANNOTATION)==0)
                rows.add(String.join("\t","live-bean-interface",name,jars.get(name),f[2],"-","0","Spring singleton"));
        }
        for(var c:types.values()) {
            for(var m:c.methods) {
                if((c.access&Opcodes.ACC_ANNOTATION)!=0 && Set.of("basePackages","basePackageClasses","scanBasePackages","scanBasePackageClasses").contains(m.name))
                    record("package-selector",c.name,c,m,0,m.name);
                if((c.access&Opcodes.ACC_ANNOTATION)!=0 && m.name.equals("value") && m.desc.startsWith("()[L")) {
                    var element=types.get(Type.getReturnType(m.desc).getElementType().getInternalName());
                    if(element!=null && element.visibleAnnotations!=null && element.visibleAnnotations.stream().anyMatch(a->
                        a.desc.equals("Ljava/lang/annotation/Repeatable;") && a.values!=null && ((Type)a.values.get(1)).getInternalName().equals(c.name)))
                        record("repeatable-container",c.name,c,m,0,element.name);
                }
                inspect(c,m);
            }
        }
        for(String row:rows) System.out.println(row);
    }
}
