"""How tests/fixture/pythondb was made: a wowf.sqlite3 written by the Python server (commit 0a299ab, the last one
before the Go rewrite), which TestPythonDatabase opens with the Go code. Run it with a checkout of that commit:

    python3 -I make.py <checkout> <empty folder>

then copy wowf.sqlite3 here and secrets.json as made.json. The keys in made.json are of this test database only."""
import io, json, os, sys, zipfile
repo, out = sys.argv[1], sys.argv[2]
sys.path.insert(0, repo)
from wowf import portal
env = {"WOWF_DATA": out, "WOWF_OWNERS": "Boss#1111"}
p = portal.Portal(portal.Config(env, "https://foreveraddons.danpiel.net"), None, ["dMouseOverCasts"])
owner = p.db.login("1", "Boss#1111", True)
author = p.db.login("2", "Author#2222", False)
def z(name, version):
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as f:
        f.writestr("%s/%s.toc" % (name, name), "## Interface: 16001\n## Title: %s\n## Notes: Does things.\n## Notes-ruRU: Делает.\n## Version: %s\n## X-Website: https://x.test\n" % (name, version))
        f.writestr("%s/%s.lua" % (name, name), "print(1)\n")
    path = os.path.join(out, "in-%s-%s.zip" % (name, version))
    with open(path, "wb") as f:
        f.write(buf.getvalue())
    return path
p.upload(author, z("PyAddon", "1.0"), changelog="- first")
p.moderate(owner, "PyAddon", "approve")
p.upload(author, z("PyAddon", "1.1"), changelog="- second")
p.upload(author, z("PyWaiting", "0.1"))
p.review(owner, "PyWaiting", "0.1", "ok", "fine", "ai:x")
p.edit_addon(author, "PyAddon", {"title": "Py Addon", "description": "# Py"})
session = p.db.new_session(author["id"])
key, _ = p.db.new_api_token(author["id"], "ci")
state = p.db.new_state("/upload")
slot = p.db.new_slot(author["id"], "PyAddon", "x")
rec = [r for r in (__import__("wowf.uploads", fromlist=["record"]).record(a, v, "https://foreveraddons.danpiel.net") for a, v in p.db.published())]
with open(os.path.join(out, "secrets.json"), "w") as f:
    json.dump({"session": session, "key": key, "state": state, "slot": slot, "records": rec,
               "meta": p.db.version("PyAddon", "1.1")["meta"], "generation": p.db.generation()}, f, ensure_ascii=False)
p.db.close()
print("ok")
