package review;

import com.sun.source.tree.*;
import com.sun.source.util.*;
import java.lang.annotation.Annotation;
import java.lang.invoke.MethodType;
import java.lang.reflect.*;
import java.nio.file.*;
import java.util.*;
import javax.lang.model.element.*;
import javax.lang.model.type.*;
import javax.lang.model.util.*;
import javax.tools.*;

/** Correlate source positions with values returned by annotations on the archived classes. */
public final class AnnotationSites extends TreePathScanner<Void, Void> {
    private final Trees trees;
    private final Elements elements;
    private final Types types;
    private final Set<String> observed = new HashSet<>();
    private String declaration;
    private String owner;

    private AnnotationSites(JavacTask task) {
        trees = Trees.instance(task);
        elements = task.getElements();
        types = task.getTypes();
    }

    private String binary(TypeElement t) {
        return elements.getBinaryName(t).toString();
    }

    private String descriptor(TypeMirror input) {
        var type = types.erasure(input);
        return switch (type.getKind()) {
            case ARRAY -> "[" + descriptor(((ArrayType) type).getComponentType());
            case DECLARED -> "L" + binary((TypeElement) ((DeclaredType) type).asElement()).replace('.', '/') + ";";
            case VOID -> "V"; case BOOLEAN -> "Z"; case BYTE -> "B"; case CHAR -> "C";
            case SHORT -> "S"; case INT -> "I"; case LONG -> "J"; case FLOAT -> "F"; case DOUBLE -> "D";
            default -> throw new IllegalArgumentException(type.toString());
        };
    }

    private String descriptor(ExecutableElement method) {
        var value = new StringBuilder("(");
        for (var p : method.getParameters()) value.append(descriptor(p.asType()));
        return value.append(")").append(descriptor(method.getReturnType())).toString();
    }

    private static String descriptor(Method method) {
        return MethodType.methodType(method.getReturnType(), method.getParameterTypes()).descriptorString();
    }

    private void values(Object value) throws ReflectiveOperationException {
        if (value instanceof Annotation annotation) {
            for (Method m : annotation.annotationType().getDeclaredMethods()) {
                observed.add(annotation.annotationType().getName() + "." + m.getName() + descriptor(m));
                values(m.invoke(annotation));
            }
        } else if (value instanceof Enum<?> e) {
            var type = e.getDeclaringClass();
            observed.add(type.getName() + "." + e.name() + type.descriptorString());
        } else if (value.getClass().isArray()) {
            for (int i = 0; i < Array.getLength(value); i++) values(Array.get(value, i));
        }
    }

    private boolean observeDeclaration() throws ReflectiveOperationException {
        observed.clear();
        for (TreePath path = getCurrentPath(); path != null; path = path.getParentPath()) {
            if (!(path.getLeaf() instanceof VariableTree || path.getLeaf() instanceof MethodTree
                    || path.getLeaf() instanceof ClassTree)) continue;
            Element element = trees.getElement(path);
            if (element == null) return false;
            Element enc = element;
            while (enc != null && !(enc instanceof TypeElement)) enc = enc.getEnclosingElement();
            if (!(enc instanceof TypeElement t)) return false;
            owner = binary(t);
            Class<?> cls = Class.forName(owner, false, AnnotationSites.class.getClassLoader());
            AnnotatedElement subject;
            declaration = element.getSimpleName().toString();
            if (element.getKind() == ElementKind.FIELD) {
                subject = cls.getDeclaredField(declaration);
            } else if (element instanceof TypeElement) {
                subject = cls;
                declaration = "<class>";
            } else {
                var executable = element instanceof ExecutableElement m ? m :
                    element.getKind() == ElementKind.PARAMETER ? (ExecutableElement) element.getEnclosingElement() : null;
                if (executable == null || executable.getKind() != ElementKind.METHOD) return false;
                declaration = executable.getSimpleName() + descriptor(executable);
                Method match = null;
                for (var m : cls.getDeclaredMethods()) if ((m.getName()+descriptor(m)).equals(declaration)) match = m;
                if (match == null) throw new NoSuchMethodException(owner + "." + declaration);
                subject = match;
                if (element.getKind() == ElementKind.PARAMETER) {
                    int i = executable.getParameters().indexOf(element);
                    declaration += " parameter " + i;
                    subject = match.getParameters()[i];
                }
            }
            for (var annotation : subject.getDeclaredAnnotations()) values(annotation);
            return true;
        }
        return false;
    }

    private void record(Tree node, String role, String target) {
        if (!observed.contains(target)) return;
        var unit = getCurrentPath().getCompilationUnit();
        long pos = trees.getSourcePositions().getStartPosition(unit, node);
        System.out.printf("%s\t%s\t%d\t%s\t%s%n", owner, declaration, unit.getLineMap().getLineNumber(pos), role, target);
    }

    @Override public Void visitAnnotation(AnnotationTree a, Void unused) {
        try {
            if (observeDeclaration()) {
                Element type = trees.getElement(new TreePath(getCurrentPath(), a.getAnnotationType()));
                if (type instanceof TypeElement t) for (var arg : a.getArguments()) {
                    String name = arg instanceof AssignmentTree v ? v.getVariable().toString() : "value";
                    for (var method : ElementFilter.methodsIn(t.getEnclosedElements())) {
                        if (method.getSimpleName().contentEquals(name))
                            record(arg, "annotation element", binary(t) + "." + name + descriptor(method));
                    }
                }
            }
        } catch (ReflectiveOperationException ex) { throw new IllegalStateException(ex); }
        return super.visitAnnotation(a, unused);
    }

    @Override public Void visitMemberSelect(MemberSelectTree expression, Void unused) {
        for (TreePath p = getCurrentPath(); p != null; p = p.getParentPath()) {
            if (p.getLeaf() instanceof AnnotationTree) {
                var symbol = trees.getElement(getCurrentPath());
                if (symbol != null && symbol.getKind() == ElementKind.ENUM_CONSTANT) {
                    try {
                        if (observeDeclaration()) record(expression, "enum field",
                            binary((TypeElement) symbol.getEnclosingElement()) + "." + symbol.getSimpleName() + descriptor(symbol.asType()));
                    } catch (ReflectiveOperationException ex) { throw new IllegalStateException(ex); }
                }
                break;
            }
            if (p.getLeaf() instanceof MethodTree || p.getLeaf() instanceof ClassTree) break;
        }
        return super.visitMemberSelect(expression, unused);
    }

    public static void main(String[] args) throws Exception {
        var compiler = ToolProvider.getSystemJavaCompiler();
        try (var fm = compiler.getStandardFileManager(null, null, null)) {
            List<Path> inputs = new ArrayList<>();
            for (var dir : args) try (var paths = Files.walk(Path.of(dir))) {
                inputs.addAll(paths.filter(p -> p.toString().endsWith(".java")).sorted().toList());
            }
            var task = (JavacTask) compiler.getTask(null, fm, null, List.of("-proc:none", "-implicit:none"), null,
                    fm.getJavaFileObjectsFromPaths(inputs));
            var units = task.parse();
            task.analyze();
            var visitor = new AnnotationSites(task);
            for (var unit : units) visitor.scan(unit, null);
        }
    }
}
