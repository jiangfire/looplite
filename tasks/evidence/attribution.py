"""List, for every file in the tree, the upstream file it descends from.

The answer is the file list of the import commit restricted to the current
tree: a path that exists upstream (or upstream under the pre-rename command
directory) is upstream-derived, everything else was written for looplite.

Usage: attribution.py <repo-root> [--json]
"""

import json
import os
import subprocess
import sys

UPSTREAM = 'D:/codes/LoopForge'
REV = '1c48c25293147337c9d8ff9ef1fd6b923140a810'
SKIP_DIRS = {'.git', 'node_modules', '.codegraph'}


def upstream_paths(rel):
    candidates = [rel]
    renamed = '/'.join(
        segment.replace('looplite', 'agentflow').replace('LOOPLITE', 'AGENTFLOW')
        for segment in rel.split('/')
    )
    if renamed != rel:
        candidates.append(renamed)
    return candidates


def exists_upstream(rel):
    for candidate in upstream_paths(rel):
        proc = subprocess.run(['git', '-C', UPSTREAM, 'cat-file', '-e', f'{REV}:{candidate}'],
                              capture_output=True)
        if proc.returncode == 0:
            return candidate
    return None


def main():
    root = os.path.abspath(sys.argv[1])
    as_json = '--json' in sys.argv
    rows = []
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = sorted(d for d in dirnames if d not in SKIP_DIRS)
        for name in sorted(filenames):
            rel = os.path.relpath(os.path.join(dirpath, name), root).replace(os.sep, '/')
            origin = exists_upstream(rel)
            rows.append({'path': rel, 'origin': origin or '', 'kind': 'upstream-derived' if origin else 'looplite-native'})
    if as_json:
        print(json.dumps(rows, indent=1, ensure_ascii=False))
        return
    upstream = [r for r in rows if r['kind'] == 'upstream-derived']
    native = [r for r in rows if r['kind'] == 'looplite-native']
    print(f'upstream-derived: {len(upstream)}')
    for row in upstream:
        print(f"  {row['path']}  <-  {row['origin']}")
    print(f'looplite-native: {len(native)}')
    for row in native:
        print(f"  {row['path']}")


if __name__ == '__main__':
    main()
