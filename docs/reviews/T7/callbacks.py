"""Additional possible entry points by exact compiled annotation or interface."""

import json
from pathlib import Path
import sys
from routes import inventory

contracts = {
    "org.springframework.data.redis.connection.MessageListener": "onMessage",
    "org.springframework.context.ApplicationListener": "onApplicationEvent",
    "org.springframework.kafka.listener.MessageListener": "onMessage",
    "org.springframework.amqp.core.MessageListener": "onMessage",
    "jakarta.jms.MessageListener": "onMessage",
    "javax.jms.MessageListener": "onMessage",
    "org.apache.rocketmq.spring.core.RocketMQListener": "onMessage",
    "org.springframework.web.socket.handler.TextWebSocketHandler": "handleTextMessage",
    "org.springframework.web.socket.handler.BinaryWebSocketHandler": "handleBinaryMessage",
    "org.springframework.web.socket.WebSocketHandler": "handleMessage",
}
scratch, out = map(Path, sys.argv[1:])
with (out / "callback-contracts.tsv").open("w") as f:
    print("service", "contract", "class", "method", sep="\t", file=f)
    for module in json.loads((scratch / "modules.json").read_text()):
        s = module["service"]
        classes = inventory(scratch / s)
        for c, cls in classes.items():
            if "abstract " in cls["header"] or "interface " in cls["header"]:
                continue
            todo = list(cls["supers"])
            supers = set()
            while todo:
                p = todo.pop()
                if p in supers:
                    continue
                supers.add(p)
                todo.extend(classes.get(p, {}).get("supers", []))
            for sig, (anns, ops, flags, _) in cls["methods"].items():
                if "ACC_BRIDGE" in flags or "ACC_SYNTHETIC" in flags:
                    continue
                for contract in sorted(contracts.keys() & supers):
                    if sig.startswith(contracts[contract] + "("):
                        print(s, contract, c, sig, sep="\t", file=f)
                for annotation, attrs in anns:
                    if annotation in {
                        "org.springframework.messaging.handler.annotation.MessageMapping",
                        "org.springframework.messaging.simp.annotation.SubscribeMapping",
                    }:
                        print(s, annotation, c, sig, sep="\t", file=f)
                if "RouterFunction;" in sig or any(
                    "RouterFunctionDsl" in ref
                    or "RouterFunctions." in ref
                    or "RouterFunctions$Builder." in ref
                    for _, ref in ops
                ):
                    print(s, "functional-route candidate", c, sig, sep="\t", file=f)
