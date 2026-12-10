package review;

import java.io.*;
import java.nio.file.*;
import java.util.*;
import java.util.jar.*;
import org.objectweb.asm.*;
import org.objectweb.asm.tree.*;

/** An isolated, single-reference class for each operand. Never executed as an application. */
public class CatalogueSeeds {
    public static void main(String[] args) throws Exception {
        SortedMap<String,String> probes = new TreeMap<>();
        for(String row:Files.readAllLines(Path.of(args[0]))) {
            String[] f=row.split("\t");
            probes.put(f[1], Set.of("interface-lookup","provider-signature","factory-key","injection-parameter","constructor-parameter","live-bean-interface").contains(f[0]) ? "interface" : "annotation");
        }
        try(var out=new JarOutputStream(Files.newOutputStream(Path.of(args[1])))) {
            int index=0;
            for(var p:probes.entrySet()) {
                String name="review/probes/P"+(++index), api=p.getKey();
                boolean iface=p.getValue().equals("interface");
                var w=new ClassWriter(0);
                w.visit(Opcodes.V17, Opcodes.ACC_PUBLIC|Opcodes.ACC_ABSTRACT,name,null,"java/lang/Object",iface?new String[]{api}:null);
                String placement="supertype";
                if(!iface) {
                    var node=new ClassNode();
                    try(var in=CatalogueSeeds.class.getClassLoader().getResourceAsStream(api+".class")) {
                        new ClassReader(Objects.requireNonNull(in,api)).accept(node, ClassReader.SKIP_CODE);
                    }
                    var sites=new HashSet<String>();
                    for(var ann:node.visibleAnnotations==null?List.<AnnotationNode>of():node.visibleAnnotations) {
                        if(ann.desc.equals("Ljava/lang/annotation/Target;")) {
                            for(Object val:(List<?>)ann.values.get(1)) sites.add(((String[])val)[1]);
                        }
                    }
                    String desc="L"+api+";";
                    if(sites.isEmpty() || sites.contains("TYPE")){
                        w.visitAnnotation(desc,true).visitEnd(); placement="type";
                    } else if(sites.contains("METHOD") || sites.contains("PARAMETER")){
                        var m=w.visitMethod(Opcodes.ACC_PUBLIC|Opcodes.ACC_ABSTRACT,"sample","(Ljava/lang/Object;)V",null,null);
                        if(sites.contains("METHOD")) {m.visitAnnotation(desc,true).visitEnd(); placement="method";}
                        else {m.visitParameterAnnotation(0,desc,true).visitEnd(); placement="parameter";}
                        m.visitEnd();
                    } else if(sites.contains("FIELD")){
                        var f=w.visitField(Opcodes.ACC_PUBLIC,"sample","Ljava/lang/Object;",null,null);
                        f.visitAnnotation(desc,true).visitEnd(); f.visitEnd(); placement="field";
                    } else {
                        // Metadata-only probe for annotation, package, type-use, constructor, or empty Target.
                        w.visitField(Opcodes.ACC_PUBLIC,"schemaReference",desc,null,null).visitEnd(); placement="descriptor only";
                    }
                }
                w.visitEnd(); out.putNextEntry(new JarEntry(name+".class")); out.write(w.toByteArray()); out.closeEntry();
                System.out.println(api+"\t"+name+"\t"+placement);
            }
        }
    }
}
