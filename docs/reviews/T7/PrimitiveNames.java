// Compare the reported Java owner/member pairs with the actual runtime classes.
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.lang.reflect.Method;
import java.util.HashSet;
import java.util.Set;

public class PrimitiveNames {
    static boolean has(Class<?> type, String name, Set<Class<?>> seen) {
        if (type == null || !seen.add(type)) return false;
        for (Method method : type.getDeclaredMethods()) {
            if (method.getName().equals(name)) return true;
        }
        for (Class<?> parent : type.getInterfaces()) {
            if (has(parent, name, seen)) return true;
        }
        return has(type.getSuperclass(), name, seen);
    }
    public static void main(String[] args) throws Exception {
        var input = new BufferedReader(new InputStreamReader(System.in));
        for (String line; (line = input.readLine()) != null;) {
            String[] parts = line.split("\\.", 2);
            try {
                Class<?> type = Class.forName(parts[0].replace('/', '.'), false, ClassLoader.getPlatformClassLoader());
                boolean exists = parts[1].equals("<init>") ? !type.isInterface() :
                    has(type, parts[1], new HashSet<>()) || has(Object.class, parts[1], new HashSet<>());
                System.out.println(line + "\t" + exists);
            } catch (ClassNotFoundException | LinkageError e) {
                System.out.println(line + "\tunknown");
            }
        }
    }
}
