"""List the direct internal dependencies of every Go package in the tree.

Used for the A0 acceptance check "保留闭包自洽": every direct internal
dependency of a retained package has to be inside the retained set.

Usage: closure_table.py <repo-root> [--json]
"""

import json
import os
import re
import sys

MODULE = 'looplite'
IMPORT_BLOCK = re.compile(r'^import\s*\((.*?)^\)', re.S | re.M)
IMPORT_LINE = re.compile(r'^import\s+(?:[\w.]+\s+)?"([^"]+)"', re.M)
IMPORT_SPEC = re.compile(r'^\s*(?:[\w.]+\s+)?"([^"]+)"', re.M)


def go_packages(root):
    packages = {}
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = [d for d in dirnames if d not in {'.git', 'node_modules', '.codegraph'}]
        gos = [f for f in filenames if f.endswith('.go')]
        if not gos:
            continue
        rel = os.path.relpath(dirpath, root).replace(os.sep, '/')
        packages[rel] = sorted(gos)
    return packages


def imports_of(path):
    with open(path, 'r', encoding='utf-8', errors='replace') as handle:
        src = handle.read()
    found = set()
    for block in IMPORT_BLOCK.findall(src):
        found.update(IMPORT_SPEC.findall(block))
    found.update(IMPORT_LINE.findall(src))
    return sorted(i for i in found if i.startswith(MODULE + '/'))


def main():
    root = os.path.abspath(sys.argv[1])
    as_json = '--json' in sys.argv
    packages = go_packages(root)
    result = {}
    for pkg, files in sorted(packages.items()):
        deps = set()
        for name in files:
            for imp in imports_of(os.path.join(root, pkg, name)):
                deps.add(imp[len(MODULE) + 1:])
        result[pkg] = sorted(deps)
    if as_json:
        print(json.dumps(result, indent=1, ensure_ascii=False))
        return
    for pkg, deps in result.items():
        print(f'{pkg}')
        for dep in deps:
            print(f'    -> {dep}')


if __name__ == '__main__':
    main()
