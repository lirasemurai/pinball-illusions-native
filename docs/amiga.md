# The Amiga CD32 version

The Amiga version came first; the DOS version is a translation of its 68000
source. The port can import the files of the CD32 disc and plays them as it
plays those of DOS: `internal/amiga` makes the DOS version's files of them, and
the rest of the port does not know the difference.

Choose the disc image (the `.cue`, or the `.bin` of track 1), its folder, or a
folder with the files of the disc.

## What is different

- There are three tables: The Vikings are only in the DOS version.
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

## How the files are made

| Of the CD32 version | come |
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
lists in `internal/amiga/layout` say which part goes where. They come from
`tools/amiga_layout.py`, which compares the two versions:

    python3 tools/amiga_layout.py GAME CD32 build/layout

They also have the small values that only the DOS version has, such as numbers of
sounds for its driver or the places of texts on its screen.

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
result with the DOS version.
