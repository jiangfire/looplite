"""Check that the A0 deletion really removed the upstream trees it claims to.

The script walks the upstream tree at the baseline revision and reports, per
top-level directory, how many upstream files still have a counterpart in the
looplite worktree. A directory whose count is zero is gone; a directory whose
count is not zero is retained and must be covered by the retention list.

Usage: deletion_check.py <looplite-root> [--upstream D:/codes/LoopForge]
"""

import os
import subprocess
import sys

UPSTREAM = 'D:/codes/LoopForge'
REV = '1c48c25293147337c9d8ff9ef1fd6b923140a810'

SKIP_DIRS = {'.git', 'node_modules', '.codegraph', 'dist', 'vendor'}


def upstream_paths(rel):
    """The upstream names a looplite path may have had before the rename."""
    candidates = [rel]
    renamed = '/'.join(
        segment.replace('looplite', 'agentflow').replace('LOOPLITE', 'AGENTFLOW')
        for segment in rel.split('/')
    )
    if renamed != rel:
        candidates.append(renamed)
    return candidates


def upstream_files():
    raw = subprocess.run(['git', '-C', UPSTREAM, 'ls-tree', '-r', '--name-only', '-z', REV],
                         capture_output=True).stdout
    return [p for p in raw.decode('utf-8', 'replace').split('\0') if p]


def looplite_files(root):
    found = []
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = [d for d in dirnames if d not in SKIP_DIRS]
        for name in filenames:
            full = os.path.join(dirpath, name)
            found.append(os.path.relpath(full, root).replace(os.sep, '/'))
    return set(found)


def main():
    root = os.path.abspath(sys.argv[1])
    upstream = sys.argv[sys.argv.index('--upstream') + 1] if '--upstream' in sys.argv else UPSTREAM
    present = looplite_files(root)

    # A looplite path counts as present upstream when one of its upstream names
    # is a file of the upstream tree.
    upstream_set = set(upstream_files())
    survived = []
    for path in sorted(present):
        if any(candidate in upstream_set for candidate in upstream_paths(path)):
            survived.append(path)

    groups = {}
    for path in survived:
        head = path.split('/')[0]
        groups.setdefault(head, []).append(path)

    print(f'upstream_files={len(upstream_set)}')
    print(f'looplite_files={len(present)}')
    print(f'survived_from_upstream={len(survived)}')
    print()
    for head in sorted(groups):
        print(f'{head}: {len(groups[head])} file(s) kept')
        for path in groups[head]:
            print(f'  {path}')
    print()
    gone = sorted({p.split('/')[0] for p in upstream_set} - set(groups))
    print('upstream top-level trees with no survivor (deleted):')
    for head in gone:
        print(f'  {head}')
    return 0


if __name__ == '__main__':
    sys.exit(main())
