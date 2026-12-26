"""Find where the DOS version's data lie in the files of an Amiga version, and
write that down for internal/amiga.

Usage: python3 amiga_layout.py GAME AMIGA OUTDIR

GAME is the unpacked DOS game of the CD (tools/pmax.py), AMIGA the files of the
CD32 disc or of the four floppy disks. It may also be the ILLUSION.386 of the
DOS floppy version, whose other files are those of the CD: that writes only
OUTDIR/program.txt. Writes OUTDIR/table1.txt to table3.txt, program.txt and font.txt. Needs numpy and
capstone.

Both versions come from the same 68000 source, so nearly all data of the DOS
version are in the Amiga's files too, with their bytes in another order. A
layout says what to copy from where, and in which order:

    size N          bytes of the DOS file
    @D SOURCE S     go on at D in the DOS file and at S in the source
    @D              the same without a source, for what only DOS has
    bN wN lN        copy N bytes: as they are, words, long words
    p               a pointer into the table's data
    =HEX            these bytes instead
    rN              a pointer to N instead
    .N              leave out N bytes
    nN A            the display's animation N lies at A in its hunk

Numbers are hexadecimal. Sources are the hunks of the table's file (0 to 8),
or of main.bin (m0 to m11) and menudata.bin (n0 to n4). The code of the DOS
version is left out: the port has its own.
"""
import os
import re
import struct
import sys

import numpy as np

import dis32
import hunk

SEED = 8        # bytes that must agree to look closer
SHORTEST = 10   # run that is taken without a neighbour
DATA = 4        # the hunk with a table's data
FIRST = 0x189C  # where its records begin; before them are the angles
HEADER = 45     # pointers that a module begins with

# Where the DOS version shows another animation than the Amiga's.
OTHER_ANIMATIONS = {'2': [(60, 0x46174)]}

# Parts of ILLUSION.386 that only DOS has and the port does without: texts,
# names of memory blocks, code that dis32 does not know, the intro's timing.
# internal/amiga makes the pages of the menu itself.
UNUSED = [
    (0x4A, 0x7B4), (0x7CA, 0x8AC), (0x974, 0x1250), (0x1AE0, 0x282B), (0x433E, 0x4420),
    (0x46AF, 0x4A1B), (0x4BDF, 0x4E87), (0x4EC3, 0x4ECA), (0x4F06, 0x4F0C), (0x4F49, 0x4F52),
    (0x4F92, 0x4FA3), (0x5DE3, 0x5E21), (0x613A, 0x75C2), (0x773D, 0x7850), (0x7ABC, 0x80CA), (0x80DA, 0x8118),
    (0x9043, 0x98A8), (0x98C8, 0x98D5), (0x996F, 0x9C4E), (0xAD2B, 0xB13E), (0xB16E, 0xB19B),
    (0xB1D7, 0xB2C0), (0xB3FC, 0xBA83), (0x101D8, 0x1023A), (0x15172, 0x15280),
    (0x26EF0, 0x26EF7), (0x26F45, 0x26F4C), (0x26F9A, 0x26FA1), (0x26FEF, 0x26FF6),
    (0x27040, 0x27046), (0x270BE, 0x27250), (0x278DF, 0x2791F), (0x2799F, 0x279B0),
    (0x28C81, 0x28CE1), (0x28D6B, 0x28E29), (0x31807, 0x3290F), (0x32924, 0x32DE3),
    (0x331B6, 0x35E37), (0x43E5E, 0x44B8C), (0x456DE, 0x46480)]

# The code that draws the balls (internal/amiga/program.go).
BALLS, BALL_SIZE = 0x26957, 0xE80

# In the DOS floppy version too internal/amiga makes the menu's pages with the
# tables, the list of the intro's events (both are in UNUSED) and the white inks.
# Behind the menu's swings is a text that is not read.
MADE_WHITE = 0x8A3C, 0x8D3C
OLD_TEXT = 0x5589, 0x55E3

# The same of a table: names of files for the compiler of the game's data, and
# code that prints numbers.
UNUSED_NAMES = rb'data\\s00\d\\(?i:mod@|special/|ball|masks\\mm)[\w@.]*|[^\0]{0,16}\xcd\xfd'

# Texts that are not true of the Amiga's version. The length stays.
# {} is the version.
TEXTS = [(b'PC VERSION BY', b'{}'), (b'FRONTLINE DESIGN', b'    VERSION     ')]


