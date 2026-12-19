// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.frontend;

import com.sun.source.tree.ClassTree;
import com.sun.source.tree.CompilationUnitTree;
import com.sun.source.tree.ExpressionTree;
import com.sun.source.tree.MemberReferenceTree;
import com.sun.source.tree.MethodInvocationTree;
import com.sun.source.tree.MethodTree;
import com.sun.source.tree.NewClassTree;
import com.sun.source.tree.Tree;
import com.sun.source.tree.VariableTree;
import com.sun.source.util.JavacTask;
import com.sun.source.util.Plugin;
import com.sun.source.util.TaskEvent;
import com.sun.source.util.TaskListener;
import com.sun.source.util.TreePath;
import com.sun.source.util.Trees;
import com.sun.tools.javac.api.BasicJavacTask;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.io.Writer;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import javax.lang.model.element.Element;
import javax.lang.model.element.ElementKind;
import javax.lang.model.element.ExecutableElement;
import javax.lang.model.element.Name;
import javax.lang.model.element.TypeElement;
import javax.lang.model.element.VariableElement;
import javax.lang.model.type.ArrayType;
import javax.lang.model.type.DeclaredType;
import javax.lang.model.type.ExecutableType;
import javax.lang.model.type.IntersectionType;
import javax.lang.model.type.TypeKind;
import javax.lang.model.type.TypeMirror;
import javax.lang.model.type.TypeVariable;
import javax.lang.model.type.UnionType;
import javax.lang.model.type.WildcardType;
import javax.lang.model.util.Elements;
import javax.lang.model.util.Types;
import javax.tools.JavaFileManager;
import javax.tools.StandardJavaFileManager;
import javax.tools.StandardLocation;

/**
 * A javac plugin that writes every top-level class's attributed tree
 * as JSON once javac has finished attributing it, which is after
 * annotation processing: what Lombok or MapStruct generated is already
 * in the tree.
 *
 * <p>Usage: {@code -Xplugin:"JagoExport <output directory>"}.
 *
 * <p>The tree is serialised generically from the com.sun.source
 * interfaces, so no construct is left out by omission. Each node
 * carries its kind, line, resolved type and resolved symbol.
 */
public final class ExportPlugin implements Plugin {
    @Override
    public String getName() {
        return "JagoExport";
    }

    @Override
    public void init(JavacTask task, String... args) {
        if (args.length < 1) {
            throw new IllegalArgumentException("JagoExport: expected the output directory, then the source roots");
        }
        Path out = Path.of(args[0]);
        List<Path> roots = new ArrayList<>();
        for (int i = 1; i < args.length; i++) {
            roots.add(Path.of(args[i]).toAbsolutePath().normalize());
        }
        Exporter exporter = new Exporter(task, out, roots);
        task.addTaskListener(new TaskListener() {
            @Override
            public void finished(TaskEvent e) {
                // ANALYZE finishes once per top-level class, with that
                // class attributed and not yet lowered. javac discards
                // class bodies after generating code, so each class is
                // exported here and not at the end.
                if (e.getKind() == TaskEvent.Kind.ANALYZE && e.getCompilationUnit() != null && e.getTypeElement() != null) {
                    exporter.analyzed(e.getCompilationUnit(), e.getTypeElement());
                }
                if (e.getKind() == TaskEvent.Kind.COMPILATION) {
                    exporter.finish();
                }
            }
        });
    }

    static final class Exporter {
        private final Trees trees;
        private final Types types;
        private final Elements elements;
        private final Path out;
        private final StandardJavaFileManager files;
        private final Set<String> written = new HashSet<>();
        private final Map<Class<?>, List<Method>> props = new HashMap<>();
        private final Map<Element, Integer> localIds = new IdentityHashMap<>();
        private final List<String> unresolved = new ArrayList<>();
        private long expressions;
        private long expressionsTyped;
        private long calls;
        private long callsResolved;
        private int units;
        private boolean finished;

