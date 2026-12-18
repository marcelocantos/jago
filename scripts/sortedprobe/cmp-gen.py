#!/usr/bin/env python3
"""Write the probe file for C.java / TestCompareProbe: every site against
every pair of element tokens (a user-defined Comparable only against its
own kind)."""
toks = "n s1 s2 i1 i2 l1 l2 d1 d2 dN f1 f2 h1 h2 b1 b2 c1 c2 z1 z2 o L e1 e2 g1 g2 m1 m2 u1 u2".split()
sites = "sort2 sort3a sort3b sort3c sort3d csort rsort zsort bsearch bsearchL max min tree natord revord ckey cval".split()
for s in sites:
    for x in toks:
        for y in toks:
            if (x[0] == 'u') != (y[0] == 'u') and 'n' not in (x, y):
                continue
            print(s, x, y)
