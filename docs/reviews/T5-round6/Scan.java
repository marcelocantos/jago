import com.sun.source.tree.ClassTree;
import com.sun.source.tree.CompilationUnitTree;
import com.sun.source.tree.ExpressionTree;
import com.sun.source.tree.MemberReferenceTree;
import com.sun.source.tree.MethodInvocationTree;
import com.sun.source.tree.NewClassTree;
import com.sun.source.tree.Tree;
import com.sun.source.util.JavacTask;
import com.sun.source.util.TaskEvent;
import com.sun.source.util.TaskListener;
import com.sun.source.util.TreePath;
import com.sun.source.util.TreeScanner;
import com.sun.source.util.Trees;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import javax.lang.model.element.Element;
import javax.lang.model.element.ElementKind;
import javax.lang.model.element.ExecutableElement;
import javax.lang.model.element.TypeElement;
import javax.lang.model.element.VariableElement;
import javax.lang.model.type.ArrayType;
import javax.lang.model.type.DeclaredType;
import javax.lang.model.type.TypeMirror;
import javax.lang.model.util.Elements;
import javax.lang.model.util.Types;
import javax.tools.DiagnosticCollector;
import javax.tools.JavaCompiler;
import javax.tools.JavaFileObject;
import javax.tools.StandardJavaFileManager;
import javax.tools.StandardLocation;
import javax.tools.ToolProvider;

/**
 * Independent walk of javac's attributed trees, after annotation processing.
 * Parent chains are built by this program as it visits; it does not use
 * jago's plugin. One TSV row per node of each top-level type.
 */
public final class Scan {
    public static void main(String[] args) throws Exception {
        String cp = "";
        String release = "";
        Path out = null;
        Path classes = null;
        Path root = null;
        List<String> sources = new ArrayList<>();
        for (int i = 0; i < args.length; i++) {
            switch (args[i]) {
                case "--cp" -> cp = args[++i];
                case "--cp-file" -> cp = Files.readString(Path.of(args[++i])).trim();
                case "--out" -> out = Path.of(args[++i]);
                case "--classes" -> classes = Path.of(args[++i]);
                case "--root" -> root = Path.of(args[++i]).toAbsolutePath().normalize();
                case "--release" -> release = args[++i];
                case "--sources" -> {
                    for (String line : Files.readString(Path.of(args[++i])).split("\n")) {
                        if (!line.isBlank()) {
                            sources.add(line.trim());
                        }
                    }
                }
                default -> sources.add(args[i]);
            }
        }
        if (out == null || sources.isEmpty()) {
            System.err.println("usage: Scan --out FILE [--classes DIR] [--root DIR] [--release N] [--cp PATH | --cp-file FILE] [--sources FILE] sources...");
            System.exit(2);
        }
        JavaCompiler compiler = ToolProvider.getSystemJavaCompiler();
        DiagnosticCollector<JavaFileObject> diags = new DiagnosticCollector<>();
        try (StandardJavaFileManager fm =
                compiler.getStandardFileManager(diags, Locale.ROOT, StandardCharsets.UTF_8)) {
            List<String> opts = new ArrayList<>(List.of("-proc:full", "-parameters", "-encoding", "UTF-8", "-nowarn"));
            if (!release.isEmpty()) {
                opts.add("--release");
                opts.add(release);
            }
            if (!cp.isEmpty()) {
                opts.add("-cp");
                opts.add(cp);
            }
            if (classes != null) {
                Files.createDirectories(classes);
                fm.setLocation(StandardLocation.CLASS_OUTPUT, List.of(classes.toFile()));
            }
            JavacTask task = (JavacTask) compiler.getTask(
                    null, fm, diags, opts, null, fm.getJavaFileObjectsFromStrings(sources));
            Walker walker = new Walker(Trees.instance(task), task.getTypes(), task.getElements(), root);
            task.addTaskListener(new TaskListener() {
                @Override
                public void finished(TaskEvent e) {
                    if (e.getKind() == TaskEvent.Kind.ANALYZE
                            && e.getTypeElement() != null
                            && e.getCompilationUnit() != null) {
                        walker.top(e.getCompilationUnit(), e.getTypeElement());
                    }
                }
            });
            Boolean ok = task.call();
            if (!Boolean.TRUE.equals(ok)) {
                diags.getDiagnostics().forEach(d -> System.err.println(d));
                System.exit(1);
            }
            if (walker.sb.isEmpty()) {
                System.err.println("scanner produced no rows");
                System.exit(1);
            }
            if (out.getParent() != null) {
                Files.createDirectories(out.getParent());
            }
            Files.writeString(out, walker.sb.toString(), StandardCharsets.UTF_8);
            System.err.println("SCAN_SUMMARY files=" + walker.files.size()
                    + " expressions=" + walker.expressions
                    + " untyped=" + walker.untyped
                    + " invocations=" + walker.invocations
                    + " constructors=" + walker.constructors
                    + " references=" + walker.references
                    + " calls_without_target=" + walker.callsWithoutTarget);
        }
    }

