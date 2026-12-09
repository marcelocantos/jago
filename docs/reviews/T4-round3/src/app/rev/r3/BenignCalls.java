package rev.r3;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.ObjectInputStream;
import java.io.Serializable;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.WrongMethodTypeException;
import java.lang.reflect.Array;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Modifier;
import java.lang.reflect.UndeclaredThrowableException;
import javax.naming.NamingException;

/** Members the catalog calls benign, next to siblings it must still report. */
public class BenignCalls {
    public boolean modifiers() {
        return Modifier.isPublic(Modifier.PUBLIC);
    }

    public int length(Object array) {
        return Array.getLength(array);
    }

    public Object get(Object array) {
        return Array.get(array, 0);
    }

    public void set(Object array) {
        Array.set(array, 0, "a");
    }

    public Object allocate() {
        return Array.newInstance(String.class, 1);
    }

    /** Not in benign_members. The primitive overloads of Array.get are not either. */
    public int getInt(Object array) {
        return Array.getInt(array, 0);
    }

    public MethodHandles.Lookup lookup() {
        return MethodHandles.lookup();
    }

    public MethodHandles.Lookup publicLookup() {
        return MethodHandles.publicLookup();
    }

    public MethodHandles.Lookup privateLookup(Class<?> type) throws Exception {
        return MethodHandles.privateLookupIn(type, MethodHandles.lookup());
    }

    public java.lang.invoke.MethodHandle identity() {
        return MethodHandles.identity(String.class);
    }

    public Throwable target() {
        return new InvocationTargetException(new RuntimeException("x")).getTargetException();
    }

    public Throwable undeclared() {
        return new UndeclaredThrowableException(new RuntimeException("x")).getUndeclaredThrowable();
    }

    public WrongMethodTypeException wrong() {
        return new WrongMethodTypeException("x");
    }

    public String naming() {
        return new NamingException("x").getExplanation();
    }

    public static class Holder implements Serializable {
        private static final long serialVersionUID = 1L;
        private String name;

        private void readObject(ObjectInputStream in) throws IOException, ClassNotFoundException {
            in.defaultReadObject();
        }
    }

    public static class MyIn extends ObjectInputStream {
        public MyIn() throws IOException {
            super(new ByteArrayInputStream(new byte[0]));
        }

        public void fields() throws IOException, ClassNotFoundException {
            readFields();
        }

        public void shut() throws IOException {
            close();
        }

        public void viaSuperClose() throws IOException {
            super.close();
        }
    }

    public Object read(ObjectInputStream in) throws Exception {
        return in.readObject();
    }

    public void fields(ObjectInputStream in) throws Exception {
        in.readFields();
    }

    public void shut(ObjectInputStream in) throws Exception {
        in.close();
    }
}
