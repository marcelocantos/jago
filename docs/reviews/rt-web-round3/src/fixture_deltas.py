"""Classify two JVM recordings without masking exception messages or dropping fields."""
import base64
import copy
import gzip
import json
import re
from provenance import W,R,F,enumerate_files,differences
from pathlib import Path

def clocks(text):
    text=re.sub(r'\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}(?=Z|\+00:00)', '<clock>', text)
    text=re.sub(r"(<div id='created'>)[^<]+",r'\1<clock>',text)
    text=re.sub(r"Expires=[A-Za-z]{3}, \d{2} [A-Za-z]{3} \d{4} \d\d:\d\d:\d\d GMT","Expires=<clock>",text)
    return re.sub(r'=[A-F0-9]{32}(?=;|$)', '=<session>',text)

def mask(value):
    if isinstance(value,str):
        return clocks(value)
    if isinstance(value,list):
        return [mask(x) for x in value]
    if isinstance(value,dict):
        return {k:mask(v) for k,v in value.items()}
    return value

def proxy_summary():
    records=[]
    for root in [W,W/"secondary"]:
        for file in sorted((root/"web/testdata/proxy/fixtures").glob("*/proxy.json")):
            original=F/"rt/web/testdata/proxy/fixtures"/file.parent.name/"proxy.json"
            old={c["name"]:c for c in json.loads(original.read_bytes())["cases"]}
            def normalize(c):
                c=copy.deepcopy(c)
                for side in ("direct","proxied"):
                    data=base64.b64decode(c[side]["answer"])
                    data=re.sub(rb'(?i)\r\nDate: [^\r]*\r\n',b'\r\nDate: <clock>\r\n',data)
                    c[side]["answer"]=clocks(data.decode("latin1"))
                return c
            for c in json.loads(file.read_bytes())["cases"]:
                oc=old[c["name"]]
                records.append({"line":file.parent.name,"case":c["name"],"literalEqual":oc==c,
                                "afterClockMask":oc==c or normalize(oc)==normalize(c),"directEqualsProxied":c["same"],
                                "changedPaths":list(differences(normalize(c),normalize(oc)))})
    return records

if __name__=="__main__":
    delta=[]
    for group,rel,src,dest in enumerate_files():
        a,b=json.loads(src.read_bytes()),json.loads(dest.read_bytes())
        if "exchanges" not in a:
            continue
        rows=[]
        for x,y in zip(a["exchanges"],b["exchanges"],strict=True):
            if mask(x)!=mask(y):
                rows.append({"id":x["request"]["id"],"fields":list(differences(mask(x),mask(y)))})
        if rows:
            delta.append({"group":group,"file":str(rel),"cases":rows})
    (R/"results/after-clock-mask.json").write_text(json.dumps(delta,indent=1)+"\n")
    (R/"results/proxy-provenance.json").write_text(json.dumps(proxy_summary(),indent=1)+"\n")
