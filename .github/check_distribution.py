"""Guard the documentation-only distribution until Bookings has a real service."""

import hashlib
import subprocess
import sys

# Review this list and the public statement together when the service changes.
FILES = {"README.md", "LICENSE", ".github/check_distribution.py",
         ".github/workflows/distribution.yml"}
LICENCE = "516476e10e2fd8dea141c3f84fa4ecbe47567c51a56cbe3d90461f129b35b03d"
STATEMENT = (
    b"# South Bay Bookings\n\n"
    b"Bookings is under development. There is no working booking service or release. "
    b"The timetable and inbox examples have been withdrawn.\n"
)


def check(modes, readme, licence):
    if set(modes) != FILES:
        return "Only the README, licence and distribution check belong on this branch."
    if set(modes.values()) != {"100644"}:
        return "All distribution files must be ordinary non-executable files."
    if readme != STATEMENT:
        return "Restore the reviewed availability statement without launch or download instructions."
    if licence != LICENCE:
        return "Unexpected licence contents."
    return None


def controls():
    plain = dict.fromkeys(FILES, "100644")
    expected = (plain, STATEMENT, LICENCE)
    if check(*expected) is not None:
        sys.exit("The approved distribution was refused.")
    cases = {
        "missing statement": (plain, b"# South Bay Bookings\n", LICENCE),
        "invitation": (plain, STATEMENT + b"Try the planner.\n", LICENCE),
        "download": (plain, STATEMENT + b"[Download](example.zip)\n", LICENCE),
        "example": ({**plain, "examples/index.html": "100644"}, STATEMENT, LICENCE),
        "archive": ({**plain, "example.zip": "100644"}, STATEMENT, LICENCE),
        "executable": ({**plain, "README.md": "100755"}, STATEMENT, LICENCE),
        "symlink": ({**plain, "README.md": "120000"}, STATEMENT, LICENCE),
        "changed licence": (plain, STATEMENT, "changed"),
    }
    for name, args in cases.items():
        if check(*args) is None:
            sys.exit(f"Unexpected acceptance of {name}")
    print(f"Accepted the reference distribution and rejected {len(cases)} controls.")


def git(*args):
    return subprocess.check_output(["git", *args])


def main():
    controls()
    head = git("rev-parse", "HEAD").decode().strip()
    modes = {}
    for entry in git("ls-tree", "-rz", head).split(b"\0"):
        if entry:
            metadata, path = entry.split(b"\t", 1)
            modes[path.decode()] = metadata.split()[0].decode()
    error = check(modes, git("show", head + ":README.md"),
                  hashlib.sha256(git("show", head + ":LICENSE")).hexdigest())
    if error:
        sys.exit(error)
    print(f"Verified documentation-only distribution at {head}.")


if __name__ == "__main__":
    main()
