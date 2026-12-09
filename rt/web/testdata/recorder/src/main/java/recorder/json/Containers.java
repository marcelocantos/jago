// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

import java.util.Collection;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedList;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.TreeMap;
import recorder.web.Address;
import recorder.web.Color;

public class Containers {
    private List<String> strings;
    private List<Integer> ints;
    private Set<String> stringSet;
    private HashSet<Integer> hashSet;
    private LinkedList<Long> linked;
    private Collection<Double> doubles;
    private Map<String, Integer> counts;
    private Map<String, Object> anything;
    private HashMap<String, String> hashMap;
    private TreeMap<String, Boolean> treeMap;
    private Map<Integer, String> byInt;
    private Map<Color, Integer> byColor;
    private String[] stringArray;
    private int[] intArray;
    private byte[] bytes;
    private char[] chars;
    private List<Address> addresses;
    private Map<String, Address> addressBook;
    private List<List<Integer>> matrix;
    private Optional<String> maybe;
    private Object any;
    private List<Object> anys;
    private Address[] addressArray;

    public List<String> getStrings() { return strings; }
    public void setStrings(List<String> strings) { this.strings = strings; }
    public List<Integer> getInts() { return ints; }
    public void setInts(List<Integer> ints) { this.ints = ints; }
    public Set<String> getStringSet() { return stringSet; }
    public void setStringSet(Set<String> stringSet) { this.stringSet = stringSet; }
    public HashSet<Integer> getHashSet() { return hashSet; }
    public void setHashSet(HashSet<Integer> hashSet) { this.hashSet = hashSet; }
    public LinkedList<Long> getLinked() { return linked; }
    public void setLinked(LinkedList<Long> linked) { this.linked = linked; }
    public Collection<Double> getDoubles() { return doubles; }
    public void setDoubles(Collection<Double> doubles) { this.doubles = doubles; }
    public Map<String, Integer> getCounts() { return counts; }
    public void setCounts(Map<String, Integer> counts) { this.counts = counts; }
    public Map<String, Object> getAnything() { return anything; }
    public void setAnything(Map<String, Object> anything) { this.anything = anything; }
    public HashMap<String, String> getHashMap() { return hashMap; }
    public void setHashMap(HashMap<String, String> hashMap) { this.hashMap = hashMap; }
    public TreeMap<String, Boolean> getTreeMap() { return treeMap; }
    public void setTreeMap(TreeMap<String, Boolean> treeMap) { this.treeMap = treeMap; }
    public Map<Integer, String> getByInt() { return byInt; }
    public void setByInt(Map<Integer, String> byInt) { this.byInt = byInt; }
    public Map<Color, Integer> getByColor() { return byColor; }
    public void setByColor(Map<Color, Integer> byColor) { this.byColor = byColor; }
    public String[] getStringArray() { return stringArray; }
    public void setStringArray(String[] stringArray) { this.stringArray = stringArray; }
    public int[] getIntArray() { return intArray; }
    public void setIntArray(int[] intArray) { this.intArray = intArray; }
    public byte[] getBytes() { return bytes; }
    public void setBytes(byte[] bytes) { this.bytes = bytes; }
    public char[] getChars() { return chars; }
    public void setChars(char[] chars) { this.chars = chars; }
    public List<Address> getAddresses() { return addresses; }
    public void setAddresses(List<Address> addresses) { this.addresses = addresses; }
    public Map<String, Address> getAddressBook() { return addressBook; }
    public void setAddressBook(Map<String, Address> addressBook) { this.addressBook = addressBook; }
    public List<List<Integer>> getMatrix() { return matrix; }
    public void setMatrix(List<List<Integer>> matrix) { this.matrix = matrix; }
    public Optional<String> getMaybe() { return maybe; }
    public void setMaybe(Optional<String> maybe) { this.maybe = maybe; }
    public Object getAny() { return any; }
    public void setAny(Object any) { this.any = any; }
    public List<Object> getAnys() { return anys; }
    public void setAnys(List<Object> anys) { this.anys = anys; }
    public Address[] getAddressArray() { return addressArray; }
    public void setAddressArray(Address[] addressArray) { this.addressArray = addressArray; }
}
