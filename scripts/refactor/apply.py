#!/usr/bin/env python3
"""Targeted change runner (TC-161..173, TC-INV-06..10).

plan.json: [{"file": "path", "old": "text", "new": "text", "count": 1}, ...]
  apply.py plan.json                  dry run: diff, counts, manifest hash
  apply.py plan.json --apply HASH     write only if the hash still matches
  apply.py plan.json --apply HASH --only DIR   canary: the sites under DIR
  apply.py plan.json --rollback       restore files the last apply wrote
"""
import difflib, hashlib, json, os, pathlib, sys, tempfile


def sha(text):
    return hashlib.sha256(text.encode()).hexdigest()


def write(path, text):
    fd, tmp = tempfile.mkstemp(dir=path.parent)
    with os.fdopen(fd, "w", newline="") as out:
        out.write(text)
        out.flush()
        os.fsync(out.fileno())
    os.chmod(tmp, path.stat().st_mode)
    os.replace(tmp, path)
    fsync_dir(path.parent)


def fsync_dir(path):
    fd = os.open(path, os.O_RDONLY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def build(plan, root, only):
    files = {}
    for site in plan:
        name = site["file"]
        if only and not name.startswith(only):
            continue
        path = (root / name).resolve()
        if root not in path.parents:
            sys.exit(f"outside the workspace: {name}")
        before, after = files.get(name) or (path.read_bytes().decode(),) * 2
        found, want = after.count(site["old"]), site.get("count", 1)
        done = found == 0 or site["old"] in site["new"]
        if done and after.count(site["new"]) >= want:
            files[name] = (before, after)
            continue
        if found != want:
            sys.exit(f"{name}: expected {want} sites, found {found}")
        files[name] = (before, after.replace(site["old"], site["new"]))
    return {name: pair for name, pair in files.items() if pair[0] != pair[1]}


def main(argv):
    root = pathlib.Path.cwd().resolve()
    plan_path = pathlib.Path(argv[0])
    journal = plan_path.with_suffix(".journal.json")
    if "--rollback" in argv:
        for name, entry in json.loads(journal.read_text()).items():
            path = root / name
            if sha(path.read_bytes().decode()) != entry["after"]:
                print("changed since apply, left alone:", name)
                continue
            write(path, entry["before"])
            print("restored", name)
        return
    only = argv[argv.index("--only") + 1] if "--only" in argv else ""
    changes = build(json.loads(plan_path.read_text()), root, only)
    manifest = sha(json.dumps([(n, sha(b), sha(a)) for n, (b, a) in sorted(changes.items())]))[:16]
    if "--apply" not in argv:
        for name, (before, after) in sorted(changes.items()):
            sys.stdout.writelines(difflib.unified_diff(before.splitlines(True), after.splitlines(True), name, name, n=1))
        print(f"\nfiles={len(changes)} manifest={manifest}")
        return
    if argv[argv.index("--apply") + 1] != manifest:
        sys.exit(f"manifest changed, review the dry run again: {manifest}")
    with os.fdopen(os.open(journal, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w") as out:
        json.dump({n: {"before": b, "after": sha(a)} for n, (b, a) in changes.items()}, out)
        out.flush()
        os.fsync(out.fileno())
    fsync_dir(journal.resolve().parent)
    for name, (before, after) in sorted(changes.items()):
        if (root / name).read_bytes().decode() != before:
            sys.exit(f"changed since the dry run, stopped: {name} (--rollback restores what was written)")
        write(root / name, after)
    print(f"applied files={len(changes)} second_run_edits={len(build(json.loads(plan_path.read_text()), root, only))}")


if __name__ == "__main__":
    main(sys.argv[1:])
