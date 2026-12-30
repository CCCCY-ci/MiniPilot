"""Offline release checks. Never include a matched value in an error."""
import json
import os
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
TEXT = {".md", ".json", ".go", ".py", ".ps1", ".js", ".wxml", ".wxss", ".yaml",
        ".yml", ".mod", ".sum", ".txt", ".toml", ".csv", ".log"}
RULES = {
    "AppID": re.compile(r"wx[0-9a-f]{16}", re.I),
    "credential": re.compile(
        r"""(?:--token(?:=|\s+)|\bbearer\s+|(?:\b(?:access_token|token|secret|password|api_key|appsecret)|"""
        r"""MINIPILOT_MCP_TOKEN|WECHAT_DEVTOOLS_CLI_TOKEN)["']?\s*[:=]\s*["']?)"""
        r"""[a-z0-9._~+/=-]{8,}(?![a-z0-9._~+/=(\-])""", re.I),
    "private key": re.compile(r"-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----"),
    "personal path": re.compile(r"(?:[a-z]:[/\\]+users|/users|/home)[/\\]+[\w.-]+", re.I),
    "mobile number": re.compile(r"(?<![\w])1[3-9][0-9]{9}(?![\w])"),
    "email": re.compile(r"[\w.+-]{1,64}@(?![\w.-]+\.invalid\b|v\d+\.\d+\.\d+\.txt$)[\w.-]+\.[a-z]{2,}\b", re.I | re.M),
}
# Go stores unrelated string constants consecutively. Scan source for general
# assignments, and binaries for unambiguous markers and local project terms.
BINARY = re.compile(rb"wx[0-9a-f]{16}|--token=[a-z0-9._~-]{12,}|[a-z]:[/\\]+users[/\\]+[\w.-]+")
ESCAPE = re.compile(r"\\u([0-9A-Fa-f]{4})")


def local_terms(root):
    path = root / ".local/private-terms.txt"
    values = path.read_text("utf-8-sig").splitlines() if path.exists() else []
    values.extend([str(root), root.as_posix(), str(Path.home()), Path.home().as_posix()])
    return {v.strip().lower() for v in values if v.strip()}


def check(name, data, terms, *, binary=False):
    label = name.lower()
    if any(t in label for t in terms):
        raise ValueError("Private identifier in filename")
    if ".local" in Path(name).parts or label.endswith("project.private.config.json"):
        raise ValueError("Local-only file in release")
    if binary:
        raw = data.lower()
        if BINARY.search(raw) or any(t.encode() in raw or t.encode("utf-16le") in raw for t in terms):
            raise ValueError(f"{name}: private binary marker")
        return
    try:
        text = data.decode("utf-8-sig")
    except UnicodeError:
        raise ValueError(f"{name}: expected UTF-8 text") from None
    if label.endswith("project.config.json"):
        config = json.loads(text)
        if not isinstance(config, dict) or config.get("appid") != "":
            raise ValueError(f"{name}: sample AppID must be empty")
    text = ESCAPE.sub(lambda m: chr(int(m[1], 16)), text).replace(r'\"', '"')
    lower = text.lower()
    if any(t in lower for t in terms):
        raise ValueError(f"{name}: private project marker")
    for kind, rule in RULES.items():
        match = rule.search(text)
        if match:
            line = text.count("\n", 0, match.start()) + 1
            raise ValueError(f"{name}:{line}: possible {kind}")


def check_source(root, terms):
    count = 0
    for folder, dirs, files in os.walk(root):
        dirs[:] = [d for d in dirs if d not in {".git", ".local", "__pycache__"}]
        for name in files:
            path = Path(folder) / name
            if (path.suffix.lower() in TEXT or name.startswith(".env")
                    or name in {"LICENSE", ".gitattributes", ".gitignore"}):
                check(path.relative_to(root).as_posix(), path.read_bytes(), terms)
                count += 1
    return count


if __name__ == "__main__":
    print("Checked", check_source(ROOT, local_terms(ROOT)), "source and sample files")
