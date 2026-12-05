"""Compare the looplite working tree against the upstream LoopForge baseline.

The comparison is byte-level, so it has to undo the two differences that are
not real differences:

1. Line endings. The upstream checkout uses CRLF, looplite uses LF. Without
   normalization every file looks like a full-file replacement.
2. The module rename. looplite was forked from upstream as `agentflow`, so the
   rename is restored before the comparison.

A file is a verbatim hit when the restored, normalized bytes equal the
upstream bytes. A file is an equivalent hit when the two differ only in
comments and whitespace.

Usage:
    python upstream_diff.py [--root DIR] [--upstream DIR] [--rev REV] [--json]
"""

import argparse
import json
import os
import re
import subprocess
import sys

DEFAULT_ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
DEFAULT_UPSTREAM = 'D:/codes/LoopForge'
DEFAULT_REV = '1c48c25293147337c9d8ff9ef1fd6b923140a810'

# looplite was forked from upstream under the name `agentflow`. The comparison
# restores the upstream spelling so that the rename alone is never a hit.
RENAMES = [
    ('looplite', 'agentflow'),
    ('LOOPLITE', 'AGENTFLOW'),
    ('LoopLite', 'Agentflow'),
    ('Looplite', 'Agentflow'),
]

SKIP_DIRS = {'.git', 'node_modules', '.codegraph', 'dist', 'vendor'}


def restore_renames(text):
    for local, upstream in RENAMES:
        text = text.replace(local, upstream)
    return text


def normalize(text):
    """Drop comments and collapse whitespace."""
    text = re.sub(r'/\*.*?\*/', ' ', text, flags=re.S)
    text = re.sub(r'//[^\n]*', ' ', text)
    text = re.sub(r'<!--.*?-->', ' ', text, flags=re.S)
    return re.sub(r'\s+', ' ', text).strip()


def upstream_blob(upstream, rev, path):
    proc = subprocess.run(['git', '-C', upstream, 'show', f'{rev}:{path}'],
                          capture_output=True)
    if proc.returncode != 0:
        return None
    return proc.stdout


def upstream_paths(upstream, rev, rel):
    """Candidate upstream paths for a local path.

    The import renamed the command directories (`cmd/agentflow` became
    `cmd/looplite`), so a local path may exist upstream under the pre-rename
    name. Both are checked; the comparison must not lose a file just because
    its directory was renamed.
    """
    candidates = [rel]
    renamed = '/'.join(
        segment.replace('looplite', 'agentflow').replace('LOOPLITE', 'AGENTFLOW')
        for segment in rel.split('/')
    )
    if renamed != rel:
        candidates.append(renamed)
    for candidate in candidates:
        if upstream_blob(upstream, rev, candidate) is not None:
            return candidate
    return None


def walk(root):
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = sorted(d for d in dirnames if d not in SKIP_DIRS)
        for name in sorted(filenames):
            yield os.path.relpath(os.path.join(dirpath, name), root).replace(os.sep, '/')


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--root', default=DEFAULT_ROOT)
    parser.add_argument('--upstream', default=DEFAULT_UPSTREAM)
    parser.add_argument('--rev', default=DEFAULT_REV)
    parser.add_argument('--json', action='store_true')
    args = parser.parse_args()

    root = os.path.abspath(args.root)
    verbatim, equivalent, local_only, checked = [], [], [], 0
    for rel in walk(root):
        local_path = os.path.join(root, rel)
        with open(local_path, 'rb') as handle:
            raw = handle.read()
        blob = upstream_blob(args.upstream, args.rev, rel)
        if blob is None:
            upstream_path = upstream_paths(args.upstream, args.rev, rel)
            if upstream_path is None:
                local_only.append(rel)
                continue
            blob = upstream_blob(args.upstream, args.rev, upstream_path)
        checked += 1
        try:
            text = raw.decode('utf-8')
        except UnicodeDecodeError:
            # Binary asset: compare the bytes as they are.
            if raw == blob:
                verbatim.append(rel)
            continue
        restored = restore_renames(text).replace('\r\n', '\n').encode('utf-8')
        upstream_bytes = blob.replace(b'\r\n', b'\n')
        if restored == upstream_bytes:
            verbatim.append(rel)
            continue
        try:
            upstream_text = upstream_bytes.decode('utf-8')
        except UnicodeDecodeError:
            continue
        if normalize(restored.decode('utf-8')) == normalize(upstream_text):
            equivalent.append(rel)

    if args.json:
        print(json.dumps({
            'rev': args.rev,
            'checked': checked,
            'verbatim_identical': len(verbatim),
            'verbatim_files': verbatim,
            'substantively_equivalent': len(equivalent),
            'equivalent_files': equivalent,
            'not_in_upstream': len(local_only),
        }, ensure_ascii=False, indent=2))
        return 0 if not verbatim and not equivalent else 1

    print(f'baseline_rev={args.rev}')
    print(f'checked={checked}')
    print(f'verbatim_identical={len(verbatim)}')
    for rel in verbatim:
        print('  VERBATIM', rel)
    print(f'substantively_equivalent={len(equivalent)}')
    for rel in equivalent:
        print('  EQUIV', rel)
    print(f'not_in_upstream={len(local_only)}')
    return 0 if not verbatim and not equivalent else 1


if __name__ == '__main__':
    sys.exit(main())
