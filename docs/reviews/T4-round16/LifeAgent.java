package review;

import java.lang.instrument.*;
import java.lang.reflect.Method;
import java.security.ProtectionDomain;
import org.objectweb.asm.*;
import org.objectweb.asm.commons.AdviceAdapter;

/** Observe at Spring's call instruction, before dispatch, preserving its caller and arguments. */
public class LifeAgent {
    public static synchronized void hit(Object bean, String owner, String method, String caller) {
        System.out.println("LIFE\t"+bean.getClass().getName()+"\t"+owner+"\t"+method+"\t"+caller);
    }
    public static void reflect(Object bean, Method m, String caller) {
        hit(bean,m.getDeclaringClass().getName(),m.getName(),caller);
    }
    public static void premain(String arg, Instrumentation inst) {
        inst.addTransformer(new ClassFileTransformer() {
            public byte[] transform(ClassLoader l,String owner,Class<?> previous,ProtectionDomain pd,byte[] data) {
                if(owner==null || !(owner.startsWith("org/springframework/beans/factory/support/DisposableBeanAdapter") ||
                    owner.startsWith("org/springframework/beans/factory/annotation/InitDestroyAnnotationBeanPostProcessor$Lifecycle") ||
                    owner.endsWith("/AbstractAutowireCapableBeanFactory") || owner.endsWith("/DefaultListableBeanFactory") || owner.endsWith("/SpringApplication") || owner.endsWith("/SimpleApplicationEventMulticaster"))) return null;
                ClassReader r=new ClassReader(data);
                ClassWriter w=new ClassWriter(r,ClassWriter.COMPUTE_MAXS);
                r.accept(new ClassVisitor(Opcodes.ASM9,w) {
                    public MethodVisitor visitMethod(int access,String method,String desc,String sig,String[] errors) {
                        var mv=super.visitMethod(access,method,desc,sig,errors);
                        return new AdviceAdapter(Opcodes.ASM9,mv,access,method,desc) {
                            public void visitMethodInsn(int op,String target,String called,String descriptor,boolean iface) {
                                String caller=owner+"."+method;
                                if(target.equals("java/lang/reflect/Method") && called.equals("invoke") &&
                                    (method.equals("invoke") || method.contains("CustomInitMethod") || method.contains("CustomDestroyMethod"))) {
                                    // Rotate (Method, receiver, args) without allocating locals.
                                    dupX2();pop();dup2();swap();push(caller);
                                    super.visitMethodInsn(INVOKESTATIC,"review/LifeAgent","reflect","(Ljava/lang/Object;Ljava/lang/reflect/Method;Ljava/lang/String;)V",false);
                                    dup2X1();pop2();
                                } else if(op==INVOKEINTERFACE && (target.equals("org/springframework/boot/CommandLineRunner") ||
                                    target.equals("org/springframework/boot/ApplicationRunner") || target.equals("org/springframework/context/ApplicationListener"))
                                    && (called.equals("run") || called.equals("onApplicationEvent"))) {
                                    dup2();pop();push(target);push(called);push(caller);
                                    super.visitMethodInsn(INVOKESTATIC,"review/LifeAgent","hit","(Ljava/lang/Object;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)V",false);
                                } else if(descriptor.equals("()V") && (called.equals("afterPropertiesSet") || called.equals("destroy") ||
                                    called.equals("afterSingletonsInstantiated") || called.equals("close")) && op==INVOKEINTERFACE) {
                                    dup();push(target);push(called);push(caller);
                                    super.visitMethodInsn(INVOKESTATIC,"review/LifeAgent","hit","(Ljava/lang/Object;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)V",false);
                                }
                                super.visitMethodInsn(op,target,called,descriptor,iface);
                            }
                        };
                    }
                },ClassReader.EXPAND_FRAMES);
                return w.toByteArray();
            }
        });
    }
}
