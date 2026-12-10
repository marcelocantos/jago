package cases.r2_svc_layered;

import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Optional;

/** A small repository over a map, with Optional instead of null. */
public class Main {
    interface Repo<T> {
        Optional<T> find(String id);
        void save(String id, T value);
    }
    static class MapRepo<T> implements Repo<T> {
        private final Map<String, T> rows = new LinkedHashMap<>();
        public Optional<T> find(String id) { return Optional.ofNullable(rows.get(id)); }
        public void save(String id, T value) { rows.put(id, value); }
    }
    record Owner(String name) {}

    public static void main(String[] args) {
        Repo<Owner> repo = new MapRepo<>();
        System.out.println(repo.find("1").map(Owner::name).orElse("missing"));
        repo.save("1", new Owner("Ada"));
        repo.save("2", new Owner("Bea"));
        System.out.println(repo.find("1").flatMap(o -> Optional.of(o.name().toUpperCase())).orElse(""));
        System.out.println(repo.find("3").orElse(new Owner("none")).name());
        System.out.println(repo.find("2").filter(o -> o.name().startsWith("B")).isPresent());
    }
}
