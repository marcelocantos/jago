// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.io.IOException;
import java.lang.module.ModuleFinder;
import java.lang.module.ModuleReference;
import java.net.URI;
import java.nio.file.FileSystem;
import java.nio.file.FileSystems;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;

/**
 * Prints package sets of the running JDK, one slash-name per line.
 * Args: boot | system | jrt | unresolved
 * boot is ModuleLayer.boot(). system is ModuleFinder.ofSystem().
 * jrt is every directory under jrt:/modules that contains a class file.
 * unresolved prints packages of system modules the boot layer did not resolve.
 */
public class Packages {
    public static void main(String[] args) throws Exception {
        if (args.length != 1) {
            throw new IllegalArgumentException("boot | system | jrt | unresolved");
        }
        switch (args[0]) {
            case "boot" -> print(boot());
            case "system" -> print(system());
            case "jrt" -> print(jrt());
            case "unresolved" -> unresolved();
            default -> throw new IllegalArgumentException(args[0]);
        }
    }

    static void print(Set<String> names) {
        for (String n : names) {
            System.out.println(n);
        }
        System.err.println("count " + names.size());
    }

    static Set<String> boot() {
        TreeSet<String> out = new TreeSet<>();
        for (Module m : ModuleLayer.boot().modules()) {
            for (String p : m.getPackages()) {
                if (!p.isEmpty()) {
                    out.add(p.replace('.', '/'));
                }
            }
        }
        return out;
    }

    static Set<String> system() {
        TreeSet<String> out = new TreeSet<>();
        for (ModuleReference ref : ModuleFinder.ofSystem().findAll()) {
            for (String p : ref.descriptor().packages()) {
                if (!p.isEmpty()) {
                    out.add(p.replace('.', '/'));
                }
            }
        }
        return out;
    }

    static Set<String> jrt() throws IOException {
        TreeSet<String> out = new TreeSet<>();
        try (FileSystem fs = FileSystems.newFileSystem(URI.create("jrt:/"), Map.of())) {
            Path modules = fs.getPath("/modules");
            try (var walk = Files.walk(modules)) {
                walk.filter(p -> p.getFileName() != null && p.getFileName().toString().endsWith(".class"))
                        .forEach(p -> {
                            Path parent = p.getParent();
                            // /modules/<module>/<pkg...>/X.class
                            if (parent.getNameCount() <= 2) {
                                return;
                            }
                            String pkg = parent.subpath(2, parent.getNameCount()).toString();
                            out.add(pkg);
                        });
            }
        }
        return out;
    }

    static void unresolved() {
        Set<String> resolved = new TreeSet<>();
        for (Module m : ModuleLayer.boot().modules()) {
            resolved.add(m.getName());
        }
        for (ModuleReference ref : ModuleFinder.ofSystem().findAll()) {
            String name = ref.descriptor().name();
            if (resolved.contains(name)) {
                continue;
            }
            TreeSet<String> pkgs = new TreeSet<>();
            for (String p : ref.descriptor().packages()) {
                if (!p.isEmpty()) {
                    pkgs.add(p.replace('.', '/'));
                }
            }
            System.out.println("MODULE " + name + " packages " + pkgs.size());
            for (String p : pkgs) {
                System.out.println(p);
            }
        }
    }
}
