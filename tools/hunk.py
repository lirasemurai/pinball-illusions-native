"""Read Amiga hunk files, as the CD32 version's programs and tables are, and the
packed form of them on the floppy disks (internal/amiga/hunk.go has the form).

Usage: python3 hunk.py FILE...    lists the hunks
"""
import struct
import sys

CODE, DATA, BSS, RELOC, END = 0x3E9, 0x3EA, 0x3EB, 0x3EC, 0x3F2
PACKED = b'TSL!'  # begins the floppy version's form


def explode(d):
    """Unpacks what the File Imploder made (internal/amiga/implode.go)."""
    size, end = struct.unpack_from('>II', d, 4)
    tail = d[end:]
    data = bytearray(tail[8:12] + tail[4:8] + tail[0:4] + d[12:end])
    if not tail[16] & 0x80:
        data.pop()
    run, bits_left = struct.unpack_from('>I', tail, 12)[0], tail[17]
    offsets = struct.unpack_from('>8H', tail, 18)
    out = bytearray()   # backwards

    def bit():
        nonlocal bits_left
        b, bits_left = bits_left >> 7, bits_left << 1 & 0xFF
        if not bits_left:
            n = data.pop()
            b, bits_left = n >> 7, n << 1 & 0xFF | b
        return b

    def bits(n):
        v = 0
        for _ in range(n):
            v = v << 1 | bit()
        return v

    while True:
        for _ in range(run):
            out.append(data.pop())
        if len(out) >= size:
            return bytes(out[::-1])
        length = 2
        while length < 6 and bit():
            length += 1
        kind = min(length - 2, 3)
        if length == 6:
            length = data.pop() if bit() else 6 + bits(3)
        c = 1 + bit() if bit() else 0
        run = ((0,) * 4, (2,) * 4, (6, 10, 10, 18))[c][kind]
        run += bits(((1, 1, 1, 1), (2, 3, 3, 4), (4, 5, 7, 14))[c][kind])
        c = 1 + bit() if bit() else 0
        back = 1 + (offsets[4 * (c - 1) + kind] if c else 0) + bits(tail[34 + 4 * c + kind])
        for _ in range(length):
            out.append(out[-back])


def relocations(d, at):
    """The list at at, and the place behind it."""
    out = {}
    while True:
        count = struct.unpack_from('>I', d, at)[0]
        at += 4
        if not count:
            return out, at
        target, *places = struct.unpack_from('>%dI' % (count + 1), d, at)
        out.update((p, target) for p in places)
        at += 4 * count + 4


def load_packed(d):
    count = struct.unpack_from('>H', d, 4)[0]
    at = 6 + 8 * count
    out = []
    for i in range(count):
        kind, size = struct.unpack_from('>II', d, 6 + 8 * i)
        if kind & 0x10000:
            out.append((bytes(size), {}))
            continue
        part = explode(d[at:])
        at += struct.unpack_from('>I', d, at + 8)[0] + 50
        end = 4 + struct.unpack_from('>I', part)[0]
        out.append((part[4:end], relocations(part, end)[0]))
    return out


def load(path):
    """A list of (data, relocations), these by place: the hunk they point to."""
    with open(path, 'rb') as f:
        d = f.read()
    if d[:4] == PACKED:
        return load_packed(d)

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
            places, at = relocations(d, at)
            out[-1][1].update(places)
        elif kind != END:
            raise ValueError('hunk %X at %X' % (kind, at - 4))
    return out


if __name__ == '__main__':
    for name in sys.argv[1:]:
        print(name)
        for i, (data, relocs) in enumerate(load(name)):
            print('%4d %8d bytes %6d relocations' % (i, len(data), len(relocs)))
