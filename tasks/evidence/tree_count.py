"""Count the files and lines of the tree by kind, at a git ref or in the worktree.

The tree net of task A0 is measured with the same script before and after, so
the numbers in the evidence package are reproducible.

Usage:
    tree_count.py --ref d892750
    tree_count.py --worktree
"""

import argparse
import os
import subprocess
import sys

REPO = 'D:/codes/looplite'

# A file counts as Go when it carries the .go suffix.
GO_SUFFIX = '.go'

# A file counts as front end when it carries one of these suffixes.
FRONTEND_SUFFIXES = (
    '.js', '.jsx', '.mjs', '.cjs', '.ts', '.tsx', '.css', '.scss', '.less',
    '.html', '.htm', '.vue', '.svelte', '.astro',
)


def run(args, stdin=None):
    return subprocess.run(args, cwd=REPO, input=stdin, capture_output=True).stdout


def blob_contents(ref, paths):
    """Read every blob of a ref with one git cat-file --batch process.

    The batch mode answers in the order of the requests, so the responses are
    matched to the paths by position.
    """
    request = ''.join(f'{ref}:{path}\n' for path in paths).encode('utf-8')
    raw = run(['git', 'cat-file', '--batch'], stdin=request)
    contents = []
    offset = 0
    while offset < len(raw):
        end = raw.index(b'\n', offset)
        fields = raw[offset:end].decode('utf-8', 'replace').split()
        if len(fields) < 3:
            break
        size = int(fields[2])
        start = end + 1
        contents.append(raw[start:start + size])
        offset = start + size + 1
    return dict(zip(paths, contents))


def tracked_paths(ref):
    if ref is None:
        raw = run(['git', 'ls-files', '-z', '--cached', '--others', '--exclude-standard'])
    else:
        raw = run(['git', 'ls-tree', '-r', '--name-only', '-z', ref])
    return [p for p in raw.decode('utf-8', 'replace').split('\0') if p]


def classify(paths, contents):
    go_files = go_lines = 0
    fe_files = fe_lines = 0
    other_files = 0
    for path in paths:
        data = contents.get(path, b'')
        if not data:
            other_files += 1
            continue
        lines = data.count(b'\n') + (1 if not data.endswith(b'\n') else 0)
        suffix = os.path.splitext(path)[1].lower()
        if suffix == GO_SUFFIX:
            go_files += 1
            go_lines += lines
        elif suffix in FRONTEND_SUFFIXES:
            fe_files += 1
            fe_lines += lines
        else:
            other_files += 1
    return go_files, go_lines, fe_files, fe_lines, other_files


def main():
    parser = argparse.ArgumentParser()
    group = parser.add_mutually_exclusive_group(required=True)
    group.add_argument('--ref')
    group.add_argument('--worktree', action='store_true')
    args = parser.parse_args()

    if args.worktree:
        paths = tracked_paths(None)
        contents = {}
        for path in paths:
            full = os.path.join(REPO, path)
            try:
                with open(full, 'rb') as handle:
                    contents[path] = handle.read()
            except OSError:
                contents[path] = b''
        label = 'worktree'
    else:
        paths = tracked_paths(args.ref)
        contents = blob_contents(args.ref, paths)
        label = f'ref {args.ref}'

    go_files, go_lines, fe_files, fe_lines, other = classify(paths, contents)
    print(f'{label}:')
    print(f'  GO       files={go_files} lines={go_lines}')
    print(f'  FRONTEND files={fe_files} lines={fe_lines}')
    print(f'  OTHER    files={other}')
    print(f'  TOTAL    files={len(paths)}')
    return 0


if __name__ == '__main__':
    sys.exit(main())
