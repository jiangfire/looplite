"""Content-addressed upstream check: does ANY upstream blob's content survive
under ANY looplite path?

The acceptance-5 script compares by path. A file that upstream shipped at
internal/repo/runs.go and looplite kept at internal/repo/pagination.go would
be reported as 'not_in_upstream' by path comparison while still being a
verbatim copy. This check closes that hole: it compares content, not paths.
"""
import os
import re
import subprocess
import sys

LOOPLITE = 'D:/codes/looplite'
UPSTREAM = 'D:/codes/LoopForge'
REV = '1c48c25293147337c9d8ff9ef1fd6b923140a810'
SKIP_DIRS = {'.git', 'node_modules', '.codegraph', 'dist', 'vendor'}

RENAMES = [
    ('looplite', 'agentflow'),
    ('LOOPLITE', 'AGENTFLOW'),
    ('LoopLite', 'Agentflow'),
    ('Looplite', 'Agentflow'),
]


def restore(text):
    for a, b in RENAMES:
        text = text.replace(a, b)
    return text


def normalize(text):
    text = re.sub(r'/\*.*?\*/', ' ', text, flags=re.S)
    text = re.sub(r'//[^\n]*', ' ', text)
    text = re.sub(r'<!--.*?-->', ' ', text, flags=re.S)
    return re.sub(r'\s+', ' ', text).strip()


def looplite_files():
    out = []
    for dirpath, dirnames, filenames in os.walk(LOOPLITE):
        dirnames[:] = [d for d in dirnames if d not in SKIP_DIRS]
        for name in filenames:
            p = os.path.join(dirpath, name)
            rel = os.path.relpath(p, LOOPLITE).replace(os.sep, '/')
            out.append((rel, p))
    return out


def upstream_blobs():
    """Every file of the upstream baseline revision, with its bytes.

    The blobs are read with one batched git call: asking git for one file at
    a time takes minutes over the four thousand upstream files.
    """
    paths = [p for p in upstream_paths() if p.strip()]
    request = ''.join(f'{REV}:{p}\n' for p in paths).encode('utf-8')
    raw = subprocess.run(
        ['git', '-C', UPSTREAM, 'cat-file', '--batch'],
        input=request, capture_output=True).stdout
    blobs = []
    offset = 0
    while offset < len(raw):
        end = raw.index(b'\n', offset)
        fields = raw[offset:end].decode('utf-8', 'replace').split()
        if len(fields) < 3:
            break
        size = int(fields[2])
        start = end + 1
        blobs.append((paths[len(blobs)], raw[start:start + size]))
        offset = start + size + 1
    return blobs


def upstream_paths():
    return subprocess.run(
        ['git', '-C', UPSTREAM, 'ls-tree', '-r', '--name-only', REV],
        capture_output=True).stdout.decode('utf-8', 'replace').split('\n')


def main():
    lf = looplite_files()
    print(f'looplite files scanned: {len(lf)}')

    # Build normalized content index for looplite tree.
    lf_index = {}
    for rel, path in lf:
        raw = open(path, 'rb').read()
        try:
            text = raw.decode('utf-8')
        except UnicodeDecodeError:
            lf_index.setdefault(('BIN', raw), []).append(rel)
            continue
        norm = normalize(restore(text).replace('\r\n', '\n'))
        if norm:
            lf_index.setdefault(('TXT', norm), []).append(rel)

    # exact-byte index: restored+CRLF-normalized bytes -> looplite path
    byte_index = {}
    for rel, path in lf:
        raw = open(path, 'rb').read()
        try:
            t = raw.decode('utf-8')
        except UnicodeDecodeError:
            continue
        key = restore(t).replace('\r\n', '\n').encode('utf-8')
        byte_index.setdefault(key, []).append(rel)

    ub = upstream_blobs()
    print(f'upstream blobs scanned: {len(ub)}')

    verbatim_hits = []
    equiv_hits = []
    binary_hits = []
    for path, blob in ub:
        if not blob:
            continue
        try:
            utext = blob.decode('utf-8')
        except UnicodeDecodeError:
            key = ('BIN', blob)
            if key in lf_index:
                binary_hits.append((path, lf_index[key]))
            continue
        unorm = normalize(utext.replace('\r\n', '\n'))
        if not unorm:
            continue
        key = blob.replace(b'\r\n', b'\n')
        if key in byte_index:
            verbatim_hits.append((path, byte_index[key]))
            continue
        if ('TXT', unorm) in lf_index:
            equiv_hits.append((path, lf_index[('TXT', unorm)]))

    print()
    print(f'VERBATIM (byte-identical, any path): {len(verbatim_hits)}')
    for p, l in verbatim_hits:
        print(f'   {p}\n     -> {l}')
    print(f'EQUIVALENT (comment/whitespace-only, any path): {len(equiv_hits)}')
    for p, ls in equiv_hits:
        print(f'   {p}\n     -> {ls}')
    print(f'BINARY identical: {len(binary_hits)}')
    for p, ls in binary_hits:
        print(f'   {p} -> {ls}')
    return 0 if not verbatim_hits and not equiv_hits else 1


if __name__ == '__main__':
    sys.exit(main())
