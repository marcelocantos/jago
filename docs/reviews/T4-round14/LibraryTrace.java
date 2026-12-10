package review;

import java.io.*;
import java.lang.instrument.*;
import java.nio.file.*;
import java.security.ProtectionDomain;
import java.util.*;
import java.util.concurrent.ConcurrentHashMap;
import org.objectweb.asm.*;

/** Observe first execution per method of every jar under review, with its actual calling stack. */
public class LibraryTrace {
    private static final Set<String> seen = ConcurrentHashMap.newKeySet();
    private static PrintWriter out;

    public static void hit(String key) {
        if (!seen.add(key)) return;
        StringBuilder row = new StringBuilder(key);
        for (StackTraceElement e : new Throwable().getStackTrace()) {
            if (!e.getClassName().equals(LibraryTrace.class.getName())) row.append('\t').append(e);
        }
        synchronized (out) { out.println(row); out.flush(); }
    }

    public static void premain(String names, Instrumentation inst) throws IOException {
        Set<String> jars = new HashSet<>(Files.readAllLines(Paths.get(names)));
        out = new PrintWriter("executions.tsv", "UTF-8");
        inst.addTransformer(new ClassFileTransformer() {
            public byte[] transform(ClassLoader loader, String name, Class<?> old, ProtectionDomain domain, byte[] bytes) {
                if (domain == null || domain.getCodeSource() == null) return null;
                String src = domain.getCodeSource().getLocation().toString();
                String jar = null;
                for (String j : jars) {
                    if (src.endsWith("/" + j) || src.contains("/" + j + "!")) { jar = j; break; }
                }
                boolean setters = "vip/eladmin/utils/SecurityUtils".equals(name) ||
                                  "vip/eladmin/config/properties/RsaProperties".equals(name);
                boolean connector = "vip/eladmin/config/webConfig/QueryCustomizer".equals(name);
                if (setters) jar = "application-setter";
                if (connector) jar = "application-connector";
                if (jar == null) return null;
                String prefix = jar + "\t" + name + "\t";
                System.out.println("TRACE_CLASS\t" + jar + "\t" + name);
                ClassReader reader = new ClassReader(bytes);
                ClassWriter writer = new ClassWriter(reader, ClassWriter.COMPUTE_MAXS);
                reader.accept(new ClassVisitor(Opcodes.ASM9, writer) {
                    @Override public MethodVisitor visitMethod(int access, String method, String desc, String sig, String[] ex) {
                        MethodVisitor mv = super.visitMethod(access, method, desc, sig, ex);
                        if ((setters && !method.startsWith("set")) || (connector && !method.equals("customize"))) return mv;
                        return new MethodVisitor(Opcodes.ASM9, mv) {
                            @Override public void visitCode() {
                                super.visitCode();
                                visitLdcInsn(prefix + method + desc);
                                visitMethodInsn(Opcodes.INVOKESTATIC, "review/LibraryTrace", "hit", "(Ljava/lang/String;)V", false);
                            }
                        };
                    }
                }, 0);
                return writer.toByteArray();
            }
        });
    }
}
