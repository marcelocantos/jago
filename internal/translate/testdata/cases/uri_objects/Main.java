package cases.uri_objects;

import java.net.URI;
import java.net.URISyntaxException;
import java.util.HashMap;
import java.util.Map;
import java.util.Objects;

public class Main {
    static class Animal {
    }

    static class Dog extends Animal implements Comparable<Dog> {
        public int compareTo(Dog o) {
            return 0;
        }
    }

    static void show(String s) {
        try {
            URI u = new URI(s);
            System.out.println(s + " -> scheme=" + u.getScheme() + " ssp=" + u.getSchemeSpecificPart() + " authority=" + u.getAuthority() + " user=" + u.getUserInfo() + " host=" + u.getHost() + " port=" + u.getPort()
                    + " path=" + u.getPath() + " rawPath=" + u.getRawPath() + " query=" + u.getQuery() + " rawQuery=" + u.getRawQuery() + " fragment=" + u.getFragment() + " abs=" + u.isAbsolute() + " opaque=" + u.isOpaque() + " str=" + u);
        } catch (URISyntaxException e) {
            System.out.println(s + " !! " + e.getMessage() + " | reason=" + e.getReason() + " index=" + e.getIndex() + " input=" + e.getInput());
        }
    }

    public static void main(String[] args) {
        for (String s : new String[] {
            "http://localhost:9966/petclinic/api/owners/12",
            "/api/owners/7",
            "https://user:pw@example.com:8443/a/b%20c/d?x=1&y=%C3%A9#frag",
            "mailto:someone@example.com",
            "urn:isbn:0451450523",
            "file:///etc/hosts",
            "../up/one?q",
            "",
            "#only",
            "http://example.com",
            "http://example.com/",
            "http://[::1]:8080/x",
            "http://192.168.0.1/a",
            "//host/path",
            "a/b c",
            "http://exa mple.com/",
            "http://example.com/a?b c",
            "http://example.com/a#b c",
            "1http://x",
            ":nope",
            "http:",
            "http://example.com/%zz",
            "http://my_host/x",
            "foo:bar#baz",
            "HTTP://EXAMPLE.com/Path",
            "http://example.com/ünï",
            "x:y:z",
            "http://example.com:/p",
            "http://example.com:port/p",
        }) {
            show(s);
        }
        URI base = URI.create("http://example.com/a/b/c?q=1#f");
        for (String r : new String[] {"d", "../d", "/d", "?x", "#g", "", "//other/z", "ftp://x/y", "./e/../f", "../../../g", "d/"}) {
            System.out.println(r + " => " + base.resolve(r) + " | " + base.resolve(URI.create(r)));
        }
        System.out.println(URI.create("http://a/b/./c/../d/").normalize() + " " + URI.create("a/../../b").normalize() + " " + URI.create("/a//b/").normalize() + " " + URI.create("http://a/b").normalize());
        URI one = URI.create("HTTP://Example.COM/x");
        URI two = URI.create("http://example.com/x");
        URI three = URI.create("http://example.com/X");
        System.out.println(one.equals(two) + " " + (one.hashCode() == two.hashCode()) + " " + two.equals(three) + " " + one.equals("http://example.com/x") + " " + two.hashCode() + " " + URI.create("mailto:a@b").hashCode() + " " + URI.create("/p?q#f").hashCode() + " " + two.compareTo(three));
        Map<URI, String> byUri = new HashMap<>();
        byUri.put(one, "first");
        System.out.println(byUri.get(two) + " " + byUri.get(three) + " " + two.toASCIIString() + " " + URI.create("http://x/é").toASCIIString());
        try {
            URI.create("bad uri");
        } catch (IllegalArgumentException e) {
            System.out.println(e.getMessage() + " / " + e.getCause().getClass().getName());
        }
        try {
            URI.create(null);
        } catch (NullPointerException e) {
            System.out.println("null uri");
        }

        Object nothing = null;
        System.out.println(Objects.toString(nothing, "fallback") + " " + Objects.toString(42, "fallback") + " " + Objects.toString(null, null) + " " + Objects.toString("s", null));
        Object dog = new Dog();
        Object animal = new Animal();
        Object text = "text";
        Object number = 5;
        Class<?>[] classes = {Animal.class, Dog.class, Object.class, String.class, Number.class, Integer.class, Comparable.class, CharSequence.class};
        for (Class<?> c : classes) {
            System.out.println(c.getSimpleName() + ": " + c.isInstance(dog) + " " + c.isInstance(animal) + " " + c.isInstance(text) + " " + c.isInstance(number) + " " + c.isInstance(null));
        }
        System.out.println(Dog.class.getSuperclass().getSimpleName() + " " + Animal.class.getSuperclass().getName() + " " + Animal.class.cast(dog).getClass().getSimpleName() + " " + Object.class.getSuperclass());
        try {
            Dog.class.cast(animal);
        } catch (ClassCastException e) {
            System.out.println(e.getMessage());
        }
    }
}
