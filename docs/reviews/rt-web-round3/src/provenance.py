"""Inventory literal file / row equality first; report every changed path."""
from collections import Counter
from hashlib import sha256
import json
import os
from pathlib import Path
import re

W,R,F=[Path(os.environ[k]) for k in ("W","R","F")]

def differences(a,b,path=""):
    if type(a)!=type(b):
        yield path
    elif isinstance(a,dict):
        for key in sorted(a.keys()|b.keys()):
            p=path+"/"+key
            if key not in a or key not in b:
                yield p
            else:
                yield from differences(a[key],b[key],p)
    elif isinstance(a,list):
        if len(a)!=len(b):
            yield path+"/length"
        for i,(x,y) in enumerate(zip(a,b)):
            yield from differences(x,y,path+f"/{i}")
    elif a!=b:
        yield path

def enumerate_files():
    for label,local,ref in [
            ("maker-http",W/"web/testdata/fixtures",F/"rt/web/testdata/fixtures"),
            ("maker-json",W/"json/testdata/fixtures",F/"rt/json/testdata/fixtures"),
            ("additional",W/"secondary/web/testdata/fixtures",F/"rt/web/testdata/fixtures"),
            ("validation",W/"validation/web/testdata/fixtures",F/"rt/web/testdata/fixtures"),
            ("round2-stock",W/"r2stock/web/testdata/fixtures",F/"rt/web/testdata/fixtures"),
            ("round2-stock-json",W/"r2stock/json/testdata/fixtures",F/"rt/json/testdata/fixtures"),
            ("round1-http",W/"r1/fixtures",F/"docs/reviews/rt-web/fixtures"),
            ("round1-json",W/"r1/jsonfix",F/"docs/reviews/rt-web/jsonfix")]:
        for f in sorted(local.glob("*/*/*.json")):
            rel=f.relative_to(local)
            if rel.parts[1]=="fresh" or f.parent.is_symlink() or (label=="maker-http" and rel.parts[1]=="graphs"):
                continue
            yield label,rel,f,ref/rel

def inventory():
    rows=[]
    for label,rel,src,dest in enumerate_files():
        data=src.read_bytes()
        old=dest.read_bytes()
        a,b=json.loads(data),json.loads(old)
        ps=list(differences(a,b))
        row={"group":label,"file":str(rel),"freshSHA256":sha256(data).hexdigest(),
             "frozenSHA256":sha256(old).hexdigest(),"byteEqual":data==old,
             "semanticEqual":not ps,"changedLeaves":len(ps),"firstPaths":ps[:6]}
        for k in ["exchanges","graphs","cases"]:
            if k in a:
                row["rows"]=len(a[k])
                row["differentRowIDs"]=[x.get("id",x.get("request",{}).get("id"))
                    for x,y in zip(a[k],b[k],strict=True) if x!=y]
        rows.append(row)
    return rows

if __name__=="__main__":
    rows=inventory()
    (R/"results/provenance.json").write_text(json.dumps(rows,indent=1)+"\n")
    for group in sorted({r["group"] for r in rows}):
        sel=[r for r in rows if r["group"]==group]
        print(group,len(sel),sum(r["byteEqual"] for r in sel),sum(r["semanticEqual"] for r in sel),sum(r.get("rows",0) for r in sel),sum(len(r.get("differentRowIDs",[])) for r in sel))