        private final List<Path> roots;
        private boolean captureSeen;
        private final Set<TypeVariable> capturesOpen = java.util.Collections.newSetFromMap(new IdentityHashMap<>());

        // sourceName names a source file without machine paths: relative
        // to the source root that holds it, or, for a file an annotation
        // processor generated, by its package path under "<generated>".
        private String sourceName(CompilationUnitTree cu) {
            Path p = Path.of(cu.getSourceFile().toUri()).toAbsolutePath().normalize();
            for (Path root : roots) {
                if (p.startsWith(root)) {
                    return root.relativize(p).toString().replace('\\', '/');
                }
            }
            String pkg = cu.getPackageName() == null ? "" : cu.getPackageName().toString().replace('.', '/') + "/";
            return "<generated>/" + pkg + p.getFileName();
        }

        Exporter(JavacTask task, Path out, List<Path> roots) {
            this.roots = roots;
            this.trees = Trees.instance(task);
            this.types = task.getTypes();
            this.elements = task.getElements();
            this.out = out;
            // javac's own file manager: the paths it searches, with what
            // jars' manifests name. jago holds them to what it hashed.
            this.files = (StandardJavaFileManager) ((BasicJavacTask) task).getContext().get(JavaFileManager.class);
        }

        private void paths(StringBuilder sb, StandardLocation location) {
            sb.append('[');
            Iterable<? extends Path> found = files.getLocationAsPaths(location);
            if (found != null) {
                String comma = "";
                for (Path p : found) {
                    sb.append(comma);
                    quote(sb, p.toString());
                    comma = ",";
                }
            }
            sb.append(']');
        }

        void analyzed(CompilationUnitTree cu, TypeElement type) {
            String binary = elements.getBinaryName(type).toString();
            if (binary.endsWith("package-info") || binary.equals("module-info")) {
                return;
            }
            if (!written.add(binary)) {
                return;
            }
            Tree tree = trees.getTree(type);
            if (tree == null) {
                unresolved.add(sourceName(cu) + ":0: no tree for class " + binary);
                return;
            }
            try {
                Files.createDirectories(out);
                String source = sourceName(cu);
                StringBuilder sb = new StringBuilder(1 << 16);
                sb.append("{\"file\":");
                quote(sb, source);
                sb.append(",\"class\":");
                quote(sb, binary.replace('.', '/'));
                sb.append(",\"tree\":");
                node(sb, cu, new TreePath(new TreePath(cu), tree), tree);
                sb.append("}\n");
                try (Writer w = Files.newBufferedWriter(out.resolve(binary + ".json"), StandardCharsets.UTF_8)) {
                    w.write(sb.toString());
                }
                units++;
            } catch (IOException e) {
                throw new UncheckedIOException(e);
            }
        }

        void finish() {
            if (finished) {
                return;
            }
            finished = true;
            try {
                Files.createDirectories(out);
                StringBuilder sb = new StringBuilder();
                sb.append("{\"units\":").append(units)
                    .append(",\"expressions\":").append(expressions)
                    .append(",\"expressions_typed\":").append(expressionsTyped)
                    .append(",\"calls\":").append(calls)
                    .append(",\"calls_resolved\":").append(callsResolved)
                    .append(",\"unresolved\":[");
                for (int i = 0; i < unresolved.size(); i++) {
                    if (i > 0) {
                        sb.append(',');
                    }
                    quote(sb, unresolved.get(i));
                }
                sb.append("],\"class_path\":");
                paths(sb, StandardLocation.CLASS_PATH);
                sb.append(",\"source_path\":");
                paths(sb, StandardLocation.SOURCE_PATH);
                sb.append("}\n");
                Files.writeString(out.resolve("summary.json"), sb.toString(), StandardCharsets.UTF_8);
            } catch (IOException e) {
                throw new UncheckedIOException(e);
            }
        }

