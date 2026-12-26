# The Amiga versions

The Amiga version came first; the DOS version is a translation of its 68000
source. The port can import the files of the CD32 disc or of the four floppy
disks and plays them as it plays those of DOS: `internal/amiga` makes the DOS
version's files of them, and the rest of the port does not know the difference.
No Amiga code runs.

Of the CD32 version choose the disc image (the `.cue`, or the `.bin` of track 1),
its folder, or a folder with the files of the disc. Of the floppy version choose
the folder with the images of all four disks, in the ADF or IPF format, one of
these images, or a folder with the files of all disks. On Android always choose
the folder.

## What is different

- There are three tables: The Vikings are only in the DOS version on CD.
- The intro is the Amiga's: the same animations with pictures in more colours,
  and at the end the names of the makers instead of a text that scrolls. The
  credits are the Amiga's too.
- The disc has 38 audio tracks: those of the three tables, with the numbers that
  they have on the DOS disc, and the menu's as the last one, 39.
- The maps of where a ball touches something differ in a few places on the
  ramps, mostly on Extreme Sports, so a ball can take another way there.
- The rules, the physics, the options and the keys are those of the DOS version.

With the maps of the DOS version put in, every frame of a game is the same as
there: `TestPlay` in `internal/amiga` plays 8000 frames on each table.

The floppy version has the same tables, pictures, music and maps as the CD32's.
It has no audio tracks, so all music comes from the modules. The port knows two
releases of it, 1.5 and 1.6; the CD32's is 1.7. They differ in the programs and
in where things lie. Small corrections of the rules between them are not kept:
the port plays all of them by the rules of the DOS version.

## The DOS version on floppy disks

It is one `ILLUSION.EXE`, packed like the CD's, and the import takes it in the
same way. It has three tables too. All of its other files are those of the CD, but its
`ILLUSION.386` is an older one with its data in other places.
`FromDOSFloppy` in `internal/amiga` puts them where the CD's program has them, by
the list `internal/amiga/layout/dos/program.txt`:

    python3 tools/amiga_layout.py GAME FLOPPY/ILLUSION.386 internal/amiga/layout/dos

`PI_DOS_FLOPPY_386`, that file as `tools/pmax.py` unpacks it, has `TestDOSFloppy`
compare the intro and the tables with the CD version's, and `PI_DOS_FLOPPY_DIR`,
the folder with the `ILLUSION.EXE`, is for the test of `internal/install`.

## How the files are made

| Of the Amiga version | come |
| --- | --- |
| `Table001.bin` to `Table003.bin` | the rules and records, maps, pictures, lamps, targets, animations and music of the tables |
| `main.bin` | the program's data, the display's fonts |
| `menudata.bin` | the menu's font and figures, the credits |
| `table001.mnu` to `table003.mnu` | the pages with information about the tables |
| `flipdat1.bin` | the flippers |
| `music001.bin` | the menu's music |
| `tables.bin` | the names of the tables |
| `intro.bin` | the intro and its music; without it, or with another, there is no intro |

Most data are the same but for the order of the bytes, and lie elsewhere. The
lists in `internal/amiga/layout`, for each release, say which part goes where. They come from
`tools/amiga_layout.py`, which compares the two versions:

    python3 tools/amiga_layout.py GAME AMIGA build/layout

They also have the small values that only the DOS version on CD has, such as numbers of
sounds for its driver or the places of texts on its screen.

### The floppy disks

`internal/amiga/floppy` reads the images. An IPF describes the tracks as they are
on the disk, with the marks between the sectors; those of this game are ordinary
AmigaDOS ones. The files have the same names as on the CD32 disc. Their programs
are not in the Amiga's own form but in one of the game's loader, which begins
with `TSL!` and has each part packed by the File Imploder (`readPacked` in
`internal/amiga/hunk.go`).

### The intro

`intro.bin` has four parts packed by the File Imploder: the program, the
pictures, the copper lists and the music. `internal/amiga/intro` goes by the
program's own list of events and lists of colours, and draws what the copper
lists say, with the two modes the intro uses: up to 256 colours, and hold and
modify with 8 planes. A picture is made 50 times a second. The original's
pictures stand above the middle of a PAL screen; here they are in the middle.
The original's animation is late after a fade and then rushes to catch up; here
its pictures keep their distance, and the next pause makes up for it. Where the
screen's rate is not 50, a refresh shows the mean of the pictures since the last
one (`internal/engine/blend.go`), so that all of them are seen equally long.

### The tracks

They are taken from the disc image if its `.cue` is there, and lie as they are
in the folder `MUSIC` of the imported game, up to some hundred megabytes.
Without them the game plays its modules, as the DOS version does.

`PI_CD32_DIR` names the folder with the CD32 files for the tests of
`internal/amiga`, `internal/engine` and `internal/install`; with `PI_GAME_DIR` they compare the
result with the DOS version. `PI_FLOPPY_DIR`, the files of the floppy disks, and
`PI_DISKS_DIR`, a folder with their images, do so for the floppy version, whose
converted files have to equal the CD32's but for a few texts.
