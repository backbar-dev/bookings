"""Check the exact Bookings source distribution and its public statement."""

import hashlib
import subprocess
import sys

# Review the public statement and every added or removed path together.
# Review the inventory with git ls-tree -r --format='%(objectmode) %(path)' HEAD | LC_ALL=C sort -k2
AGENTS = "43879df79e4cf8921a75318af97e33800d136f106309dc75abcc421723f14610"
LICENCE = "516476e10e2fd8dea141c3f84fa4ecbe47567c51a56cbe3d90461f129b35b03d"
INVENTORY = "5dd9e4f62020e9b960531f1e16a854cd647c7de6421b7c3349e1ca6feae27c09"
STATEMENT = "65d2a79f525badb152168586b7461240d99bf1c67e8059c0e79cc43c45ac4a7e"


def check(modes, readme, licence):
    inventory = "".join(f"{modes[name]} {name}\0" for name in sorted(modes))
    if hashlib.sha256(inventory.encode()).hexdigest() != INVENTORY:
        return "Review all changed distribution paths and executable modes."
    if hashlib.sha256(readme).hexdigest() != STATEMENT:
        return "Review the Bookings availability statement with the source distribution."
    if licence != LICENCE:
        return "Unexpected licence contents."
    return None


def controls(plain, readme):
    cases = {
        "missing statement": (plain, b"# South Bay Bookings\n", LICENCE),
        "invitation": (plain, readme + b"Try the planner.\n", LICENCE),
        "download": (plain, readme + b"[Download](example.zip)\n", LICENCE),
        "example": ({**plain, "examples/index.html": "100644"}, readme, LICENCE),
        "archive": ({**plain, "example.zip": "100644"}, readme, LICENCE),
        "executable": ({**plain, "README.md": "100755"}, readme, LICENCE),
        "symlink": ({**plain, "README.md": "120000"}, readme, LICENCE),
        "missing service": ({k: v for k, v in plain.items() if k != "cmd/server/main.go"}, readme, LICENCE),
        "changed licence": (plain, readme, "changed"),
    }
    for name, args in cases.items():
        if check(*args) is None:
            sys.exit(f"Unexpected acceptance of {name}")
    print(f"Accepted the reference distribution and rejected {len(cases)} controls.")


def git(*args):
    return subprocess.check_output(["git", *args])


def main():
    head = git("rev-parse", "HEAD").decode().strip()
    modes = {}
    for entry in git("ls-tree", "-rz", head).split(b"\0"):
        if entry:
            metadata, path = entry.split(b"\t", 1)
            modes[path.decode()] = metadata.split()[0].decode()
    if hashlib.sha256(git("show", head + ":AGENTS.md")).hexdigest() != AGENTS:
        sys.exit("Unexpected developer guide contents.")
    readme = git("show", head + ":README.md")
    error = check(modes, readme,
                  hashlib.sha256(git("show", head + ":LICENSE")).hexdigest())
    if error:
        sys.exit(error)
    controls(modes, readme)
    print(f"Verified Bookings source distribution at {head}.")


if __name__ == "__main__":
    main()