        private void node(StringBuilder sb, CompilationUnitTree cu, TreePath path, Tree tree) {
            sb.append("{\"k\":\"").append(tree.getKind().name()).append('"');
            long pos = trees.getSourcePositions().getStartPosition(cu, tree);
            long line = pos >= 0 ? cu.getLineMap().getLineNumber(pos) : 0;
            if (line > 0) {
                sb.append(",\"l\":").append(line);
            }
            TypeMirror type = null;
            Element sym = null;
            try {
                type = trees.getTypeMirror(path);
            } catch (RuntimeException e) {
                // Left null: counted below when the node needs a type.
            }
            try {
                sym = trees.getElement(path);
            } catch (RuntimeException e) {
                // Left null.
            }
            if (type != null) {
                sb.append(",\"t\":");
                quote(sb, encode(type));
                if (captureSeen) {
                    // The type contains a captured wildcard, written
                    // as the capture's upper bound.
                    sb.append(",\"cap\":true");
                }
            }
            if (sym != null) {
                sb.append(",\"s\":");
                symbol(sb, sym);
            }
            if (tree instanceof MethodTree || tree instanceof ClassTree || tree instanceof VariableTree) {
                // Declarations: nothing more to check.
            } else if (tree instanceof ExpressionTree) {
                check(cu, path, tree, type, sym, line);
            }
            sb.append(",\"p\":{");
            boolean first = true;
            for (Method m : properties(tree.getKind().asInterface())) {
                // A case's constant labels appear both as expressions
                // and wrapped in its labels. Keep the labels only, so
                // no node is written or counted twice.
                if (tree.getKind() == Tree.Kind.CASE && m.getName().equals("getExpressions")) {
                    continue;
                }
                Object v;
                try {
                    v = m.invoke(tree);
                } catch (ReflectiveOperationException | RuntimeException e) {
                    continue;
                }
                if (v == null) {
                    continue;
                }
                StringBuilder vb = new StringBuilder();
                if (!value(vb, cu, path, v)) {
                    continue;
                }
                if (!first) {
                    sb.append(',');
                }
                first = false;
                quote(sb, propertyName(m.getName()));
                sb.append(':').append(vb);
            }
            sb.append("}}");
        }

        // check counts expressions and calls and records the ones javac
        // left without a type or a target.
        private void check(CompilationUnitTree cu, TreePath path, Tree tree, TypeMirror type, Element sym, long line) {
            Tree parent = path.getParentPath() == null ? null : path.getParentPath().getLeaf();
            // Names that are not values: the package in a package or
            // import declaration, the qualifier of a type name, an
            // annotation's element name.
            boolean nameOnly = false;
            for (TreePath p = path; p != null; p = p.getParentPath()) {
                Tree.Kind k = p.getLeaf().getKind();
                if (k == Tree.Kind.IMPORT || k == Tree.Kind.PACKAGE) {
                    nameOnly = true;
                    break;
                }
            }
            if (sym != null && (sym.getKind() == ElementKind.PACKAGE)) {
                nameOnly = true;
            }
            if (parent != null && parent.getKind() == Tree.Kind.ASSIGNMENT
                && path.getParentPath().getParentPath() != null
                && path.getParentPath().getParentPath().getLeaf().getKind() == Tree.Kind.ANNOTATION
                && ((com.sun.source.tree.AssignmentTree) parent).getVariable() == tree) {
                nameOnly = true;
            }
            if (nameOnly) {
                return;
            }
            expressions++;
            if (type != null && type.getKind() != TypeKind.ERROR && type.getKind() != TypeKind.OTHER) {
                expressionsTyped++;
            } else {
                unresolved.add(sourceName(cu) + ":" + line + ": no type for " + tree.getKind());
            }
            Element target = null;
            boolean isCall = false;
            if (tree instanceof MethodInvocationTree mi) {
                isCall = true;
                target = trees.getElement(new TreePath(path, mi.getMethodSelect()));
            } else if (tree instanceof NewClassTree) {
                isCall = true;
                target = sym;
            } else if (tree instanceof MemberReferenceTree) {
                isCall = true;
                target = sym;
            }
            if (isCall) {
                calls++;
                if (target instanceof ExecutableElement) {
                    callsResolved++;
                } else {
                    unresolved.add(sourceName(cu) + ":" + line + ": no target for " + tree.getKind());
                }
            }
        }