    static final class Walker {
        final Trees trees;
        final Types types;
        final Elements elements;
        final Path root;
        final StringBuilder sb = new StringBuilder();
        final Map<Element, Integer> ids = new IdentityHashMap<>();
        final java.util.Set<String> files = new java.util.HashSet<>();
        long expressions;
        long untyped;
        long invocations;
        long constructors;
        long references;
        long callsWithoutTarget;

        Walker(Trees trees, Types types, Elements elements, Path root) {
            this.trees = trees;
            this.types = types;
            this.elements = elements;
            this.root = root;
        }

        void top(CompilationUnitTree cu, TypeElement type) {
            Element enclosing = type.getEnclosingElement();
            if (enclosing == null || enclosing.getKind() != ElementKind.PACKAGE) {
                return;
            }
            Tree tree = trees.getTree(type);
            if (tree == null) {
                sb.append("NOTREE\t").append(elements.getBinaryName(type)).append('\n');
                return;
            }
            String binary = elements.getBinaryName(type).toString().replace('.', '/');
            Path src = Path.of(cu.getSourceFile().toUri()).toAbsolutePath().normalize();
            String file;
            if (root != null && src.startsWith(root)) {
                file = root.relativize(src).toString().replace('\\', '/');
            } else {
                file = src.toString();
            }
            files.add(file);
            new TreeScanner<Void, Void>() {
                TreePath path = new TreePath(cu);

                @Override
                public Void scan(Tree node, Void p) {
                    if (node == null) {
                        return null;
                    }
                    TreePath prev = path;
                    path = new TreePath(prev, node);
                    emit(binary, file, cu, node, path);
                    try {
                        return super.scan(node, p);
                    } finally {
                        path = prev;
                    }
                }
            }.scan(tree, null);
        }

