"""Package native or cross-compiled MiniPilot builds from a reviewed tree."""
import argparse
import gzip
import hashlib
import io
import json
import os
import posixpath
from pathlib import Path
import re
import subprocess
import tarfile
from tempfile import TemporaryDirectory
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED

from privacy import check, check_source, local_terms

ROOT = Path(__file__).resolve().parents[1]


def run(*args, **kwargs):
    return subprocess.check_output(args, cwd=ROOT, timeout=120, **kwargs).decode("utf8").strip()


def sha(data):
    return hashlib.sha256(data).hexdigest()


def assets(exe, binary, windows):
    paths = ["LICENSE", "CONTRIBUTING.md", "README.md", "docs/research.md", "docs/architecture.md", "docs/validation.md",
             "docs/commands.md", "docs/acceptance.md", "docs/devices.md",
             "docs/release.md", "scripts/soak.py", "scripts/test_soak.py"]
    if not windows:
        paths = [p for p in paths if not p.startswith("scripts/")]
    paths += [f"testdata/{case}.json" for case in ("acceptance", "gestures", "navigation", "smoke")]
    for project in ("demo", "conditional", "navigation", "gestures"):
        folder = f"testdata/{project}/"
        paths += [folder + name for name in ("app.js", "app.json", "project.config.json")]
        if project == "demo":
            paths.append(folder + "app.wxss")
        pages = ["index", "detail", "other", "more"] if project == "navigation" else ["index"]
        for page in pages:
            paths += [folder + f"pages/{page}.{ext}" for ext in ("js", "json", "wxml")]
        if project != "conditional":
            paths.append(folder + "pages/index.wxss")
    files = {p: (ROOT / p).read_bytes() for p in paths}
    for p in ("SKILL.md", "agents/openai.yaml"):
        files["minipilot/" + p] = (ROOT / "skills/minipilot" / p).read_bytes()
    for doc in (p for p in paths if p.endswith(".md")):
        files[doc] = files[doc].replace(b"skills/minipilot/SKILL.md)", b"minipilot/SKILL.md)")
        for link in re.findall(r"\]\(([^)]+)\)", files[doc].decode()):
            if "://" in link or link.startswith("#"):
                continue
            target = posixpath.normpath(posixpath.join(posixpath.dirname(doc), link.split("#")[0]))
            if target not in files and not any(k.startswith(target + "/") for k in files):
                raise ValueError(f"Missing target in {doc}: {link}")
    files[binary] = exe.read_bytes()
    files["licenses/Go.txt"] = (Path(run("go", "env", "GOROOT")) / "LICENSE").read_bytes()
    for line in run("go", "version", "-m", exe).splitlines():
        if line.strip().startswith("=>"):
            raise ValueError("Review replaced dependencies first")
        if line.strip().startswith("dep\t"):
            _, mod, version, *_ = line.split()
            folder = Path(run("go", "list", "-m", "-f", "{{.Dir}}", mod))
            files[f"licenses/{mod}@{version}.txt"] = (folder / "LICENSE").read_bytes()
    return files


def source_assets(files):
    paths = [p for p in files if not p.startswith(("minipilot/", "licenses/"))]
    paths += [".gitattributes", ".gitignore", ".github/workflows/ci.yml",
              "go.mod", "go.sum", "main.go", "skills/embed.go",
              "skills/minipilot/SKILL.md", "skills/minipilot/agents/openai.yaml",
              "scripts/package.py", "scripts/privacy.py", "scripts/test_privacy.py",
              "scripts/stress.ps1", "scripts/soak.py", "scripts/test_soak.py"]
    for folder in ("internal", "tests"):
        paths.extend(p.relative_to(ROOT).as_posix() for p in (ROOT / folder).rglob("*.go")
                     if not any(part.startswith((".", "_")) for part in p.relative_to(ROOT).parts))
    return {p: (ROOT / p).read_bytes() for p in paths}


def archive(path, files, terms, binary=None):
    for name, data in files.items():
        check(name, data, terms, binary=name == binary)
    if path.name.endswith(".tar.gz"):
        with path.open("xb") as stream, gzip.GzipFile(filename="", fileobj=stream, mode="wb", mtime=0) as compressed:
            with tarfile.open(mode="w", fileobj=compressed) as tar:
                for name, data in sorted(files.items()):
                    entry = tarfile.TarInfo(name)
                    entry.mode = 0o755 if name == binary else 0o644
                    entry.size = len(data)
                    tar.addfile(entry, io.BytesIO(data))
        with tarfile.open(path) as tar:
            if set(tar.getnames()) != set(files) or tar.getmember(binary).mode != 0o755:
                raise ValueError("Invalid tar contents or permissions")
            for name, data in files.items():
                if tar.extractfile(name).read() != data:
                    raise ValueError(f"Archive mismatch for {name}")
        return path.read_bytes()
    with ZipFile(path, "x") as z:
        for name in sorted(files):
            z.writestr(ZipInfo(name), files[name], compress_type=ZIP_DEFLATED)
    with ZipFile(path) as z:
        if set(z.namelist()) != set(files) or any(z.read(p) != data for p, data in files.items()):
            raise ValueError("Archive verification failed")
    return path.read_bytes()


