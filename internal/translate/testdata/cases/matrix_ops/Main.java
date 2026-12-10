package cases.matrix_ops;

import java.util.Arrays;

public class Main {
    static double[][] identity(int n) {
        double[][] m = new double[n][n];
        for (int i = 0; i < n; i++) {
            m[i][i] = 1;
        }
        return m;
    }

    static double[][] mul(double[][] a, double[][] b) {
        int n = a.length, m = b[0].length, k = b.length;
        double[][] c = new double[n][m];
        for (int i = 0; i < n; i++) {
            for (int j = 0; j < m; j++) {
                double s = 0;
                for (int x = 0; x < k; x++) {
                    s += a[i][x] * b[x][j];
                }
                c[i][j] = s;
            }
        }
        return c;
    }

    static double[][] transpose(double[][] a) {
        double[][] t = new double[a[0].length][a.length];
        for (int i = 0; i < a.length; i++) {
            for (int j = 0; j < a[0].length; j++) {
                t[j][i] = a[i][j];
            }
        }
        return t;
    }

    static double det(double[][] m) {
        int n = m.length;
        double[][] a = new double[n][];
        for (int i = 0; i < n; i++) {
            a[i] = m[i].clone();
        }
        double d = 1;
        for (int c = 0; c < n; c++) {
            int pivot = c;
            for (int r = c + 1; r < n; r++) {
                if (Math.abs(a[r][c]) > Math.abs(a[pivot][c])) {
                    pivot = r;
                }
            }
            if (a[pivot][c] == 0) {
                return 0;
            }
            if (pivot != c) {
                double[] t = a[pivot];
                a[pivot] = a[c];
                a[c] = t;
                d = -d;
            }
            d *= a[c][c];
            for (int r = c + 1; r < n; r++) {
                double f = a[r][c] / a[c][c];
                for (int k = c; k < n; k++) {
                    a[r][k] -= f * a[c][k];
                }
            }
        }
        return d;
    }

    static int[][] rotate(int[][] g) {
        int n = g.length, m = g[0].length;
        int[][] r = new int[m][n];
        for (int i = 0; i < n; i++) {
            for (int j = 0; j < m; j++) {
                r[j][n - 1 - i] = g[i][j];
            }
        }
        return r;
    }

    static int[][] life(int[][] g) {
        int n = g.length, m = g[0].length;
        int[][] next = new int[n][m];
        for (int i = 0; i < n; i++) {
            for (int j = 0; j < m; j++) {
                int alive = 0;
                for (int di = -1; di <= 1; di++) {
                    for (int dj = -1; dj <= 1; dj++) {
                        if ((di != 0 || dj != 0) && i + di >= 0 && i + di < n && j + dj >= 0 && j + dj < m) {
                            alive += g[i + di][j + dj];
                        }
                    }
                }
                next[i][j] = alive == 3 || (alive == 2 && g[i][j] == 1) ? 1 : 0;
            }
        }
        return next;
    }

    public static void main(String[] args) {
        double[][] a = {{2, 1, 0}, {1, 3, 1}, {0, 1, 4}};
        double[][] b = {{1, 2}, {3, 4}, {5, 6}};
        System.out.println(Arrays.deepToString(mul(a, identity(3))) + " " + Arrays.deepToString(mul(a, b)) + " " + Arrays.deepToString(transpose(b)) + " " + det(a) + " " + det(new double[][] {{1, 2}, {2, 4}}) + " " + det(new double[][] {{0, 1}, {1, 0}}) + " " + det(mul(a, a)) + " " + Arrays.deepToString(mul(new double[][] {{0.1, 0.2}}, new double[][] {{3}, {0.3}})));
        int[][] grid = {{1, 2, 3}, {4, 5, 6}};
        int[][] glider = new int[6][6];
        glider[0][1] = glider[1][2] = glider[2][0] = glider[2][1] = glider[2][2] = 1;
        int[][] g = glider;
        for (int i = 0; i < 4; i++) {
            g = life(g);
        }
        int alive = 0;
        StringBuilder rows = new StringBuilder();
        for (int[] row : g) {
            for (int v : row) {
                alive += v;
                rows.append(v == 1 ? '#' : '.');
            }
            rows.append('/');
        }
        long trace = 0;
        int[][] big = new int[50][50];
        for (int i = 0; i < 50; i++) {
            for (int j = 0; j < 50; j++) {
                big[i][j] = (i * 31 + j * 17) % 13 - 6;
            }
        }
        for (int i = 0; i < 50; i++) {
            trace += big[i][i] * big[49 - i][i];
        }
        System.out.println(Arrays.deepToString(rotate(grid)) + " " + Arrays.deepToString(rotate(rotate(rotate(rotate(grid))))) + " " + alive + " " + rows + " " + trace + " " + glider[2][2] + g.length + g[0].length);
    }
}
