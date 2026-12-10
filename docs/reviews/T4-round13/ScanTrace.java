package review;

import java.io.*;
import java.lang.instrument.*;
import java.security.ProtectionDomain;
import org.objectweb.asm.*;

/** Log the input to Spring's component search, including lookup through the component index. */
public class ScanTrace {
    public static synchronized void record(String receiver,String base) {
        try (PrintWriter out=new PrintWriter(new FileWriter("scan-roots.tsv",true))) {
            out.println(receiver+"\t"+base);
        } catch(IOException e) { throw new UncheckedIOException(e); }
    }
    public static void premain(String ignored,Instrumentation inst) {
        if ("used".equals(ignored)) inst.addTransformer(new UsedCalls());
        inst.addTransformer(new ClassFileTransformer() {
            public byte[] transform(ClassLoader cl,String n,Class<?> original,ProtectionDomain domain,byte[] bytes) {
                if(!"org/springframework/context/annotation/ClassPathScanningCandidateComponentProvider".equals(n)) return null;
                ClassReader r=new ClassReader(bytes);
                ClassWriter w=new ClassWriter(r,ClassWriter.COMPUTE_MAXS);
                r.accept(new ClassVisitor(Opcodes.ASM9,w) {
                    @Override public MethodVisitor visitMethod(int access,String name,String desc,String sig,String[] ex) {
                        MethodVisitor parent=super.visitMethod(access,name,desc,sig,ex);
                        if(!name.equals("findCandidateComponents") || !desc.equals("(Ljava/lang/String;)Ljava/util/Set;")) return parent;
                        return new MethodVisitor(Opcodes.ASM9,parent) {
                            @Override public void visitCode() {
                                super.visitCode();
                                visitVarInsn(Opcodes.ALOAD,0);
                                visitMethodInsn(Opcodes.INVOKEVIRTUAL,"java/lang/Object","getClass","()Ljava/lang/Class;",false);
                                visitMethodInsn(Opcodes.INVOKEVIRTUAL,"java/lang/Class","getName","()Ljava/lang/String;",false);
                                visitVarInsn(Opcodes.ALOAD,1);
                                visitMethodInsn(Opcodes.INVOKESTATIC,"review/ScanTrace","record","(Ljava/lang/String;Ljava/lang/String;)V",false);
                            }
                        };
                    }
                },0);
                return w.toByteArray();
            }
        });
    }
}
