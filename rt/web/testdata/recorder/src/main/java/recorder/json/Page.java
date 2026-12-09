// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

import java.util.List;

public class Page<T> {
    private List<T> content;
    private int total;
    private T first;

    public List<T> getContent() { return content; }
    public void setContent(List<T> content) { this.content = content; }
    public int getTotal() { return total; }
    public void setTotal(int total) { this.total = total; }
    public T getFirst() { return first; }
    public void setFirst(T first) { this.first = first; }
}
