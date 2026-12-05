"""Check that every relative link in the markdown files of the tree resolves.

A broken link in the documentation is a broken link for the reader, so the
check is part of the tree hygiene verification of task A0.

Usage: link_check.py <repo-root>
"""

import os
import re
import sys

# A markdown link target, an image target and a reference definition.
LINK = re.compile(r'!?\[[^\]]*\]\(\s*([^)\s]+)(?:\s+"[^"]*")?\s*\)')
REFERENCE = re.compile(r'^\s*\[[^\]]+\]:\s*(\S+)', re.MULTILINE)

# Targets that point outside the tree or at a service, not at a file.
EXTERNAL = ('http://', 'https://', 'mailto:', '#', 'tel:', 'ftp://', '//')


def main():
    root = os.path.abspath(sys.argv[1] if len(sys.argv) > 1 else '.')
    broken = []
    checked = 0
    for dirpath, dirnames, filenames in os.walk(root):
        dirnames[:] = [d for d in dirnames if d not in {'.git', 'node_modules', '.codegraph'}]
        for name in sorted(filenames):
            if not name.endswith('.md'):
                continue
            path = os.path.join(dirpath, name)
            with open(path, 'r', encoding='utf-8', errors='replace') as handle:
                text = handle.read()
            targets = LINK.findall(text) + REFERENCE.findall(text)
            for target in targets:
                if target.startswith(EXTERNAL):
                    continue
                clean = target.split('#', 1)[0].strip()
                if not clean:
                    continue
                checked += 1
                resolved = os.path.normpath(os.path.join(dirpath, clean))
                if not os.path.exists(resolved):
                    broken.append((os.path.relpath(path, root), target))
    print(f'checked={checked}')
    if broken:
        print(f'broken={len(broken)}')
        for source, target in broken:
            print(f'  {source}: {target}')
        return 1
    print('broken=0')
    return 0


if __name__ == '__main__':
    sys.exit(main())
