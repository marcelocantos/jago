package review;

import java.nio.file.*;
import org.springframework.asm.*;

/** Enumerate explicitly encoded RuntimeVisible annotation members. No source or sweep input. */
public final class StoredValues extends ClassVisitor {
    private String owner;
    StoredValues() { super(Opcodes.ASM9); }

    @Override public void visit(int version, int access, String name, String signature, String parent, String[] interfaces) {
        owner = name.replace('/', '.');
    }

    private AnnotationVisitor annotation(String declaration, String type, boolean visible) {
        if (!visible) return null;
        return new AnnotationVisitor(Opcodes.ASM9) {
            private void element(String name) {
                if (name != null) System.out.println(owner + "\t" + declaration + "\tannotation element\t" + type + "." + name);
            }
            @Override public void visit(String name, Object value) { element(name); }
            @Override public void visitEnum(String name, String desc, String constant) {
                element(name);
                System.out.println(owner + "\t" + declaration + "\tenum field\t" + Type.getType(desc).getClassName() + "." + constant + desc);
            }
            @Override public AnnotationVisitor visitArray(String name) { element(name); return this; }
            @Override public AnnotationVisitor visitAnnotation(String name, String desc) {
                element(name); return annotation(declaration, Type.getType(desc).getClassName(), true);
            }
        };
    }
    @Override public AnnotationVisitor visitAnnotation(String desc, boolean visible) {
        return annotation("<class>", Type.getType(desc).getClassName(), visible);
    }
    @Override public FieldVisitor visitField(int access, String name, String desc, String signature, Object value) {
        return new FieldVisitor(Opcodes.ASM9) {
            @Override public AnnotationVisitor visitAnnotation(String d, boolean visible) {
                return annotation(name, Type.getType(d).getClassName(), visible);
            }
        };
    }
    @Override public MethodVisitor visitMethod(int access, String name, String desc, String sig, String[] exceptions) {
        return new MethodVisitor(Opcodes.ASM9) {
            @Override public AnnotationVisitor visitAnnotation(String d, boolean visible) {
                return annotation(name + desc, Type.getType(d).getClassName(), visible);
            }
            @Override public AnnotationVisitor visitParameterAnnotation(int i, String d, boolean visible) {
                return annotation(name + desc + " parameter " + i, Type.getType(d).getClassName(), visible);
            }
        };
    }
    public static void main(String[] args) throws Exception {
        try (var files = Files.walk(Path.of(args[0]))) {
            for (var p : files.filter(f -> f.toString().endsWith(".class")).sorted().toList()) {
                new ClassReader(Files.readAllBytes(p)).accept(new StoredValues(), ClassReader.SKIP_CODE);
            }
        }
    }
}
