#!/usr/bin/env python3
"""Install the pinned Claude ACP adapter into <data>/toolchains; idempotent."""
import argparse
import re
import subprocess
import sys
from pathlib import Path

VERSION="0.99.0"
PACKAGE=f"@agentclientprotocol/claude-agent-acp@{VERSION}"
VERSION_TIMEOUT=10 # seconds; a hung --version is not installed

def is_pinned(out):
    return re.search(r"(?<![\w.])"+re.escape(VERSION)+r"(?![\w.])",out) is not None

def installed(binary):
    if not binary.exists():return False
    try:r=subprocess.run([str(binary),"--version"],capture_output=True,text=True,timeout=VERSION_TIMEOUT)
    except subprocess.TimeoutExpired:return False
    return r.returncode==0 and is_pinned(r.stdout)

def main():
    p=argparse.ArgumentParser()
    p.add_argument("--data",required=True)
    p.add_argument("--dry-run",action="store_true")
    a=p.parse_args()
    prefix=Path(a.data)/"toolchains"/f"claude-agent-acp-{VERSION}"
    binary=prefix/"node_modules/.bin/claude-agent-acp"
    cmd=["npm","install","--prefix",str(prefix),"--no-audit","--no-fund","--ignore-scripts=false",PACKAGE]
    if a.dry_run:
        print(" ".join(cmd));print(f"{binary} --version");return 0
    if installed(binary):
        print(f"already installed: {binary}");return 0
    prefix.mkdir(parents=True,exist_ok=True)
    subprocess.run(cmd,check=True)
    if not installed(binary):
        print(f"version check failed: {binary} --version is not {VERSION}",file=sys.stderr);return 1
    print(f"installed {PACKAGE}: {binary}");return 0

if __name__=="__main__":sys.exit(main())
