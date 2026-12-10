package recipe;

import java.lang.reflect.AnnotatedParameterizedType;
import java.util.List;
import org.jspecify.annotations.Nullable;

public class TypeUse {
    public List<@Nullable String> titles;

    public static void main(String[] args) throws Exception {
        var parameterized = (AnnotatedParameterizedType) TypeUse.class.getField("titles").getAnnotatedType();
        for (var annotation : parameterized.getAnnotatedActualTypeArguments()[0].getAnnotations()) {
            System.out.println("TYPE ANNOTATION " + annotation.annotationType().getName());
        }
    }
}
