"""Compare the looplite tree against the upstream tree by content, not by path.

The path-based check (`upstream_diff.py`) misses a file that upstream keeps
under one name and looplite keeps under another. This script closes that hole:
it takes every blob of the upstream baseline revision and looks for the same
bytes anywhere in the looplite tree.

Two modes:

- `tree` (default): the files of the looplite worktree. This is the check for
  acceptance 5 of task A0 — the working tree must hold no upstream bytes.
- `history`: every blob reachable in the looplite repository, whatever path it
  had. This is the check for acceptance 1 of task A4 — the history must hold
  no upstream bytes either.

Both modes report two kinds of match: the raw bytes, and the bytes after the
line endings are normalized (upstream is CRLF, looplite is LF, so a file that
was only re-saved would otherwise look different).

Usage:
    content_match.py --root D:/codes/looplite
    content_match.py --root D:/codes/looplite --mode history
"""

import argparse
import hashlib
import os
import subprocess
import sys

UPSTREAM = 'D:/codes/LoopForge'
REV = '1c48c25293147337c9d8ff9ef1fd6b923140a810'

SKIP_DIRS = {'.git', 'node_modules', '.codegraph', 'dist', 'vendor'}


def git(repo, args, stdin=None):
    return subprocess.run(['git', '-C', repo] + args, input=stdin, capture_output=True).stdout


def blob_id(content):
    """The git blob id of a byte string."""
    header = f'blob {len(content)}\0'.encode('utf-8')
    return hashlib.sha1(header + content).hexdigest()


def normalized_id(content):
    """The blob id of the content after the line endings are normalized."""
    return blob_id(content.replace(b'\r\n', b'\n'))


def upstream_blobs(upstream, rev):
    """Map the blob id of every upstream file to the paths that hold it."""
    raw = git(upstream, ['ls-tree', '-r', rev]).decode('utf-8', 'replace')
    blobs = {}
    for line in raw.splitlines():
        if not line.strip():
            continue
        meta, path = line.split('\t', 1)
        fields = meta.split()
        if len(fields) < 3 or fields[1] != 'blob':
            continue
        blobs.setdefault(fields[2], []).append(path)
    return blobs


def upstream_normalized_blobs(upstream, rev):
    """The same map, but keyed by the blob id of the normalized content."""
    paths = [p for p in upstream_paths(upstream, rev)]
    request = ''.join(f'{rev}:{p}\n' for p in paths).encode('utf-8')
    raw = git(upstream, ['cat-file', '--batch'], stdin=request)
    contents, offset = [], 0
    while offset < len(raw):
        end = raw.index(b'\n', offset)
        fields = raw[offset:end].decode('utf-8', 'replace').split()
        if len(fields) < 3:
            break
        size = int(fields[2])
        start = end + 1
        contents.append(raw[start:start + size])
        offset = start + size + 1
    blobs = {}
    for path, content in zip(paths, contents):
        blobs.setdefault(normalized_id(content), []).append(path)
    return blobs


def upstream_paths(upstream, rev):
    raw = git(upstream, ['ls-tree', '-r', '--name-only', rev]).decode('utf-8', 'replace')
    return [line for line in raw.splitlines() if line]


def tree_files(root):
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = [d for d in dirnames if d not in SKIP_DIRS]
        for name in sorted(filenames):
            full = os.path.join(dirpath, name)
            yield os.path.relpath(full, root).replace(os.sep, '/'), full


def history_blobs(root):
    """Every blob reachable in the repository, with the paths it was seen at."""
    raw = git(root, ['rev-list', '--objects', '--all']).decode('utf-8', 'replace')
    entries = []
    for line in raw.splitlines():
        if not line.strip():
            continue
        parts = line.split(' ', 1)
        entries.append((parts[0], parts[1] if len(parts) > 1 else ''))
    request = ''.join(f'{sha}\n' for sha, _ in entries).encode('utf-8')
    out = git(root, ['cat-file', '--batch'], stdin=request)
    contents, offset = [], 0
    while offset < len(out):
        end = out.index(b'\n', offset)
        fields = out[offset:end].decode('utf-8', 'replace').split()
        if len(fields) < 3:
            break
        size = int(fields[2])
        start = end + 1
        contents.append(out[start:start + size])
        offset = start + size + 1
    blobs = []
    for (sha, path), content in zip(entries, contents):
        blobs.append((sha, path, content))
    return blobs


def report(label, pairs, upstream_map):
    hits = []
    for local, content in pairs:
        for candidate, paths in (
            (blob_id(content), upstream_map),
            (normalized_id(content), upstream_map),
        ):
            if candidate in paths:
                hits.append((local, paths[candidate], candidate == blob_id(content)))
                break
    print(f'{label}: {len(hits)} file(s) with upstream bytes')
    for local, paths, raw in hits:
        kind = 'verbatim' if raw else 'equal-after-line-ending-normalization'
        print(f'  {local}  <->  {", ".join(paths)}  [{kind}]')
    return hits


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--root', default='D:/codes/looplite')
    parser.add_argument('--upstream', default=UPSTREAM)
    parser.add_argument('--rev', default=REV)
    parser.add_argument('--mode', choices=['tree', 'history'], default='tree')
    args = parser.parse_args()

    root = os.path.abspath(args.root)
    upstream = args.upstream

    upstream_raw = upstream_blobs(upstream, args.rev)
    upstream_norm = upstream_normalized_blobs(upstream, args.rev)
    combined = dict(upstream_raw)
    for key, paths in upstream_norm.items():
        combined.setdefault(key, paths)

    print(f'mode={args.mode}')
    print(f'upstream_rev={args.rev}')
    print(f'upstream_files={sum(len(p) for p in upstream_raw.values())}')

    if args.mode == 'tree':
        pairs = []
        for rel, full in tree_files(root):
            with open(full, 'rb') as handle:
                pairs.append((rel, handle.read()))
        hits = report('looplite_tree_files', pairs, combined)
    else:
        blobs = history_blobs(root)
        pairs = []
        for sha, path, content in blobs:
            label = path or sha
            pairs.append((f'{label} ({sha[:10]})', content))
        hits = report('looplite_history_blobs', pairs, combined)

    print(f'verbatim_identical={sum(1 for _, _, raw in hits if raw)}')
    print(f'equal_after_normalization={sum(1 for _, _, raw in hits if not raw)}')
    return 1 if hits else 0


if __name__ == '__main__':
    sys.exit(main())
