// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
import java.lang.reflect.Modifier;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.TreeMap;
import org.springframework.asm.ClassWriter;
import org.springframework.asm.Opcodes;
import org.springframework.asm.Type;

// Emit a verifier-shaped direct use for each public signature. These classes are
// static sweep inputs; their methods take the real receiver and arguments.
class MemberSites implements Opcodes {
    public static void main(String[] args) throws Exception {
        Path dir = Path.of(args[1], "memberaudit");
        Files.createDirectories(dir);
        int id = 0;
        for (String owner : Files.readAllLines(Path.of(args[0]))) {
            Class<?> c = Class.forName(owner.replace('/', '.'), false, MemberSites.class.getClassLoader());
            String cname = "memberaudit/Sites" + id++;
            var out = new ClassWriter(ClassWriter.COMPUTE_MAXS);
            out.visit(V17, ACC_PUBLIC, cname, null, "java/lang/Object", null);
            out.visitAnnotation("Lorg/springframework/web/bind/annotation/RestController;", true).visitEnd();
            var members = new TreeMap<String, java.lang.reflect.Member>();
            for (var m : c.getMethods()) members.put(m.getName() + Type.getMethodDescriptor(m), m);
            for (var k : c.getConstructors()) members.put("<init>" + Type.getConstructorDescriptor(k), k);
            for (var f : c.getFields()) members.put(f.getName()+":"+Type.getDescriptor(f.getType()), f);
            int index = 0;
            for (var e : members.entrySet()) {
                var m = e.getValue();
                boolean ctor = m instanceof java.lang.reflect.Constructor;
                boolean field = m instanceof java.lang.reflect.Field;
                boolean stat = Modifier.isStatic(m.getModifiers());
                String signature = e.getKey();
                String desc = field ? "()" + signature.substring(signature.indexOf(':')+1) : signature.substring(signature.indexOf('('));
                var ret = ctor ? Type.getType(c) : Type.getReturnType(desc);
                var inputs = new java.util.ArrayList<Type>();
                if (!ctor && !stat) inputs.add(Type.getType(c));
                inputs.addAll(java.util.List.of(Type.getArgumentTypes(desc)));
                String wrapper = "call" + index++;
                String wdesc = Type.getMethodDescriptor(ret, inputs.toArray(Type[]::new));
                var v = out.visitMethod(ACC_PUBLIC|ACC_STATIC, wrapper, wdesc, null, null);
                v.visitCode();
                if (ctor) { v.visitTypeInsn(NEW, owner); v.visitInsn(DUP); }
                int slot = 0;
                for (var type : inputs) {
                    v.visitVarInsn(type.getOpcode(ILOAD), slot);
                    slot += type.getSize();
                }
                if (field) {
                    v.visitFieldInsn(stat ? GETSTATIC : GETFIELD, owner, m.getName(), ret.getDescriptor());
                } else {
                    int op = ctor ? INVOKESPECIAL : stat ? INVOKESTATIC : c.isInterface() ? INVOKEINTERFACE : INVOKEVIRTUAL;
                    v.visitMethodInsn(op, owner, ctor ? "<init>" : m.getName(), desc, c.isInterface());
                }
                v.visitInsn(ret.getOpcode(IRETURN));
                v.visitMaxs(0,0);
                v.visitEnd();
                System.out.println(cname + "\t" + wrapper + wdesc + "\t" + owner + "\t" + signature);
            }
            out.visitEnd();
            Files.write(Path.of(args[1], cname + ".class"), out.toByteArray());
        }
    }
}
