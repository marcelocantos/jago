// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.io.InputStream;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;

import org.springframework.asm.AnnotationVisitor;
import org.springframework.asm.ClassReader;
import org.springframework.asm.ClassVisitor;
import org.springframework.asm.Handle;
import org.springframework.asm.MethodVisitor;
import org.springframework.asm.Opcodes;
import org.springframework.asm.Type;

/**
 * Lists where the classes of a jar ask the application context for beans:
 * what rt/security must account for (S33). One line per site:
 *
 *   owner#method TAB how TAB what
 *
 * how is the lookup method called (getBeanNamesForType, getBeanProvider,
 * getBean, containsBean, ...) with what the class or string constant
 * loaded before it, or "autowired" / "bean-parameter" with the type of
 * each parameter of an @Autowired method or constructor or of a @Bean
 * method (its generic signature when it has one).
 *
 * Run with the recorder's class path (it uses the ASM in spring-core):
 *
 *   java -cp 'lib/*' LookupScan.java lib/spring-security-config-X.jar ...
 */
public class LookupScan {
    static final Set<String> LOOKUPS = Set.of("getBeanNamesForType", "getBeanProvider", "getBean", "getBeansOfType", "getBeanNamesForAnnotation",
        "getBeansWithAnnotation", "containsBean", "containsBeanDefinition", "containsLocalBean", "findAnnotationOnBean", "beanNamesForTypeIncludingAncestors",
        "beansOfTypeIncludingAncestors", "beanOfTypeIncludingAncestors", "beanOfType");
    static final Set<String> OWNERS = Set.of("org/springframework/context/ApplicationContext", "org/springframework/beans/factory/BeanFactory",
        "org/springframework/beans/factory/ListableBeanFactory", "org/springframework/beans/factory/config/ConfigurableListableBeanFactory",
        "org/springframework/beans/factory/BeanFactoryUtils", "org/springframework/context/ConfigurableApplicationContext",
        "org/springframework/web/context/WebApplicationContext", "org/springframework/beans/factory/support/DefaultListableBeanFactory",
        "org/springframework/context/support/GenericApplicationContext", "org/springframework/beans/factory/config/ConfigurableBeanFactory");

    static final java.util.regex.Pattern HELPERS = java.util.regex.Pattern.compile("getBeanOrNull|getSharedOrBean|getOptionalBean|lazyBean|getBeanOfType|getOrLookup\\w*|getBean\\w*|getSingleBeanOrNull|getOptional\\w*");

    public static void main(String[] args) throws Exception {
        Set<String> out = new TreeSet<>();
        for (String path : args) {
            try (JarFile jar = new JarFile(path)) {
                for (JarEntry e : java.util.Collections.list(jar.entries())) {
                    if (!e.getName().endsWith(".class")) {
                        continue;
                    }
                    try (InputStream in = jar.getInputStream(e)) {
                        scan(new ClassReader(in), out);
                    }
                }
            }
        }
        out.forEach(System.out::println);
    }

    static void scan(ClassReader reader, Set<String> out) {
        String owner = reader.getClassName().replace('/', '.');
        reader.accept(new ClassVisitor(Opcodes.ASM9) {
            @Override
            public MethodVisitor visitMethod(int access, String name, String descriptor, String signature, String[] exceptions) {
                String site = owner + "#" + name;
                String params = signature != null ? signature : descriptor;
                return new MethodVisitor(Opcodes.ASM9) {
                    final List<String> constants = new ArrayList<>();

                    @Override
                    public AnnotationVisitor visitAnnotation(String annotation, boolean visible) {
                        if (annotation.equals("Lorg/springframework/beans/factory/annotation/Autowired;")) {
                            out.add(site + "\tautowired\t" + params);
                        }
                        if (annotation.equals("Lorg/springframework/context/annotation/Bean;") && !descriptor.startsWith("()")) {
                            out.add(site + "\tbean-parameter\t" + params);
                        }
                        return null;
                    }

                    @Override
                    public void visitLdcInsn(Object value) {
                        if (value instanceof Type t) {
                            constants.add(t.getClassName());
                        } else if (value instanceof String s && s.matches("[A-Za-z][A-Za-z0-9_.]*")) {
                            // A bean name; other strings are messages.
                            constants.add('"' + s + '"');
                        }
                    }

                    @Override
                    public void visitMethodInsn(int opcode, String target, String method, String desc, boolean isInterface) {
                        boolean context = LOOKUPS.contains(method) && (OWNERS.contains(target) || target.endsWith("ApplicationContext") || target.endsWith("BeanFactory"));
                        // Spring Security's own helpers that take the type to
                        // look up (getBeanOrNull(Class), getSharedOrBean(...),
                        // lazyBean(Class), ...): the type is at their call sites.
                        boolean helper = target.startsWith("org/springframework/security/") && HELPERS.matcher(method).matches() && desc.contains("Ljava/lang/Class;");
                        if (!context && !helper) {
                            return;
                        }
                        // The constants loaded since the last lookup: the type
                        // asked for, and the name when the lookup takes one (a
                        // type held in a field or passed in shows as "?").
                        boolean named = desc.startsWith("(Ljava/lang/String;");
                        List<String> asked = new ArrayList<>();
                        for (String c : constants) {
                            if (c.startsWith("\"") ? named : true) {
                                asked.add(c);
                            }
                        }
                        out.add(site + "\t" + (helper && !context ? "helper:" : "") + method + desc.substring(0, desc.indexOf(')') + 1) + "\t" + (asked.isEmpty() ? "?" : String.join(" ", asked)));
                        constants.clear();
                    }

                    @Override
                    public void visitInvokeDynamicInsn(String name, String desc, Handle bootstrap, Object... bootstrapArgs) {
                    }
                };
            }
        }, ClassReader.SKIP_FRAMES | ClassReader.SKIP_DEBUG);
    }
}