def smoke(folder, files, binary):
    for name, data in files.items():
        if (folder / name).read_bytes() != data:
            raise ValueError(name)
    exe = folder / binary
    home = folder / "测试 user"
    home.mkdir()
    env = dict(os.environ, USERPROFILE=str(home), HOME=str(home), CODEX_HOME=str(home / "codex"),
               CLAUDE_CONFIG_DIR=str(home / "claude"))
    for agent in ("codex", "claude", "cursor"):
        def skill(cmd):
            return json.loads(run(exe, "skill", cmd, agent, env=env))
        skill("install")
        dest = Path(skill("install")["path"])
        if home not in dest.parents or not skill("doctor")["matches"] or "backup" in skill("update"):
            raise ValueError(agent)
        custom = files["minipilot/SKILL.md"] + b"\ncustom\n"
        (dest / "SKILL.md").write_bytes(custom)
        backup = Path(skill("update")["backup"])
        if (backup / "SKILL.md").read_bytes() != custom or not skill("doctor")["matches"]:
            raise ValueError(f"Failed upgrade for {agent}")
        for path in ("SKILL.md", "agents/openai.yaml"):
            if (dest / path).read_bytes() != files["minipilot/" + path]:
                raise ValueError(path)
        dest.rename(home / (agent + "-new"))
        backup.rename(dest)
        if (dest / "SKILL.md").read_bytes() != custom:
            raise ValueError(f"Failed restore for {agent}")


TARGETS = [(system, arch) for system in ("windows", "darwin", "linux")
           for arch in ("amd64", "arm64")]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--all", action="store_true", help="build all six release targets")
    args = parser.parse_args()
    terms = local_terms(ROOT)
    check_source(ROOT, terms)
    host = tuple(run("go", "env", "GOHOSTOS", "GOHOSTARCH").splitlines())
    if host not in TARGETS:
        raise ValueError("Unsupported build host")
    targets = [host] + [t for t in TARGETS if args.all and t != host]
    out = ROOT / ".local"
    out.mkdir(exist_ok=True)
    checksums = []
    with TemporaryDirectory(dir=out, prefix="build test ") as tmp:
        stage = Path(tmp)
        for system, arch in targets:
            windows = system == "windows"
            binary = "minipilot/bin/minipilot" + (".exe" if windows else "")
            exe = stage / f"{system}-{arch}" / Path(binary).name
            exe.parent.mkdir()
            env = dict(os.environ, GOOS=system, GOARCH=arch, CGO_ENABLED="0")
            run("go", "build", "-trimpath", "-buildvcs=false", "-o", exe, ".", env=env)
            meta = run("go", "version", "-m", exe).split()
            if f"GOOS={system}" not in meta or f"GOARCH={arch}" not in meta:
                raise ValueError("Unexpected target in Go build metadata")
            native = (system, arch) == host
            if native:
                version = json.loads(run(exe, "version"))["version"]
                prefix = f"MiniPilot-{version}"
            suffix = ".zip" if windows else ".tar.gz"
            filename = f"{prefix}-{system}-{arch}{suffix}"
            members = assets(exe, binary, windows)
            if native:
                source = source_assets(members)
                source_name = prefix + "-source.zip"
                data = archive(stage / source_name, source, terms)
                checksums.append(f"{sha(data)}  {source_name}\n")
            members["SHA256SUMS"] = "".join(
                f"{sha(members[p])}  {p}\n" for p in sorted(members)).encode()
            data = archive(stage / filename, members, terms, binary)
            checksums.append(f"{sha(data)}  {filename}\n")
            if native:
                folder = stage / "clean install"
                if windows:
                    with ZipFile(stage / filename) as z:
                        z.extractall(folder)
                else:
                    # Only extract files from the verified in-memory allowlist.
                    with tarfile.open(stage / filename) as tar:
                        for name in members:
                            dest = folder / name
                            dest.parent.mkdir(parents=True, exist_ok=True)
                            dest.write_bytes(tar.extractfile(name).read())
                            dest.chmod(tar.getmember(name).mode)
                smoke(folder, members, binary)
        manifest = prefix + "-SHA256SUMS.txt"
        (stage / manifest).write_bytes("".join(checksums).encode())
        outputs = [line.split()[1] for line in checksums] + [manifest]
        for name in outputs:
            if (out / name).exists() and (out / name).read_bytes() != (stage / name).read_bytes():
                raise FileExistsError(out / name)
        for name in outputs:
            if not (out / name).exists():
                with (out / name).open("xb") as f:
                    f.write((stage / name).read_bytes())
        print("".join(checksums), end="")


if __name__ == "__main__":
    main()
