import java.io.*;
import java.nio.file.*;
import java.util.*;
import java.util.jar.*;
import java.util.zip.*;
import org.objectweb.asm.*;

/** Inspect the exact archives, including jars nested in BOOT-INF/lib. */
public class Audit {
    static List<String> ordinary;
    static Set<String> rows = new TreeSet<>();
    static String archive, owner;
    static void record(String kind, String annotation, String member) {
        if (annotation == null || ordinary.stream().noneMatch(p -> p.endsWith("/") ? annotation.startsWith(p) : annotation.equals(p))) return;
        rows.add(String.join("\t",kind,annotation,archive,owner,member));
    }
    static void inspect(byte[] bytes) {
        ClassReader reader = new ClassReader(bytes);
        owner = reader.getClassName();
        if ((reader.getAccess() & Opcodes.ACC_ANNOTATION) != 0) record("declaration",owner,"-");
        reader.accept(new ClassVisitor(Opcodes.ASM9) {
            void carrier(String desc, String member) {record("carrier",Type.getType(desc).getInternalName(),member);}
            @Override public AnnotationVisitor visitAnnotation(String desc, boolean visible) { carrier(desc,"<class>"); return null; }
            @Override public FieldVisitor visitField(int a,String n,String d,String s,Object v) {
                return new FieldVisitor(Opcodes.ASM9) {
                    @Override public AnnotationVisitor visitAnnotation(String desc,boolean v) { carrier(desc,"field "+n); return null; }
                };
            }
            @Override public MethodVisitor visitMethod(int a,String n,String d,String s,String[] e) {
                return new MethodVisitor(Opcodes.ASM9) {
                    @Override public AnnotationVisitor visitAnnotation(String desc,boolean v) { carrier(desc,n+d); return null; }
                    @Override public AnnotationVisitor visitParameterAnnotation(int p,String desc,boolean v) { carrier(desc,n+d+" parameter "+p); return null; }
                    @Override public void visitLdcInsn(Object v) {
                        if (v instanceof Type t && t.getSort()==Type.OBJECT) record("literal",t.getInternalName(),n+d);
                        if (v instanceof String word && word.indexOf('.')>0) record("name",word.replace('.','/'),n+d);
                    }
                    @Override public void visitMethodInsn(int op,String target,String method,String desc,boolean iface) {
                        if (iface) record("invoke",target,n+d);
                    }
                };
            }
        },ClassReader.SKIP_DEBUG|ClassReader.SKIP_FRAMES);
    }
    public static void main(String[] args) throws Exception {
        ordinary=Files.readAllLines(Path.of(args[1]));
        try (ZipFile zip=new ZipFile(args[0])) {
            for (var entry:Collections.list(zip.entries())) {
                String path=entry.getName();
                if (path.startsWith("BOOT-INF/classes/") && path.endsWith(".class")) {
                    archive="application"; try(var in=zip.getInputStream(entry)){inspect(in.readAllBytes());}
                } else if (path.startsWith("BOOT-INF/lib/") && path.endsWith(".jar")) {
                    archive=path.substring(path.lastIndexOf('/')+1);
                    try(var jar=new ZipInputStream(zip.getInputStream(entry))) {
                        ZipEntry file;
                        while((file=jar.getNextEntry())!=null)
                            if(file.getName().endsWith(".class") && !file.getName().startsWith("META-INF/")) inspect(jar.readAllBytes());
                    }
                }
            }
        }
        for(String row:rows) System.out.println(row);
    }
}
