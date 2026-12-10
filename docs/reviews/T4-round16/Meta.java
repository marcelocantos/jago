import java.nio.file.*;
import java.util.*;
import org.objectweb.asm.*;
import org.objectweb.asm.tree.*;
/** Read declaration evidence separately from literal/accessor consumers. */
public class Meta {
    public static void main(String[] args) throws Exception {
        for(String a:Files.readAllLines(Path.of(args[0]))) {
            var node=new ClassNode();
            try(var in=Meta.class.getClassLoader().getResourceAsStream(a+".class")) {
                new ClassReader(Objects.requireNonNull(in,a)).accept(node,ClassReader.SKIP_CODE);
            }
            String retention="CLASS";
            var metas=new TreeSet<String>();
            var returns=new TreeSet<String>();
            for(var ann:node.visibleAnnotations==null?List.<AnnotationNode>of():node.visibleAnnotations) {
                if(ann.desc.equals("Ljava/lang/annotation/Retention;")) retention=((String[])ann.values.get(1))[1];
                if(!ann.desc.startsWith("Ljava/lang/annotation/")) metas.add(Type.getType(ann.desc).getInternalName());
            }
            for(var m:node.methods) {
                Type t=Type.getReturnType(m.desc);
                if(t.getSort()==Type.ARRAY)t=t.getElementType();
                if(t.getSort()==Type.OBJECT)returns.add(t.getInternalName());
            }
            System.out.println(String.join("\t",a,retention,String.join(",",metas),String.join(",",returns)));
        }
    }
}