        private boolean value(StringBuilder sb, CompilationUnitTree cu, TreePath path, Object v) {
            if (v instanceof Tree t) {
                node(sb, cu, new TreePath(path, t), t);
                return true;
            }
            if (v instanceof Iterable<?> it) {
                sb.append('[');
                boolean first = true;
                for (Object x : it) {
                    StringBuilder xb = new StringBuilder();
                    if (x == null || !value(xb, cu, path, x)) {
                        continue;
                    }
                    if (!first) {
                        sb.append(',');
                    }
                    first = false;
                    sb.append(xb);
                }
                sb.append(']');
                return true;
            }
            if (v instanceof Boolean || v instanceof Integer || v instanceof Short || v instanceof Byte) {
                sb.append(v);
                return true;
            }
            if (v instanceof Long || v instanceof Double || v instanceof Float || v instanceof Character) {
                // As a tagged string: JSON numbers cannot carry every
                // long or the difference between float and double.
                sb.append("{\"lit\":\"").append(v.getClass().getSimpleName()).append("\",\"v\":");
                if (v instanceof Character c) {
                    sb.append((int) c.charValue());
                } else if (v instanceof Double d) {
                    quote(sb, Long.toString(Double.doubleToRawLongBits(d)));
                } else if (v instanceof Float f) {
                    quote(sb, Integer.toString(Float.floatToRawIntBits(f)));
                } else {
                    quote(sb, v.toString());
                }
                sb.append('}');
                return true;
            }
            if (v instanceof CharSequence || v instanceof Enum<?> || v instanceof Name) {
                quote(sb, v.toString());
                return true;
            }
            return false;
        }

        private List<Method> properties(Class<?> iface) {
            return props.computeIfAbsent(iface, c -> {
                Map<String, Method> byName = new TreeMap<>();
                for (Method m : c.getMethods()) {
                    if (m.getParameterCount() != 0 || Modifier.isStatic(m.getModifiers())) {
                        continue;
                    }
                    String n = m.getName();
                    if (!(n.startsWith("get") || n.startsWith("is") || n.startsWith("has"))) {
                        continue;
                    }
                    if (m.isAnnotationPresent(Deprecated.class)) {
                        continue;
                    }
                    if (n.equals("getKind") || n.equals("getClass") || n.equals("getLineMap")
                        || n.equals("getSourceFile") || n.equals("getDocComment")) {
                        continue;
                    }
                    byName.put(n, m);
                }
                return new ArrayList<>(byName.values());
            });
        }

        private static String propertyName(String method) {
            String n = method.startsWith("get") ? method.substring(3) : method;
            return Character.toLowerCase(n.charAt(0)) + n.substring(1);
        }

