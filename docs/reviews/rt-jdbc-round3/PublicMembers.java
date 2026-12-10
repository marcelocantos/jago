// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
import java.lang.invoke.MethodType;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.TreeSet;

class PublicMembers {
    public static void main(String[] args) throws Exception {
        for (String name : Files.readAllLines(Path.of(args[0]))) {
            Class<?> c = Class.forName(name.replace('/', '.'), false, PublicMembers.class.getClassLoader());
            var signatures = new TreeSet<String>();
            for (var m : c.getMethods()) {
                signatures.add(m.getName() + MethodType.methodType(m.getReturnType(), m.getParameterTypes()).descriptorString());
            }
            for (var k : c.getConstructors()) {
                signatures.add("<init>" + MethodType.methodType(void.class, k.getParameterTypes()).descriptorString());
            }
            for (var f : c.getFields()) signatures.add(f.getName() + ":" + f.getType().descriptorString());
            for (String sig : signatures) System.out.println(name + "\t" + sig);
        }
    }
}
