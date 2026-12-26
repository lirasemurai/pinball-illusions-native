"""Read Amiga hunk files, as the CD32 version's programs and tables are.

Usage: python3 hunk.py FILE...    lists the hunks
"""
import struct
import sys

CODE, DATA, BSS, RELOC, END = 0x3E9, 0x3EA, 0x3EB, 0x3EC, 0x3F2


def load(path):
    """A list of (data, relocations), these by place: the hunk they point to."""
    with open(path, 'rb') as f:
        d = f.read()

    def long(at):
        return struct.unpack_from('>I', d, at)[0]

    if long(0) != 0x3F3 or long(4):
        raise ValueError('%s is not a hunk file' % path)
    at = 20 + 4 * long(8)
    out = []
    while at < len(d):
        kind = long(at) & 0x3FFFFFFF
        at += 4
        if kind in (CODE, DATA):
            size = 4 * long(at)
            out.append((d[at + 4:at + 4 + size], {}))
            at += 4 + size
        elif kind == BSS:
            out.append((bytes(4 * long(at)), {}))
            at += 4
        elif kind == RELOC:
            while long(at):
                count, target = long(at), long(at + 4)
                at += 8
                for i in range(count):
                    out[-1][1][long(at + 4 * i)] = target
                at += 4 * count
            at += 4
        elif kind != END:
            raise ValueError('hunk %X at %X' % (kind, at - 4))
    return out


if __name__ == '__main__':
    for name in sys.argv[1:]:
        print(name)
        for i, (data, relocs) in enumerate(load(name)):
            print('%4d %8d bytes %6d relocations' % (i, len(data), len(relocs)))