        private void symbol(StringBuilder sb, Element e) {
            sb.append("{\"k\":\"").append(e.getKind().name()).append('"');
            sb.append(",\"n\":");
            quote(sb, e.getSimpleName().toString());
            switch (e.getKind()) {
                case CLASS, INTERFACE, ENUM, ANNOTATION_TYPE, RECORD -> {
                    sb.append(",\"o\":");
                    quote(sb, binaryName((TypeElement) e));
                }
                case METHOD, CONSTRUCTOR, STATIC_INIT, INSTANCE_INIT -> {
                    ExecutableElement x = (ExecutableElement) e;
                    sb.append(",\"o\":");
                    quote(sb, owner(e));
                    sb.append(",\"d\":");
                    quote(sb, descriptor(x));
                    sb.append(",\"g\":");
                    quote(sb, encode(x.asType()));
                    if (x.isVarArgs()) {
                        sb.append(",\"va\":true");
                    }
                    if (!x.getTypeParameters().isEmpty()) {
                        // The method's own type parameters, in declared
                        // order: the translator binds a call's type
                        // arguments to them.
                        sb.append(",\"tp\":[");
                        for (int i = 0; i < x.getTypeParameters().size(); i++) {
                            if (i > 0) {
                                sb.append(',');
                            }
                            quote(sb, x.getTypeParameters().get(i).getSimpleName().toString());
                        }
                        sb.append(']');
                    }
                    flags(sb, e);
                }
                case FIELD, ENUM_CONSTANT -> {
                    VariableElement v = (VariableElement) e;
                    sb.append(",\"o\":");
                    quote(sb, owner(e));
                    sb.append(",\"d\":");
                    quote(sb, erased(v.asType()));
                    constant(sb, v);
                    flags(sb, e);
                }
                case LOCAL_VARIABLE, PARAMETER, EXCEPTION_PARAMETER, RESOURCE_VARIABLE, BINDING_VARIABLE -> {
                    Integer id = localIds.get(e);
                    if (id == null) {
                        id = localIds.size() + 1;
                        localIds.put(e, id);
                    }
                    sb.append(",\"id\":").append(id);
                    constant(sb, (VariableElement) e);
                }
                case PACKAGE -> {
                    sb.append(",\"o\":");
                    quote(sb, e.toString());
                }
                default -> {
                }
            }
            sb.append('}');
        }

        private void flags(StringBuilder sb, Element e) {
            Set<javax.lang.model.element.Modifier> m = e.getModifiers();
            if (m.contains(javax.lang.model.element.Modifier.STATIC)) {
                sb.append(",\"st\":true");
            }
            if (m.contains(javax.lang.model.element.Modifier.PRIVATE)) {
                sb.append(",\"pv\":true");
            }
            if (m.contains(javax.lang.model.element.Modifier.ABSTRACT)) {
                sb.append(",\"ab\":true");
            }
            if (m.contains(javax.lang.model.element.Modifier.FINAL)) {
                sb.append(",\"fi\":true");
            }
            if (m.contains(javax.lang.model.element.Modifier.DEFAULT)) {
                sb.append(",\"df\":true");
            }
        }

        private void constant(StringBuilder sb, VariableElement v) {
            Object c = v.getConstantValue();
            if (c == null) {
                return;
            }
            StringBuilder cb = new StringBuilder();
            if (value(cb, null, null, c)) {
                sb.append(",\"cv\":").append(cb);
            }
        }

        private String owner(Element e) {
            Element o = e.getEnclosingElement();
            while (o != null && !(o instanceof TypeElement)) {
                o = o.getEnclosingElement();
            }
            return o == null ? "" : binaryName((TypeElement) o);
        }

        private String binaryName(TypeElement t) {
            return elements.getBinaryName(t).toString().replace('.', '/');
        }

        private String descriptor(ExecutableElement x) {
            StringBuilder sb = new StringBuilder("(");
            for (VariableElement p : x.getParameters()) {
                sb.append(erased(p.asType()));
            }
            sb.append(')');
            sb.append(x.getKind() == ElementKind.CONSTRUCTOR ? "V" : erased(x.getReturnType()));
            return sb.toString();
        }

        private String erased(TypeMirror t) {
            TypeMirror e = types.erasure(t);
            switch (e.getKind()) {
                case BOOLEAN: return "Z";
                case BYTE: return "B";
                case SHORT: return "S";
                case CHAR: return "C";
                case INT: return "I";
                case LONG: return "J";
                case FLOAT: return "F";
                case DOUBLE: return "D";
                case VOID: return "V";
                case ARRAY: return "[" + erased(((ArrayType) e).getComponentType());
                case DECLARED: return "L" + binaryName((TypeElement) ((DeclaredType) e).asElement()) + ";";
                default: return "Ljava/lang/Object;";
            }
        }

