package stress;

public record Rec(int x, int y) {
    public Rec {
        if (x < 0) {
            x = 0;
        }
    }

    public int manhattan() {
        return Math.abs(x) + Math.abs(y);
    }
}
