package review;

import java.io.*;
import java.lang.instrument.*;
import java.security.ProtectionDomain;
import java.util.*;
import org.objectweb.asm.*;

/** Measure which instructions ran in four actual, omitted mall-admin singleton classes. */
public class UsedCalls implements ClassFileTransformer {
    static final Set<String> tracked=new HashSet<>(Arrays.asList("com/google/gson/Gson","com/google/gson/GsonBuilder",
        "io/lettuce/core/metrics/MicrometerOptions","io/lettuce/core/resource/DefaultClientResources"));
    static final Set<String> seen=new HashSet<>();
    public static synchronized void hit(String line) {
        if(!seen.add(line)) return;
        try(PrintWriter out=new PrintWriter(new FileWriter("executed-calls.tsv",true))) { out.println(line); }
        catch(IOException e) { throw new UncheckedIOException(e); }
    }
    public byte[] transform(ClassLoader cl,String owner,Class<?> original,ProtectionDomain domain,byte[] bytes) {
        if(!tracked.contains(owner)) return null;
        ClassReader r=new ClassReader(bytes);
        ClassWriter w=new ClassWriter(r,ClassWriter.COMPUTE_MAXS);
        r.accept(new ClassVisitor(Opcodes.ASM9,w) {
            @Override public MethodVisitor visitMethod(int access,String name,String desc,String sig,String[] ex) {
                MethodVisitor dest=super.visitMethod(access,name,desc,sig,ex);
                String caller=owner+"\t"+name+desc;
                return new MethodVisitor(Opcodes.ASM9,dest) {
                    int line=0;
                    @Override public void visitLineNumber(int num,Label start) { line=num; super.visitLineNumber(num,start); }
                    void hit(String kind,String target) {
                        mv.visitLdcInsn(caller+"\t"+line+"\t"+kind+"\t"+target);
                        mv.visitMethodInsn(Opcodes.INVOKESTATIC,"review/UsedCalls","hit","(Ljava/lang/String;)V",false);
                    }
                    @Override public void visitMethodInsn(int op,String t,String n,String d,boolean itf) {
                        hit("method",t+"."+n+d); super.visitMethodInsn(op,t,n,d,itf);
                    }
                    @Override public void visitFieldInsn(int op,String t,String n,String d) {
                        hit("field",t+"."+n+d); super.visitFieldInsn(op,t,n,d);
                    }
                    @Override public void visitTypeInsn(int op,String t) {
                        hit("type",t); super.visitTypeInsn(op,t);
                    }
                };
            }
        },0);
        return w.toByteArray();
    }
}
