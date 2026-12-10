#!/usr/bin/env python3
"""Write the review's request lists, witness list and JSON cases.

The lists are what the record driver sends to real Spring. Nothing here
is a recorded response.
"""
import os

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
REQ = os.path.join(ROOT, "requests")
CASES = os.path.join(ROOT, "cases")

ALL = "default,errors,problem,onparam,ctx,compress,latin,jackson-zone"
ERR = "default,errors,problem,onparam"
VAL = "default,errors,problem"
BODY = "default,errors,problem"


def block(method, path, headers=None, body=None, quoted=None):
    lines = [f"{method} {path}"]
    for h in headers or []:
        lines.append(f"{h[0]}: {h[1]}")
    if quoted is not None:
        lines.append(">> " + quoted)
    elif body is not None:
        for line in body.split("\n"):
            lines.append("> " + line)
    return "\n".join(lines)


def dump(name, profiles, blocks):
    text = f"# Review requests. Recorded from real Spring; not a fixture.\n@@ profiles={profiles}\n\n"
    text += "\n\n".join(blocks) + "\n"
    path = os.path.join(REQ, name)
    with open(path, "w", encoding="utf-8") as f:
        f.write(text)
    n = len(blocks)
    print(f"{name}: {n} requests x profiles {profiles}")
    return n


def main():
    os.makedirs(REQ, exist_ok=True)
    os.makedirs(CASES, exist_ok=True)
    n = 0
    n += routing()
    n += bind()
    n += bodies()
    n += validation()
    n += errors()
    n += responses()
    n += extras()
    witness()
    cases()
    print(f"unique requests: {n}")


