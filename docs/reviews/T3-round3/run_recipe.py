"""Run a single frozen recipe. Raw output lives only in its private scratch tree."""
import glob
import json
import os
from pathlib import Path
import re
import shlex
import signal
import socket
import subprocess as sp
import sys
import tempfile
import time
from urllib.parse import urlsplit

import yaml

review = Path(__file__).resolve().parent
repo = review.parents[2]
freeze = "dbe202bf"

def frozen(path):
    return yaml.safe_load(sp.check_output(["git", "-C", repo, "show", f"{freeze}:{path}"]))

def wait_until(check, seconds, failure):
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        if check():
            return
        time.sleep(2)
    raise RuntimeError(failure)

def run(name, reference=None):
    oldest = name == "reitti-oldest"
    service = next(s for s in frozen("corpus/corpus.yaml")["services"]
                   if s["name"] == ("reitti" if oldest else name))
    recipe = service.get("recipe")
    if not recipe:
        recipe = frozen("corpus/sealed/" + name.replace(".", "") + ".yaml")["recipe"]
    pin = frozen("corpus/pilot-replay.yaml")["commits"][0]["sha"] if oldest else service["rev"]
    root = sp.check_output(["scratch-root"], text=True).strip()
    stages = dict.fromkeys(("clone", "build", "jar", "dependencies", "boot", "ready"), "blocked")
    with tempfile.TemporaryDirectory(prefix=f"jago-review-t3r3-{name}-", dir=root) as temp:
        task = Path(temp)
        cache = task / "cache"
        cache.mkdir()
        src = task / "src"
        env = dict(HOME=os.environ["HOME"], PATH="/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin",
                   JAGO_CACHE=str(cache))
        env.update({k:v for k,v in os.environ.items() if k in ("DOCKER_HOST","DOCKER_CONTEXT","DOCKER_CONFIG")})
        token = task.name
        log = task / "output"
        process = None
        dependencies = {}
        error = ""
        observed = ""
        ports = {}
        def command(args, **kwargs):
            child_env = env | {"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_TERMINAL_PROMPT": "0"} if args[0] == "git" else env
            return sp.run(args, env=child_env, check=True, **kwargs)
        def shell_script(body):
            body = body.replace("docker run ", f"docker run --label jago-review --label run={token} ")
            for old, new in ports.items():
                body = re.sub(rf"\b{old}\b", str(new), body)
            return body
        def port_for(original):
            with socket.socket() as sock:
                try:
                    sock.bind(("127.0.0.1", ports.get(original, original)))
                except OSError:
                    sock.bind(("127.0.0.1", 0))
                    ports[original] = sock.getsockname()[1]
            return ports.get(original, original)
        def docker(*args, **kw):
            return command(["docker", *args], **kw)
        def file_path(path):
            return cwd / path.replace("$JAGO_CACHE",str(cache))
        try:
            stage = "clone"
            with log.open("wb") as output:
                clone_options = ["--reference", reference, "--dissociate"] if reference else ["--filter=blob:none"]
                command(["git", "clone", "--quiet", *clone_options, "--revision", pin, service["repo"], str(src)],
                        stdout=output, stderr=sp.STDOUT, timeout=3600)
                assert command(["git","-C",src,"rev-parse","HEAD"],capture_output=True,text=True).stdout.strip()==pin
            stages[stage] = "PASS"
            cwd = src / recipe["subdir"]
            desired = [int(d["port"].split(":")[0]) for d in recipe["dependencies"]]
            desired.append(urlsplit(recipe["ready"]["url"]).port)
            for port in desired:
                port_for(port)
            stage = "build"
            print("Pinned clone verified. Starting cold build.", flush=True)
            with log.open("wb") as output:
                command(["/bin/bash", "-e", "-c", shell_script(recipe["build"])], cwd=cwd,
                        stdout=output, stderr=sp.STDOUT, timeout=3*3600)
            stages[stage] = "PASS"
            stage = "jar"
            jars = [p for p in glob.glob(str(file_path(recipe["jar"]))) if Path(p).is_file()]
            if len(jars) != 1:
                raise RuntimeError(f"jar field matched {len(jars)} files")
            stages[stage] = "PASS"
            stage = "dependencies"
            for port in desired:
                old = ports.get(port, port)
                new = port_for(port)
                if old != new and re.search(rf"\b{port}\b", recipe["build"]):
                    raise RuntimeError("Port taken during build after configuration generation")
            for dep in recipe["dependencies"]:
                host, guest = dep["port"].split(":")
                args = ["run","-d","--rm","--label","jago-review","--label",f"run={token}",
                        "-p",f"127.0.0.1:{ports.get(int(host),host)}:{guest}"]
                for k,v in dep.get("env", {}).items():
                    args.extend(["-e",f"{k}={v}"])
                args += [dep["image"], *shlex.split(dep.get("command",""))]
                with log.open("wb") as output:
                    cid = docker(*args,stdout=sp.PIPE,stderr=output,text=True).stdout.strip()
                dependencies[dep["name"]] = cid
                def responsive():
                    if docker("inspect","-f","{{.State.Running}}",cid,capture_output=True,text=True).stdout.strip() != "true":
                        return False
                    if dep["name"] == "mysql":
                        probe = ["mysql","--protocol=tcp","-h127.0.0.1","-uroot",
                                 "-p"+dep["env"]["MYSQL_ROOT_PASSWORD"],"-e","select 1"]
                    elif "POSTGRES_DB" in dep.get("env", {}):
                        probe = ["pg_isready","-h","127.0.0.1","-U",dep["env"]["POSTGRES_USER"]]
                    else:
                        try:
                            with socket.create_connection(("127.0.0.1",ports.get(int(host),int(host))),1):
                                return True
                        except OSError:
                            return False
                    return sp.run(["docker","exec",cid,*probe],env=env,capture_output=True).returncode==0
                wait_until(responsive, 150, dep["name"]+" did not become ready")
                if dep["name"] == "mysql":
                    mysql = ["exec","-i",cid,"mysql","-uroot","-p"+dep["env"]["MYSQL_ROOT_PASSWORD"]]
                    database = dep.get("database")
                    with log.open("wb") as output:
                        if database:
                            docker(*mysql,"-e",f"CREATE DATABASE IF NOT EXISTS `{database}`",stdout=output,stderr=sp.STDOUT)
                        files = dep.get("init_order", [dep["init"]] if "init" in dep else [])
                        for i, path in enumerate(files):
                            db = database or ("litemall" if i and name=="litemall" else None)
                            with file_path(path).open("rb") as sql:
                                docker(*mysql,*([db] if db else []),stdin=sql,stdout=output,stderr=sp.STDOUT)
            stages[stage] = "PASS" if recipe["dependencies"] else "none"
            stage = "boot"
            with log.open("wb") as output:
                process = sp.Popen(["/bin/bash","-e","-c",shell_script(recipe["boot"]["command"])],
                                   cwd=cwd, env=env,stdout=output,stderr=sp.STDOUT,start_new_session=True)
            ready = recipe["ready"]
            url = shell_script(ready["url"])
            observed = ""
            def responding():
                nonlocal observed
                if process.poll() not in (None,0):
                    raise RuntimeError(f"boot process exited {process.returncode}")
                args = ["curl","-s","-o","/dev/null","--max-time","60","-w","%{http_code}",
                        "-X",ready.get("method","GET")]
                if "body" in ready:
                    args += ["-H","Content-Type: application/json","-d",ready["body"]]
                if "auth" in ready:
                    args += ["-u",ready["auth"].removeprefix("basic ")]
                observed = sp.run([*args,url],env=env,capture_output=True,text=True).stdout
                if observed != "000" and observed:
                    stages["boot"] = "PASS"
                return observed == str(ready["status"])
            wait_until(responding, 3600, "ready check timed out")
            stage = "ready"
            stages["ready"] = "PASS " + observed
            if "unauthenticated_status" in ready:
                obs = command(["curl","-s","--max-time","60","-o","/dev/null","-w","%{http_code}",url],capture_output=True,text=True).stdout
                if obs != str(ready["unauthenticated_status"]):
                    raise RuntimeError("unexpected unauthenticated HTTP "+obs)
                stages["ready"] += "/"+obs
            stage = "dependencies"
            for dep_name, container in dependencies.items():
                status = sp.run(["docker", "inspect", "-f", "{{.State.Running}}", container],
                                env=env, capture_output=True, text=True)
                if status.returncode or status.stdout.strip() != "true":
                    raise RuntimeError(f"{dep_name} exited before the HTTP check completed")
        except Exception as exc:
            if stage == "boot" and str(exc) == "ready check timed out":
                if stages["boot"] == "blocked" and process and process.poll() is None:
                    stages["boot"] = "started"
                stage = "ready"
            stages[stage]="FAIL"
            lines = log.read_text(errors="replace").splitlines() if log.exists() else []
            errors = [l for l in lines if not re.search(r"\b(?:INFO|WARN)\b|^Download(?:ing|ed)", l) and re.search(r'\[ERROR\]|fatal:|error during connect|Error response from daemon|Exception in thread|Caused by:|^ERROR|^FAILURE:|Could not|not found|timed out|failed to',l,re.I)]
            error = (errors[0] if errors else (lines[-1] if lines and stage in ("build","clone") else str(exc)))[:500].replace(str(task),"<scratch>")
            if stage in ("jar", "ready") or (stage == "dependencies" and isinstance(exc, RuntimeError)) or isinstance(exc, sp.TimeoutExpired):
                error = str(exc) if not isinstance(exc, sp.TimeoutExpired) else f"{stage} timed out after {exc.timeout}s"
            if service["held_out"]:
                # Keep the operation, runtime logs, credentials, and paths sealed.
                error = re.sub(r'https?://\S+', '<dependency URL>',error)
            if stage in ("boot", "ready") and observed:
                error += f" (last HTTP {observed})"
            print(stage, error, flush=True)
        finally:
            if process:
                try:
                    os.killpg(process.pid,signal.SIGTERM)
                    process.wait(timeout=10)
                except ProcessLookupError:
                    pass
                except sp.TimeoutExpired:
                    os.killpg(process.pid,signal.SIGKILL)
                    process.wait()
            ids = docker("ps","-aq","--filter",f"label=run={token}","--filter","label=jago-review",
                         capture_output=True,text=True).stdout.split()
            if ids:
                docker("rm","-fv",*ids,stdout=sp.DEVNULL)
        result = dict(service=name,pin=pin,**stages,error=error,remapped=ports)
        (review / f"{name}.json").write_text(json.dumps(result,indent=2)+"\n")
        print(json.dumps(result),flush=True)
        return int(bool(error))

if __name__ == "__main__":
    sys.exit(run(*sys.argv[1:]))