        void emit(String top, String file, CompilationUnitTree cu, Tree node, TreePath path) {
            long pos = trees.getSourcePositions().getStartPosition(cu, node);
            long line = pos >= 0 ? cu.getLineMap().getLineNumber(pos) : 0;
            TypeMirror tm = null;
            Element sym = null;
            try {
                tm = trees.getTypeMirror(path);
            } catch (RuntimeException ignored) {
            }
            try {
                sym = trees.getElement(path);
            } catch (RuntimeException ignored) {
            }
            if (node instanceof MethodInvocationTree mi) {
                try {
                    sym = trees.getElement(new TreePath(path, mi.getMethodSelect()));
                } catch (RuntimeException ignored) {
                }
            }
            String type = tm == null ? "" : tm.toString().replace('\t', ' ').replace('\n', ' ');
            String typeKind = tm == null ? "" : tm.getKind().name();
            String symKind = "";
            String owner = "";
            String name = "";
            String desc = "";
            String id = "";
            if (sym instanceof ExecutableElement ex) {
                symKind = ex.getKind().name();
                owner = ownerOf(ex);
                name = ex.getSimpleName().toString();
                desc = descriptor(ex);
            } else if (sym instanceof TypeElement te) {
                symKind = te.getKind().name();
                owner = elements.getBinaryName(te).toString().replace('.', '/');
                name = te.getSimpleName().toString();
            } else if (sym instanceof VariableElement v) {
                symKind = v.getKind().name();
                name = v.getSimpleName().toString();
                owner = ownerOf(v);
                desc = erased(v.asType());
                if (v.getKind() == ElementKind.LOCAL_VARIABLE
                        || v.getKind() == ElementKind.PARAMETER
                        || v.getKind() == ElementKind.EXCEPTION_PARAMETER
                        || v.getKind() == ElementKind.RESOURCE_VARIABLE
                        || v.getKind() == ElementKind.BINDING_VARIABLE) {
                    id = Integer.toString(ids.computeIfAbsent(v, k -> ids.size() + 1));
                }
            } else if (sym != null) {
                symKind = sym.getKind().name();
                name = sym.getSimpleName().toString();
            }
            boolean expr = node instanceof ExpressionTree;
            boolean call = isCall(node);
            if (expr) {
                expressions++;
                if (typeKind.isEmpty() || typeKind.equals("ERROR") || typeKind.equals("OTHER")) {
                    untyped++;
                }
            }
            if (node instanceof MethodInvocationTree) {
                invocations++;
            } else if (node instanceof NewClassTree) {
                constructors++;
            } else if (node instanceof MemberReferenceTree) {
                references++;
            }
            if (call && !"METHOD".equals(symKind) && !"CONSTRUCTOR".equals(symKind)) {
                callsWithoutTarget++;
            }
            String parent = "";
            if (path.getParentPath() != null && path.getParentPath().getLeaf() != null) {
                parent = path.getParentPath().getLeaf().getKind().name();
            }
            sb.append(top).append('\t')
                    .append(enclosingBinary(path, top)).append('\t')
                    .append(file).append('\t')
                    .append(line).append('\t')
                    .append(node.getKind()).append('\t')
                    .append(expr ? "expr" : "other").append('\t')
                    .append(call ? "call" : "").append('\t')
                    .append(typeKind).append('\t')
                    .append(type).append('\t')
                    .append(symKind).append('\t')
                    .append(owner).append('\t')
                    .append(name).append('\t')
                    .append(desc).append('\t')
                    .append(id).append('\t')
                    .append(parent).append('\n');
        }

        String enclosingBinary(TreePath path, String top) {
            for (TreePath p = path; p != null; p = p.getParentPath()) {
                if (p.getLeaf() instanceof ClassTree) {
                    try {
                        Element e = trees.getElement(p);
                        if (e instanceof TypeElement te) {
                            return elements.getBinaryName(te).toString().replace('.', '/');
                        }
                    } catch (RuntimeException ignored) {
                    }
                }
            }
            return top;
        }

        static boolean isCall(Tree node) {
            return node instanceof MethodInvocationTree
                    || node instanceof NewClassTree
                    || node instanceof MemberReferenceTree;
        }

        String ownerOf(Element e) {
            Element o = e.getEnclosingElement();
            while (o != null && !(o instanceof TypeElement)) {
                o = o.getEnclosingElement();
            }
            return o == null ? "" : elements.getBinaryName((TypeElement) o).toString().replace('.', '/');
        }

        String descriptor(ExecutableElement x) {
            StringBuilder d = new StringBuilder("(");
            for (VariableElement p : x.getParameters()) {
                d.append(erased(p.asType()));
            }
            d.append(')');
            d.append(x.getKind() == ElementKind.CONSTRUCTOR ? "V" : erased(x.getReturnType()));
            return d.toString();
        }

        String erased(TypeMirror t) {
            TypeMirror e = types.erasure(t);
            return switch (e.getKind()) {
                case BOOLEAN -> "Z";
                case BYTE -> "B";
                case SHORT -> "S";
                case CHAR -> "C";
                case INT -> "I";
                case LONG -> "J";
                case FLOAT -> "F";
                case DOUBLE -> "D";
                case VOID -> "V";
                case ARRAY -> "[" + erased(((ArrayType) e).getComponentType());
                case DECLARED -> "L" + elements.getBinaryName((TypeElement) ((DeclaredType) e).asElement())
                                .toString().replace('.', '/') + ";";
                default -> "Ljava/lang/Object;";
            };
        }
    }
}