def routing():
    b = []
    g = lambda p: block("GET", p)

    for p in [
        "/rv/route/lit", "/rv/route/lit/", "/rv/route/lit//",
        "/rv/route/Case", "/rv/route/case", "/rv/route/CASE",
        "/rv/route/item/special", "/rv/route/item/special/",
        "/rv/route/item/other", "/rv/route/item/123",
        "/rv/route/item/special/parts/x",
        "/rv/route/item/abc/parts/z",
        "/rv/route/item/a%2Fb", "/rv/route/item/a%2fb",
        "/rv/route/item/.", "/rv/route/item/%2e", "/rv/route/item/%2E",
        "/rv/route/item/special;a=b", "/rv/route/item/special;a=b;c=d",
        "/rv/route/re/42", "/rv/route/re/ab", "/rv/route/re/12a", "/rv/route/re/A",
        "/rv/route/pair/x-y", "/rv/route/pair/x-y-z", "/rv/route/pair/only",
        "/rv/route/wild/exact", "/rv/route/wild/exact/leaf",
        "/rv/route/wild/qq/leaf", "/rv/route/wild/qq/twig",
        "/rv/route/wild/qq", "/rv/route/wild/a/b", "/rv/route/wild/a/b/c",
        "/rv/route/wild/", "/rv/route/wild",
        "/rv/route/files/a", "/rv/route/files/a/b", "/rv/route/files/a/b/c",
        "/rv/route/deep/end", "/rv/route/deep/a/end", "/rv/route/deep/a/b/end",
        "/rv/route/deep/a/b",
        "/rv/route/qm/abc", "/rv/route/qm/axc", "/rv/route/qm/ac",
        "/rv/route/qm/ab", "/rv/route/qm/abcd", "/rv/route/qm/abXYZ",
        "/rv/route/ext/a.b", "/rv/route/ext/a.b.c", "/rv/route/ext/abc",
        "/rv/route/file/a.json", "/rv/route/file/a.JSON", "/rv/route/file/a",
        "/rv/route/file/a.json.json", "/rv/route/file/a%2Ejson",
        "/rv/route/empty//x", "/rv/route/seg/a/b", "/rv/route/seg//x",
        "/rv/route/seg/a/", "/rv/route/n/12", "/rv/route/n/1",
        "/rv/route/n/123", "/rv/route/n/ab", "/rv/route/n/12/extra",
        "/rv/route/a1", "/rv/route/a2", "/rv/route/nope",
    ]:
        b.append(g(p))

    for method in ["GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "TRACE"]:
        b.append(block(method, "/rv/route/m"))
    b.append(block("HEAD", "/rv/route/headbody"))
    b.append(block("GET", "/rv/route/head"))
    b.append(block("HEAD", "/rv/route/head"))
    b.append(block("OPTIONS", "/rv/route/opt"))
    b.append(block("GET", "/rv/route/opt"))
    b.append(block("OPTIONS", "/rv/route/lit"))
    b.append(block("OPTIONS", "/rv/no-such"))

    for q in ["", "?mode=a", "?mode=b", "?mode=b&extra=1", "?mode=b&extra",
              "?extra=1", "?mode=c", "?mode=A", "?mode=a&mode=b", "?mode="]:
        b.append(g("/rv/route/params" + q))
    for q in ["", "?kind=y", "?kind=x", "?kind=x&kind=y"]:
        b.append(g("/rv/route/p2" + q))

    b.append(block("GET", "/rv/route/hdr", [("X-Api", "1")]))
    b.append(block("GET", "/rv/route/hdr", [("X-Api", "2")]))
    b.append(block("GET", "/rv/route/hdr", [("X-Api", "3")]))
    b.append(block("GET", "/rv/route/hdr"))
    b.append(block("GET", "/rv/route/hdr", [("X-Api", "1"), ("X-Api", "2")]))
    b.append(block("GET", "/rv/route/hdr2", [("X-Token", "t")]))
    b.append(block("GET", "/rv/route/hdr2", [("X-Token", "")]))
    b.append(block("GET", "/rv/route/hdr2"))
    b.append(block("GET", "/rv/route/hdr3"))
    b.append(block("GET", "/rv/route/hdr3", [("X-Block", "1")]))

    def post(path, ctype, body="x"):
        h = [("Content-Type", ctype)] if ctype else []
        return block("POST", path, h, body)

    for ctype in ["application/json", "text/plain", "application/xml",
                  "text/csv", "application/json;charset=UTF-8",
                  "text/plain;charset=UTF-8", "TEXT/PLAIN", None]:
        b.append(post("/rv/route/c", ctype))
        b.append(post("/rv/route/cstar", ctype))
        b.append(post("/rv/route/cnot", ctype))
    b.append(block("GET", "/rv/route/c"))
    b.append(block("POST", "/rv/route/c"))

    accepts = [
        None,
        "application/json",
        "text/plain",
        "application/xml",
        "*/*",
        "text/*",
        "application/*",
        "text/plain;q=0.9, application/json;q=0.1",
        "application/json;q=0.1, text/plain;q=0.9",
        "text/html, application/json;q=0.5, text/plain;q=0.8",
        "application/json;q=0",
        "text/plain;q=0, */*;q=0.1",
        "application/json;charset=UTF-8",
    ]
    for a in accepts:
        h = [("Accept", a)] if a else []
        b.append(block("GET", "/rv/route/p", h))
        b.append(block("GET", "/rv/route/neg", h))
        b.append(block("GET", "/rv/route/onlyjson", h))
    b.append(block("GET", "/rv/route/cs"))
    b.append(block("GET", "/rv/route/cs", [("Accept", "text/plain")]))
    b.append(block("GET", "/rv/route/both"))
    b.append(block("POST", "/rv/route/both"))
    b.append(block("PUT", "/rv/route/both"))
    b.append(g("/rv/route/ambiguous/x"))
    b.append(g("/rv/route/cors"))
    b.append(block("GET", "/rv/route/cors", [("Origin", "https://app.example")]))
    b.append(block("GET", "/rv/route/cors", [("Origin", "https://evil.example")]))
    b.append(block("OPTIONS", "/rv/route/cors", [
        ("Origin", "https://app.example"),
        ("Access-Control-Request-Method", "GET"),
    ]))
    b.append(block("OPTIONS", "/rv/route/cors", [
        ("Origin", "https://evil.example"),
        ("Access-Control-Request-Method", "GET"),
    ]))
    b.append(block("OPTIONS", "/rv/route/lit", [
        ("Origin", "https://app.example"),
        ("Access-Control-Request-Method", "GET"),
    ]))
    b.append(block("POST", "/rv/route/onlyjson", [
        ("Content-Type", "application/json"),
        ("Accept", "application/json"),
    ], "{}"))
    b.append(block("POST", "/rv/route/onlyjson", [
        ("Content-Type", "text/plain"),
        ("Accept", "application/json"),
    ], "x"))
    b.append(block("POST", "/rv/route/onlyjson", [
        ("Content-Type", "application/json"),
        ("Accept", "text/plain"),
    ], "{}"))
    return dump("routing.txt", "default", b)


def bind():
    b = []

    def g(path, headers=None):
        b.append(block("GET", path, headers))

    g("/rv/bind/path/str/hello")
    g("/rv/bind/path/str/%20")
    g("/rv/bind/path/str/caf%C3%A9")
    g("/rv/bind/path/int/7")
    g("/rv/bind/path/int/0")
    g("/rv/bind/path/int/-3")
    g("/rv/bind/path/int/2147483647")
    g("/rv/bind/path/int/2147483648")
    g("/rv/bind/path/int/abc")
    g("/rv/bind/path/int/1.5")
    g("/rv/bind/path/int/")
    g("/rv/bind/path/long/9223372036854775807")
    g("/rv/bind/path/long/9223372036854775808")
    g("/rv/bind/path/short/32767")
    g("/rv/bind/path/short/32768")
    g("/rv/bind/path/byte/127")
    g("/rv/bind/path/byte/128")
    g("/rv/bind/path/byte/-128")
    g("/rv/bind/path/float/0.1")
    g("/rv/bind/path/float/1e20")
    g("/rv/bind/path/float/abc")
    g("/rv/bind/path/double/0.1")
    g("/rv/bind/path/double/-0.0")
    g("/rv/bind/path/double/1e309")
    g("/rv/bind/path/bool/true")
    g("/rv/bind/path/bool/false")
    g("/rv/bind/path/bool/TRUE")
    g("/rv/bind/path/bool/on")
    g("/rv/bind/path/bool/yes")
    g("/rv/bind/path/bool/1")
    g("/rv/bind/path/bool/off")
    g("/rv/bind/path/bool/no")
    g("/rv/bind/path/bool/0")
    g("/rv/bind/path/bool/maybe")
    g("/rv/bind/path/integer/4")
    g("/rv/bind/path/char/A")
    g("/rv/bind/path/char/AB")
    g("/rv/bind/path/decimal/10.00")
    g("/rv/bind/path/decimal/1e2")
    g("/rv/bind/path/bigint/9223372036854775808")
    g("/rv/bind/path/uuid/123e4567-e89b-12d3-a456-426614174000")
    g("/rv/bind/path/uuid/not-a-uuid")
    g("/rv/bind/path/enum/GREEN")
    g("/rv/bind/path/enum/green")
    g("/rv/bind/path/enum/RED")
    g("/rv/bind/path/enum/NOPE")
    g("/rv/bind/path/date/2020-01-02")
    g("/rv/bind/path/date/2020-1-2")
    g("/rv/bind/path/date/02/01/2020")
    g("/rv/bind/path/date/not-a-date")
    g("/rv/bind/path/time/03:04:05")
    g("/rv/bind/path/time/03:04")
    g("/rv/bind/path/dt/2020-01-02T03:04:05")
    g("/rv/bind/path/dt/2020-01-02")
    g("/rv/bind/path/inst/2020-01-02T03:04:05Z")
    g("/rv/bind/path/inst/2020-01-02T03:04:05.123Z")
    g("/rv/bind/path/inst/2020-01-02T03:04:05")
    g("/rv/bind/path/pat/02/01/2020")
    g("/rv/bind/path/pat/2020-01-02")
    g("/rv/bind/path/style/2020-01-02")
    g("/rv/bind/path/odt/2020-01-02T03:04:05Z")
    g("/rv/bind/path/plain/2020-01-02")
    g("/rv/bind/path/named/abc")
    g("/rv/bind/path/opt")
    g("/rv/bind/path/opt/zz")

    def q(path, query):
        g(path + query)

    q("/rv/bind/param/req", "?v=hi")
    q("/rv/bind/param/req", "")
    q("/rv/bind/param/req", "?v=")
    q("/rv/bind/param/req", "?v=a&v=b")
    q("/rv/bind/param/opt", "?v=hi")
    q("/rv/bind/param/opt", "")
    q("/rv/bind/param/opt", "?v=")
    q("/rv/bind/param/def", "")
    q("/rv/bind/param/def", "?v=3")
    q("/rv/bind/param/def", "?v=")
    q("/rv/bind/param/def-str", "")
    q("/rv/bind/param/def-str", "?v=")
    q("/rv/bind/param/def-empty", "")
    q("/rv/bind/param/def-empty", "?v=")
    q("/rv/bind/param/def-empty", "?v=q")
    q("/rv/bind/param/named", "?item-id=k")
    q("/rv/bind/param/named", "?v=k")
    for val in ["7", "0", "-1", "abc", "", "1.2", "2147483648", "1", "1&v=2"]:
        if val == "1&v=2":
            q("/rv/bind/param/int", "?v=1&v=2")
            q("/rv/bind/param/int", "?v=abc&v=4")
        else:
            q("/rv/bind/param/int", "?v=" + val)
    q("/rv/bind/param/long", "?v=9223372036854775807")
    q("/rv/bind/param/long", "?v=9223372036854775808")
    q("/rv/bind/param/short", "?v=32768")
    q("/rv/bind/param/byte", "?v=128")
    q("/rv/bind/param/float", "?v=0.1")
    q("/rv/bind/param/float", "?v=abc")
    q("/rv/bind/param/double", "?v=-0.0")
    q("/rv/bind/param/double", "?v=NaN")
    for val in ["true", "false", "TRUE", "on", "yes", "1", "off", "no", "0", "maybe", ""]:
        q("/rv/bind/param/bool", "?v=" + val)
    q("/rv/bind/param/boolean", "?v=true")
    q("/rv/bind/param/boolean", "")
    q("/rv/bind/param/integer", "?v=4")
    q("/rv/bind/param/integer", "")
    q("/rv/bind/param/integer", "?v=")
    q("/rv/bind/param/prim-opt", "?v=3")
    q("/rv/bind/param/prim-opt", "")
    q("/rv/bind/param/decimal", "?v=10.00")
    q("/rv/bind/param/decimal", "?v=nope")
    q("/rv/bind/param/bigint", "?v=9223372036854775808")
    q("/rv/bind/param/uuid", "?v=123e4567-e89b-12d3-a456-426614174000")
    q("/rv/bind/param/uuid", "?v=nope")
    q("/rv/bind/param/enum", "?v=GREEN")
    q("/rv/bind/param/enum", "?v=green")
    q("/rv/bind/param/enum", "?v=NOPE")
    q("/rv/bind/param/enum", "")
    q("/rv/bind/param/enum-opt", "?v=BLUE")
    q("/rv/bind/param/enum-opt", "")
    q("/rv/bind/param/date", "?v=2020-01-02")
    q("/rv/bind/param/date", "?v=02/01/2020")
    q("/rv/bind/param/time", "?v=03:04:05")
    q("/rv/bind/param/dt", "?v=2020-01-02T03:04:05")
    q("/rv/bind/param/pat", "?v=2020.01.02")
    q("/rv/bind/param/pat", "?v=2020-01-02")
    q("/rv/bind/param/list", "?v=a,b,c")
    q("/rv/bind/param/list", "?v=a&v=b")
    q("/rv/bind/param/list", "?v=")
    q("/rv/bind/param/list", "")
    q("/rv/bind/param/ints", "?v=1,2,x")
    q("/rv/bind/param/ints", "?v=1&v=2")
    q("/rv/bind/param/optional", "?v=z")
    q("/rv/bind/param/optional", "")
    q("/rv/bind/param/opt-int", "?v=3")
    q("/rv/bind/param/opt-int", "")
    q("/rv/bind/param/opt-int", "?v=x")
    q("/rv/bind/param/map", "?a=1&b=2")
    q("/rv/bind/param/map", "")
    q("/rv/bind/param/two", "?a=hi&b=3")
    q("/rv/bind/param/two", "?a=hi")
    q("/rv/bind/param/two", "?b=3")
    b.append(block("POST", "/rv/bind/form", [
        ("Content-Type", "application/x-www-form-urlencoded"),
    ], "a=hi&b=3"))
    b.append(block("POST", "/rv/bind/form", [
        ("Content-Type", "application/x-www-form-urlencoded"),
    ], "a=hi"))
    b.append(block("POST", "/rv/bind/form", [
        ("Content-Type", "text/plain"),
    ], "a=hi&b=3"))

    g("/rv/bind/hdr", [("X-N", "v")])
    g("/rv/bind/hdr")
    g("/rv/bind/hdr", [("X-N", "")])
    g("/rv/bind/hdr", [("X-N", "a"), ("X-N", "b")])
    g("/rv/bind/hdr-opt")
    g("/rv/bind/hdr-opt", [("X-N", "v")])
    g("/rv/bind/hdr-def")
    g("/rv/bind/hdr-def", [("X-N", "v")])
    g("/rv/bind/hdr-int", [("X-N", "4")])
    g("/rv/bind/hdr-int", [("X-N", "x")])
    g("/rv/bind/hdr-int")
    g("/rv/bind/hdr-list", [("X-N", "a,b")])
    g("/rv/bind/hdr-list", [("X-N", "a"), ("X-N", "b")])
    g("/rv/bind/hdr-name", [("Accept", "text/plain")])
    g("/rv/bind/hdr-name")
    g("/rv/bind/ck", [("Cookie", "sid=abc")])
    g("/rv/bind/ck")
    g("/rv/bind/ck", [("Cookie", "sid=")])
    g("/rv/bind/ck", [("Cookie", "other=abc")])
    g("/rv/bind/ck-opt")
    g("/rv/bind/ck-opt", [("Cookie", "sid=abc")])
    g("/rv/bind/ck-def")
    g("/rv/bind/ck-def", [("Cookie", "sid=abc")])
    return dump("bind.txt", "default,errors,problem", b)


GOOD = '{"name":"Ada","code":"AB","qty":1,"email":"a@b.co","region":"US","score":1,"extra":0,"amount":1.5,"token":"AB-123","child":{"city":"X"}}'


def bodies():
    b = []
    json_h = [("Content-Type", "application/json")]

    def post(path, body, headers=None, quoted=None):
        b.append(block("POST", path, headers if headers is not None else json_h, body, quoted))

    post("/rv/body/form", GOOD)
    post("/rv/body/form", "{}")
    post("/rv/body/form", "")
    post("/rv/body/form", None)  # no body, content-type still set if we pass headers... 
    # empty explicit
    b.append(block("POST", "/rv/body/form"))  # no content type, no body
    b.append(block("POST", "/rv/body/form", [("Content-Type", "text/plain")], "hello"))
    b.append(block("POST", "/rv/body/form", [("Content-Type", "application/json;charset=UTF-8")], GOOD))
    b.append(block("POST", "/rv/body/form", [("Content-Type", "application/json;charset=utf-8")], GOOD))
    b.append(block("POST", "/rv/body/form", [("Content-Type", "application/json; charset=UTF-8")], GOOD))
    b.append(block("POST", "/rv/body/str", json_h, '"hello"'))
    b.append(block("POST", "/rv/body/str", json_h, "hello"))  # not json
    b.append(block("POST", "/rv/body/str", [("Content-Type", "text/plain")], "hello"))
    b.append(block("POST", "/rv/body/str", [("Content-Type", "text/plain;charset=ISO-8859-1")], None, '"caf\\xe9"'))
    b.append(block("POST", "/rv/body/str", json_h, None, '"\\ufeff\\"hello\\""'))
    b.append(block("POST", "/rv/body/form", json_h, None, '"\\ufeff{}"'))
    # malformed at different positions
    for body in [
        "{",
        '{"name":',
        '{"name":"Ada"',
        '{"name":"Ada",}',
        '{"name":"Ada"} trailing',
        "{'name':'Ada'}",
        '{"name":"Ada", "name":"Bea"}',
        "// comment\n{}",
        "/* c */ {}",
        "[1,2]",
        "null",
        "1",
        '"str"',
        "true",
        "",
        '{"name":"Ada","qty":"1"}',
        '{"name":"Ada","qty":1.5}',
        '{"name":"Ada","qty":null}',
        '{"name":"Ada","qty":2147483648}',
        '{"name":"Ada","unknown":true}',
        '{"child":"x"}',
        '{"child":[]}',
        '{"score":"1"}',
        '{"amount":"1.50"}',
        '{"token":null}',
    ]:
        post("/rv/body/form", body)
    post("/rv/body/opt", GOOD)
    post("/rv/body/opt", "null")
    b.append(block("POST", "/rv/body/opt"))
    post("/rv/body/loose", "null")
    b.append(block("POST", "/rv/body/loose"))
    post("/rv/body/loose", GOOD)
    post("/rv/body/int", "7")
    post("/rv/body/int", "null")
    post("/rv/body/int", '"7"')
    post("/rv/body/int", "1.5")
    post("/rv/body/int", "2147483648")
    post("/rv/body/cycle", '{"name":"a","self":{"name":"b","self":null}}')
    # deep nesting
    deep = "{" * 40 + "}" * 40
    post("/rv/body/form", deep)
    deeper = "{" * 1100 + "}" * 1100
    post("/rv/body/form", deeper)
    # long string ~8KiB
    post("/rv/body/str", '"' + ("x" * 8000) + '"')
    return dump("body.txt", BODY, b)


def validation():
    b = []
    h = [("Content-Type", "application/json")]

    def post(path, body):
        b.append(block("POST", path, h, body))

    variants = [
        GOOD,
        "{}",
        '{"name":null}',
        '{"name":""}',
        '{"name":"  "}',
        '{"name":"Ada","code":"A"}',
        '{"name":"Ada","code":"ABCD"}',
        '{"name":"Ada","code":"ABCDE"}',
        '{"name":"Ada","code":null}',
        '{"name":"Ada","qty":0}',
        '{"name":"Ada","qty":1}',
        '{"name":"Ada","qty":10}',
        '{"name":"Ada","qty":11}',
        '{"name":"Ada","email":"not-an-email"}',
        '{"name":"Ada","email":""}',
        '{"name":"Ada","email":null}',
        '{"name":"Ada","email":"a@b.co"}',
        '{"name":"Ada","region":"US"}',
        '{"name":"Ada","region":"us"}',
        '{"name":"Ada","region":"U"}',
        '{"name":"Ada","region":"USA"}',
        '{"name":"Ada","region":null}',
        '{"name":"Ada","score":0}',
        '{"name":"Ada","score":1}',
        '{"name":"Ada","score":-1}',
        '{"name":"Ada","score":null}',
        '{"name":"Ada","extra":-1}',
        '{"name":"Ada","extra":0}',
        '{"name":"Ada","amount":10.0}',
        '{"name":"Ada","amount":100}',
        '{"name":"Ada","amount":1.55}',
        '{"name":"Ada","amount":null}',
        '{"name":"Ada","token":null}',
        '{"name":"Ada","token":""}',
        '{"name":"Ada","token":"BAD"}',
        '{"name":"Ada","token":"AB-123"}',
        '{"name":"Ada","token":"bad"}',
        '{"name":"Ada","child":null}',
        '{"name":"Ada","child":{"city":""}}',
        '{"name":"Ada","child":{"city":"  "}}',
        '{"name":"Ada","child":{"city":"X"}}',
        '{"name":null,"code":"A","qty":0,"email":"nope","region":"usa","score":0,"extra":-1,"amount":100.55,"token":"BAD","child":{"city":""}}',
    ]
    for body in variants:
        post("/rv/val/form", body)
        post("/rv/val/checked", body)
    post("/rv/val/raw", "{}")
    post("/rv/val/raw", '{"name":null,"qty":99}')
    post("/rv/val/pair", '{"a":1,"b":1}')
    post("/rv/val/pair", '{"a":1,"b":2}')
    post("/rv/group", "{}")
    post("/rv/group", '{"name":null}')
    post("/rv/group", '{"name":"x"}')
    post("/rv/broad/form", "{}")
    post("/rv/broad/form", GOOD)
    # method validation
    b.append(block("GET", "/rv/mv/1?q=ok", [("X-N", "0")]))
    b.append(block("GET", "/rv/mv/0?q=ok", [("X-N", "0")]))
    b.append(block("GET", "/rv/mv/10?q=ok", [("X-N", "0")]))
    b.append(block("GET", "/rv/mv/11?q=ok", [("X-N", "0")]))
    b.append(block("GET", "/rv/mv/1?q=", [("X-N", "0")]))
    b.append(block("GET", "/rv/mv/1", [("X-N", "0")]))
    b.append(block("GET", "/rv/mv/1?q=ok", [("X-N", "-1")]))
    b.append(block("GET", "/rv/mv/1?q=ok"))
    b.append(block("GET", "/rv/mv/1?q=%20", [("X-N", "0")]))
    b.append(block("GET", "/rv/model?name=Ada"))
    b.append(block("GET", "/rv/model"))
    return dump("validation.txt", VAL, b)


def errors():
    b = []
    paths = [
        "/runtime", "/runtime-empty", "/state", "/npe", "/checked",
        "/child", "/base", "/wrapped", "/deep", "/status", "/gone",
        "/rse", "/rse-plain", "/rse-unauth", "/problem-throw", "/pkg",
        "/boom", "/type", "/void-accepted",
    ]
    for p in paths:
        b.append(block("GET", "/rv/err" + p))
        b.append(block("GET", "/rv/err" + p + "?message"))
        b.append(block("GET", "/rv/err" + p + "?message=false"))
    b.append(block("GET", "/rv/marked/ann"))
    b.append(block("GET", "/rv/marked/type"))
    b.append(block("GET", "/rv/other/pkg"))
    b.append(block("GET", "/rv/broad/state"))
    b.append(block("GET", "/rv/broad/runtime"))
    b.append(block("GET", "/no-such-review"))
    b.append(block("GET", "/rv/err/runtime", [("Accept", "application/json")]))
    b.append(block("GET", "/rv/err/runtime", [("Accept", "text/html")]))
    b.append(block("GET", "/rv/err/runtime", [("Accept", "application/problem+json")]))
    b.append(block("POST", "/rv/val/form", [("Content-Type", "application/json"), ("Accept", "application/json")], "{}"))
    return dump("errors.txt", ERR, b)


def responses():
    b = []
    paths = [
        "/string", "/string-unicode", "/string-null", "/string-empty",
        "/void", "/void-204", "/void-reason", "/int", "/integer-null",
        "/bool", "/double", "/enum", "/optional-empty", "/optional-present",
        "/bytes", "/list", "/list-empty", "/map", "/nums", "/ordered",
        "/problem", "/entity/ok", "/entity/nocontent", "/entity/notfound",
        "/entity/status", "/entity/auth", "/entity/redirect", "/entity/etag",
        "/entity/families", "/produces-charset",
    ]
    accepts = [
        None, "application/json", "text/plain", "application/xml", "*/*",
        "text/plain;q=0.1, application/json;q=0.9",
        "application/json;q=0.1, text/plain;q=0.9",
        "text/html",
        "application/problem+json",
    ]
    for p in paths:
        for a in accepts:
            h = [("Accept", a)] if a else []
            method = "POST" if p == "/entity/created" else "GET"
            if p != "/entity/created" and a not in (None, "application/json", "text/plain", "*/*"):
                # keep the matrix smaller except for the string and json-ish ones
                if p not in ("/string", "/int", "/bytes", "/nums", "/problem", "/entity/ok", "/list"):
                    continue
            b.append(block(method, "/rv/resp" + p, h))
    b.append(block("POST", "/rv/resp/entity/created"))
    b.append(block("HEAD", "/rv/resp/string"))
    b.append(block("GET", "/rv/resp/entity/etag", [("If-None-Match", '"v1"')]))
    b.append(block("GET", "/rv/resp/entity/etag", [("If-None-Match", "v1")]))
    b.append(block("GET", "/rv/resp/entity/etag", [("If-None-Match", '"other"')]))
    b.append(block("GET", "/rv/json/cycle"))
    return dump("response.txt", "default,jackson-zone", b)


def extras():
    b = []
    # context path is a prefix the client sends; this file is recorded only under ctx
    for p in ["/rv/route/lit", "/rv/route/item/special", "/rv/bind/param/req?v=hi",
              "/rv/resp/string", "/rv/err/runtime", "/no-such-review"]:
        b.append(block("GET", "/rvapp" + p))
    b.append(block("GET", "/rv/route/lit"))  # missing the context path
    n = dump("ctx.txt", "ctx", b)
    # compression and charset: a handful, plus a 404 page large enough to compress
    c = []
    c.append(block("GET", "/rv/resp/string"))
    c.append(block("GET", "/rv/resp/string-unicode"))
    c.append(block("GET", "/rv/route/cs"))
    c.append(block("GET", "/no-such-review"))
    c.append(block("GET", "/rv/resp/nums"))
    c.append(block("GET", "/rv/resp/string", [("Accept-Encoding", "gzip")]))
    c.append(block("GET", "/no-such-review", [("Accept-Encoding", "gzip")]))
    n += dump("wire.txt", "compress,latin", c)
    return n


def witness():
    lines = [
        "# Types the review's Go side asks the witness to describe.",
        "json review.dto.Form",
        "json review.dto.Child",
        "json review.dto.Item",
        "json review.dto.Pair",
        "json review.dto.Color",
        "json review.json.Nums",
        "json review.json.Ordered",
        "json review.json.Node",
        "json review.json.When",
        "json review.json.PointRec",
        "json review.json.Poly",
        "json review.json.Bag",
        "json review.json.Poly$Circle",
        "json review.json.Poly$Square",
        "json java.util.List<java.lang.String>",
        "json java.util.Map<java.lang.String,java.lang.String>",
        "json java.util.Optional<java.lang.String>",
        "json java.util.Optional<review.dto.Form>",
        "json java.lang.Integer",
        "json java.lang.String",
        "json int",
        "json boolean",
        "json double",
        "json float",
        "json byte[]",
        "validate review.dto.Form",
        "validate review.dto.Child",
        "validate review.dto.Item",
        "validate review.dto.Pair",
    ]
    with open(os.path.join(ROOT, "witness.txt"), "w", encoding="utf-8") as f:
        f.write("\n".join(lines) + "\n")


def cases():
    rows = []

    def add(typ, samples):
        rows.append((typ, samples))

    add("review.json.Nums", [
        '{"f":0.1,"d":-0.0,"dec":"10.00","big":"9223372036854775808","ch":"\\u0001","raw":"AP8g"}',
        '{"f":0.0,"d":0.0,"dec":"0","big":"0","ch":"A","raw":""}',
        '{"f":1e20,"d":1e308,"dec":"1E+2","big":"-1","ch":"\\uD83D\\uDE00","raw":null}',
        '{"f":"0.1","d":"1","dec":10.00,"big":1,"ch":65,"raw":"AP8g"}',
        '{"f":null,"d":null,"dec":null,"big":null,"ch":null,"raw":null}',
        '{"f":NaN,"d":Infinity,"dec":"x","big":"x","ch":"AB","raw":"???"}',
        '{"extra":1}',
    ])
    add("review.json.Ordered", [
        '{"zeta":"z","alpha":"a","renamed":"o","k":"v"}',
        '{"alpha":"a","zeta":"z","renamed":"o","secret":"no"}',
        '{}',
        '{"renamed":null,"alpha":null}',
    ])
    add("review.json.Node", [
        '{"name":"a","self":null}',
        '{"name":"a","self":{"name":"b","self":null}}',
        '{"name":null}',
    ])
    add("review.json.When", [
        '{"day":"2020-01-02","moment":"2020-01-02T03:04:05","stamped":"02/01/2020","legacy":"2020-01-02"}',
        '{"day":[2020,1,2],"moment":1577934245.0,"stamped":"2020-01-02","legacy":1577923200000}',
        '{"day":"not-a-date","moment":"nope","stamped":"2020-01-02","legacy":"nope"}',
        '{"day":null,"moment":null,"stamped":null,"legacy":null}',
    ])
    add("review.json.PointRec", [
        '{"x":1,"y":2,"label":"p"}',
        '{"x":1,"y":2}',
        '[1,2,"p"]',
        '{"x":"1","y":null,"label":null}',
    ])
    add("review.json.Poly", [
        '{"kind":"circle","label":"c","radius":1.5}',
        '{"kind":"square","label":"s","side":2}',
        '{"label":"x"}',
    ])
    add("review.json.Bag", [
        '{"name":"n","extra":1}',
        '{"name":"n"}',
    ])
    add("review.dto.Color", ['"GREEN"', '"green"', '"NOPE"', '0', 'null', '1'])
    add("int", ["0", "1", "-1", "2147483647", "2147483648", '"7"', "1.5", "null", "true"])
    add("float", ["0.1", "0.0", "-0.0", "1e20", "1e39", '"0.5"', "null", "NaN", "Infinity"])
    add("double", ["0.1", "-0.0", "1e308", "1e309", '"1"', "null"])
    add("boolean", ["true", "false", '"true"', '"yes"', "1", "null", "0"])
    add("java.lang.String", ['"hi"', '"caf\\u00e9"', '"\\u0001"', '"\\uD83D\\uDE00"', "null", "1", "true"])
    # scalar containers and parser edge cases as a string field's document, read as String and as int
    add("java.lang.Integer", ["1", "null", '"2"', "1.0", "2147483648"])
    text = ["# JSON cases recorded through the review app's converter.\n@@ profiles=default,jackson-zone\n"]
    for typ, samples in rows:
        text.append("= " + typ)
        text.extend(samples)
        text.append("")
    # parser edges as review.dto.Form
    text.append("= review.dto.Form")
    edges = [
        GOOD,
        "{}",
        '{"name":"Ada",}',
        '{"name":"Ada"} extra',
        "{'name':'Ada'}",
        '{"a":1, "a":2}',
        "// c\n{}",
        "/*c*/{}",
        "",
        "null",
        "[",
        '"unterminated',
        '{"name":"Ada","qty":1}   ',
    ]
    text.extend(edges)
    with open(os.path.join(CASES, "review.json.txt"), "w", encoding="utf-8") as f:
        f.write("\n".join(text) + "\n")
    print(f"json cases: {sum(len(s) for _, s in rows) + len(edges)}")


if __name__ == "__main__":
    main()