def swapped(b, n):
    b = b[:len(b) // n * n]
    return np.frombuffer(b, '<u%d' % n).byteswap().tobytes() if n > 1 else b


class Layout:
    """What is known about one DOS file."""

    def __init__(self, path, sources):
        hints = os.path.join(os.path.dirname(__file__), '..', 'hints',
                             os.path.basename(path).upper() + '.hints')
        image = dis32.Image(path)
        dis32.find(image, dis32.read_hints(hints if os.path.exists(hints) else os.devnull))
        self.start(image.img, image.pointers or set(), sources)
        for a, i in image.insns.items():
            self.code[a:a + i.size] = True

    @classmethod
    def plain(cls, path, sources):
        """The same for a file without code."""
        self = cls.__new__(cls)
        with open(path, 'rb') as f:
            self.start(f.read(), set(), sources)
        return self

    def start(self, dos, pointers, sources):
        self.dos, self.pointers, self.sources = dos, pointers, sources
        self.done = np.zeros(len(dos) + 8, bool)
        self.code = np.zeros(len(dos) + 8, bool)
        self.copies = []    # (place, size, order, source, place there)
        self.moved = {}     # where the bytes of the table's data went

    def wanted(self, at):
        return self.dos[at] and not self.done[at] and not self.code[at]

    def copy(self, at, size, order, source, there):
        self.copies.append((at, size, order, source, there))
        self.done[at:at + size] = True
        if source == str(DATA):
            for k in range(size):
                self.moved.setdefault(there + k, at + k)

    def search(self):
        """Copies long runs from anywhere."""
        views, seeds = [], {}
        for name, (data, _) in self.sources.items():
            for order, n in (('b', 1), ('w', 2), ('l', 4)):
                for phase in (0, 2)[:n // 2 or 1]:
                    view = swapped(data[phase:], n)
                    for p in range(0, len(view) - SEED, n):
                        s = view[p:p + SEED]
                        if len(set(s)) > 2:
                            seeds.setdefault(s, []).append((len(views), p))
                    views.append((name, order, n, phase, view))
        at = 0
        while at < len(self.dos) - SEED:
            best = (0,)
            for back in range(4) if self.wanted(at) else ():
                start = at - back
                for no, p in seeds.get(self.dos[start:start + SEED], ())[:300]:
                    name, order, n, phase, view = views[no]
                    size = 0
                    while (p + size < len(view) and start + size < len(self.dos)
                           and view[p + size] == self.dos[start + size]
                           and not self.done[start + size]     # code is never the same
                           and start + size not in self.pointers):
                        size += 1
                    size -= size % n
                    if size > best[0]:
                        best = (size, start, order, name, p + phase)
            if best[0] >= SHORTEST:
                size, start, order, name, there = best
                self.copy(start, size, order, name, there)
                at = start + size
            else:
                at += 1

    def follow(self, near):
        """Goes through the table's data in step with the DOS version, whose
        code between them is longer. near are distances where more may lie."""
        data, relocs = self.sources[str(DATA)]
        for start, end, shift, misses in self.steps(data, relocs, near):
            if misses * 8 > end - start:
                continue    # code
            there = start
            while there < end:
                at = there + shift
                if at >= len(self.dos):
                    break
                if relocs.get(there) == DATA and at in self.pointers and not self.done[at:at + 4].any():
                    self.copy(at, 4, 'p', str(DATA), there)
                    there += 4
                    continue
                size, order = max((self.run(data, relocs, there, end, at, n), order)
                                  for order, n in (('l', 4), ('w', 2), ('b', 1)))
                if size > 1:
                    self.copy(at, size, order, str(DATA), there)
                there += max(size, 1)

    def run(self, data, relocs, there, end, at, n):
        size = 0
        while there + size + n <= end and at + size + n <= len(self.dos):
            places = range(size, size + n)
            if any(self.done[at + k] or self.code[at + k] or there + k in relocs
                   or at + k in self.pointers for k in places):
                break
            if data[there + size:there + size + n][::-1 if n > 1 else 1] != self.dos[at + size:at + size + n]:
                break
            size += n
        return size

    def steps(self, data, relocs, near):
        """The most likely distances between the two, as (from, to, distance,
        words that differ)."""
        words = len(data) // 2
        ours = np.frombuffer(data, 'u1').reshape(-1, 2).astype('i4')
        after = np.vstack([ours[1:], [[-1, -1]]])
        dos = np.concatenate([np.frombuffer(self.dos, 'u1').astype('i4'), np.full(9, -9)])
        ours_p, dos_p = np.zeros(words, bool), np.zeros(len(dos), bool)
        ours_p[[p // 2 for p in relocs]] = True
        dos_p[list(self.pointers)] = True

        def same(shift):
            at = np.arange(words) * 2 + shift
            inside = (at >= 2) & (at < len(self.dos) - 4)
            at = np.where(inside, at, len(self.dos) + 2)
            a, b, c, d = (dos[at + k] for k in range(4))
            equal = (ours[:, 0] == a) & (ours[:, 1] == b) | (ours[:, 0] == b) & (ours[:, 1] == a)
            long = (ours[:, 0] == d) & (ours[:, 1] == c) & (after[:, 0] == b) & (after[:, 1] == a)
            both, one = ours_p & dos_p[at], ours_p ^ dos_p[at]
            for x in (long, both, one):
                x[1:] |= x[:-1].copy()
            return ((equal | long) & ~one | both) & inside

        shifts = sorted(set(range(0xC00, 0x1900)) | {n + k for n in near for k in range(-150, 151)})
        table = np.stack([same(s) for s in shifts])
        score, came = np.zeros(len(shifts)), []
        for i in range(FIRST // 2, words):    # Viterbi; a new distance costs 12
            best = score.argmax()
            change = score < score[best] - 12
            came.append(np.where(change, best, -1))
            score = np.where(change, score[best] - 12, score) + np.where(table[:, i], 1, -3)
        out, k = [], score.argmax()
        for i in range(words - 1, FIRST // 2 - 1, -1):
            miss = int(not table[k, i])
            if out and out[-1][2] == shifts[k]:
                out[-1][0], out[-1][3] = 2 * i, out[-1][3] + miss
            else:
                out.append([2 * i, 2 * i + 2, shifts[k], miss])
            if came[i - FIRST // 2][k] >= 0:
                k = came[i - FIRST // 2][k]
        return out[::-1]

    def tokens(self, skip):
        """All parts by place: (place, size, text, source, place there)."""
        for at, size, order, source, there in self.copies:
            text = '%s%X' % (order, size)
            if order == 'p':
                text = 'p'
                target = struct.unpack_from('>I', self.sources[source][0], there)[0]
                want = struct.unpack_from('<I', self.dos, at)[0]
                if self.moved.get(target) != want:
                    text = 'r%X' % want
            yield at, size, text, source, there
        at = 0
        while at < len(self.dos):
            if at in self.pointers and not self.done[at] and not self.code[at]:
                yield at, 4, 'r%X' % struct.unpack_from('<I', self.dos, at)[0], None, 0
                at += 4
            elif self.wanted(at) and not skip(at):
                end = at + 1
                for k in range(at + 1, len(self.dos)):    # zeros between them too
                    if (k - end >= 4 or k in self.pointers or self.done[k] or self.code[k]):
                        break
                    if self.wanted(k) and not skip(k):
                        end = k + 1
                yield at, end - at, '=' + self.dos[at:end].hex(), None, 0
                at = end
            else:
                at += 1

    def write(self, path, skip=lambda at: False, more=()):
        lines, line = ['size %X' % len(self.dos)], ''
        place = source = there = None
        for at, size, text, name, where in sorted(self.tokens(skip)):
            gap = at - place if place is not None else -1
            if not 0 <= gap < 16 or name and (name != source or where != there + gap):
                lines.append(line)
                line = '@%X' % at
                source = name
                if name:
                    line += ' %s %X' % (name, where)
            elif gap:
                line += ' .%X' % gap
            if len(line) > 100:
                lines.append(line)
                line = ''
            line = (line + ' ' + text).strip()
            place = at + size
            if name:
                there = where + size
            elif source:
                there += gap + size
        lines.append(line)
        lines.extend(more)
        with open(path, 'w') as f:
            f.write('\n'.join(l for l in lines if l) + '\n')
        literal = sum(1 for at, size, text, *_ in self.tokens(skip) if text[0] == '=' for _ in range(size))
        print('%s: %d bytes, %d of them only in the DOS version' % (path, len(self.dos), literal))


def dos_animations(d):
    """Pictures of the display's animations, by number (docs/program.md)."""
    for no in range(1, struct.unpack_from('<I', d)[0]):
        at = struct.unpack_from('<I', d, 4 * no)[0]
        width, height, count = struct.unpack_from('<3H', d, at)
        at += 6
        now, pictures = bytearray(width * height), []
        for _ in range(count):
            for y in range(height):
                x = 0
                while x < width:
                    if d[at] > 4:
                        x += d[at] - 4
                    else:
                        now[y * width + x] = d[at]
                        x += 1
                    at += 1
            pictures.append(bytes(now))
        if pictures:
            yield no, (width, height), pictures


def amiga_animation(d, at):
    """The same of the one at at, or None if there is none. internal/amiga has
    the form."""
    width, height, count = struct.unpack_from('>3H', d, at + 0x16)
    row, at = width // 4, at + 0x1C
    if not (16 <= width <= 160 and width % 16 == 0 and 8 <= height <= 16 and 0 < count < 200):
        return None
    now, pictures = bytearray(d[at:at + 2 * row * height]), []
    at += len(now)
    shifts = np.array([7, 5, 3, 1])
    try:
        for n in range(count):
            for y in range(2 * height) if n else ():
                x = 0
                while x < row:
                    k, at = d[at], at + 1
                    to = (y * row) + x
                    if k == 0:
                        k = d[at]
                        now[to:to + k] = d[at + 1:at + 2] * k
                        at += 2
                    elif k > 0x7F:
                        k &= 0x7F
                        now[to:to + k] = d[at:at + k]
                        at += k
                    if k == 0:
                        return None
                    x += k
                if x != row:
                    return None
            one, two = (p[:, None] >> shifts & 1 for p in np.frombuffer(bytes(now), 'u1').reshape(2, -1))
            pictures.append(np.array([0, 3, 1, 2], 'u1')[one | two << 1].tobytes())
    except (IndexError, ValueError):
        return None
    return (width, height), pictures


def animations(dos, amiga):
    """Tokens that say where the animations of the DOS version are."""
    places = {}
    for at in range(0, len(amiga) - 0x1C, 2):
        a = amiga_animation(amiga, at)
        if a:
            places.setdefault((a[0], tuple(a[1])), at)
    for no, size, pictures in dos_animations(dos):
        at = places.get((size, tuple(pictures)))
        if at is not None:
            yield 'n%X %X' % (no, at)


def hunks(path, prefix=''):
    return {prefix + str(i): (bytes(data), relocs)
            for i, (data, relocs) in enumerate(hunk.load(path))}


def dos_floppy(game, program, out):
    header = 0x24
    with open(program, 'rb') as f:
        layout = Layout(os.path.join(game, 'ILLUSION.386'), {'f0': (f.read()[header:], {})})
    # The port takes the picture of a table's ball from the code that draws it.
    for table in range(3):
        at = struct.unpack_from('<I', layout.dos, BALLS + 4 * table)[0]
        layout.code[at:at + BALL_SIZE] = False
    layout.search()
    unused = UNUSED + [MADE_WHITE, OLD_TEXT]
    layout.write(os.path.join(out, 'program.txt'), lambda at: any(a <= at < b for a, b in unused))


def main():
    game, amiga, out = sys.argv[1:]
    os.makedirs(out, exist_ok=True)
    if os.path.isfile(amiga):
        return dos_floppy(game, amiga, out)
    with open(os.path.join(amiga, 'main.bin'), 'rb') as f:
        version = b'    AMIGA    ' if f.read(4) == hunk.PACKED else b' AMIGA CD32  '
    which = os.environ.get('ONLY', '123p')
    for n in '123':
        if n not in which:
            continue
        sources = hunks(os.path.join(amiga, 'Table00%s.bin' % n))
        layout = Layout(os.path.join(game, 'SOURCE', 'T00%s.BPC' % n), sources)
        near = [struct.unpack_from('<I', layout.dos, 4 * k)[0]
                - struct.unpack_from('>I', sources['0'][0], 4 * k)[0] for k in (31, 34, 35, 36, 37)]
        for old, new in TEXTS:
            layout.dos = layout.dos.replace(old, new.replace(b'{}', version))
        unused = [m.span() for m in re.finditer(UNUSED_NAMES, layout.dos, re.S)]
        layout.follow(near)
        layout.search()
        with open(os.path.join(game, 'DATA', 'S00' + n, 'ANIMS', 'ALLANIMS.MGL'), 'rb') as f:
            more = list(animations(f.read(), sources['5'][0]))
        more += ['n%X %X' % pair for pair in OTHER_ANIMATIONS.get(n, ())]
        layout.write(os.path.join(out, 'table%s.txt' % n),
                     lambda at: any(a <= at < b for a, b in unused), more)
    if 'p' in which:
        sources = hunks(os.path.join(amiga, 'main.bin'), 'm')
        sources.update(hunks(os.path.join(amiga, 'menudata.bin'), 'n'))
        layout = Layout(os.path.join(game, 'ILLUSION.386'), sources)
        layout.search()
        layout.write(os.path.join(out, 'program.txt'),
                     lambda at: any(a <= at < b for a, b in UNUSED))
        layout = Layout.plain(os.path.join(game, 'CHOOSER', 'TINYFONT.FNT'), sources)
        layout.search()
        layout.write(os.path.join(out, 'font.txt'))


if __name__ == '__main__':
    main()
