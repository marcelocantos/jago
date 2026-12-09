package gap;

public record RecordMismatch(int x) {
    public int kept() {
        return x;
    }
}