        // encode writes a type with its type arguments, in the style of
        // a JVM generic signature.
        private String encode(TypeMirror t) {
            StringBuilder sb = new StringBuilder();
            captureSeen = false;
            capturesOpen.clear();
            encode(sb, t);
            return sb.toString();
        }

        private void encode(StringBuilder sb, TypeMirror t) {
            if (t == null) {
                sb.append("Ljava/lang/Object;");
                return;
            }
            switch (t.getKind()) {
                case BOOLEAN -> sb.append('Z');
                case BYTE -> sb.append('B');
                case SHORT -> sb.append('S');
                case CHAR -> sb.append('C');
                case INT -> sb.append('I');
                case LONG -> sb.append('J');
                case FLOAT -> sb.append('F');
                case DOUBLE -> sb.append('D');
                case VOID, NONE -> sb.append('V');
                case NULL -> sb.append('N');
                case ARRAY -> {
                    sb.append('[');
                    encode(sb, ((ArrayType) t).getComponentType());
                }
                case DECLARED -> {
                    DeclaredType d = (DeclaredType) t;
                    sb.append('L').append(binaryName((TypeElement) d.asElement()));
                    if (!d.getTypeArguments().isEmpty()) {
                        sb.append('<');
                        for (TypeMirror a : d.getTypeArguments()) {
                            encode(sb, a);
                        }
                        sb.append('>');
                    }
                    sb.append(';');
                }
                case TYPEVAR -> {
                    TypeVariable v = (TypeVariable) t;
                    if (v.toString().startsWith("capture#")) {
                        // A captured wildcard has no name to write. It
                        // is written as its upper bound and the node is
                        // flagged. A capture whose bound mentions itself
                        // stops at Object.
                        captureSeen = true;
                        if (!capturesOpen.add(v)) {
                            sb.append("Ljava/lang/Object;");
                        } else {
                            encode(sb, v.getUpperBound());
                            capturesOpen.remove(v);
                        }
                    } else {
                        sb.append('T').append(v.asElement().getSimpleName()).append(';');
                    }
                }
                case WILDCARD -> {
                    WildcardType w = (WildcardType) t;
                    if (w.getExtendsBound() != null) {
                        sb.append('+');
                        encode(sb, w.getExtendsBound());
                    } else if (w.getSuperBound() != null) {
                        sb.append('-');
                        encode(sb, w.getSuperBound());
                    } else {
                        sb.append('*');
                    }
                }
                case INTERSECTION -> {
                    sb.append('&');
                    for (TypeMirror b : ((IntersectionType) t).getBounds()) {
                        encode(sb, b);
                    }
                    sb.append(';');
                }
                case UNION -> {
                    sb.append('|');
                    for (TypeMirror b : ((UnionType) t).getAlternatives()) {
                        encode(sb, b);
                    }
                    sb.append(';');
                }
                case EXECUTABLE -> {
                    ExecutableType x = (ExecutableType) t;
                    sb.append('(');
                    for (TypeMirror p : x.getParameterTypes()) {
                        encode(sb, p);
                    }
                    sb.append(')');
                    encode(sb, x.getReturnType());
                }
                case PACKAGE -> sb.append('P');
                case ERROR -> sb.append('!');
                default -> sb.append('?').append(t.getKind().name()).append(';');
            }
        }

        static void quote(StringBuilder sb, String s) {
            sb.append('"');
            for (int i = 0; i < s.length(); i++) {
                char c = s.charAt(i);
                switch (c) {
                    case '"' -> sb.append("\\\"");
                    case '\\' -> sb.append("\\\\");
                    case '\n' -> sb.append("\\n");
                    case '\r' -> sb.append("\\r");
                    case '\t' -> sb.append("\\t");
                    default -> {
                        if (c < 0x20 || (c >= 0xD800 && c <= 0xDFFF) || c == 0x2028 || c == 0x2029) {
                            sb.append(String.format("\\u%04x", (int) c));
                        } else {
                            sb.append(c);
                        }
                    }
                }
            }
            sb.append('"');
        }
    }
}
