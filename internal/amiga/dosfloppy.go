package amiga

import "bytes"

// The names of the tables, as the DOS floppy version's menu has them.
var dosTables = []string{"Law 'n Justice", "Babewatch", "Extreme Sports"}

const (
	programHead = 0x24 // of ILLUSION.386, with the size of the rest

	dosFloppySize   = 0x48AB0
	dosFloppyThanks = "Thank you for playing Pinball Illusions."
)

// IsDOSFloppy tells whether that is ILLUSION.386 of the DOS version on floppy
// disks. It has no table The Vikings; its other files are the CD's.
func IsDOSFloppy(program []byte) bool {
	return len(program) >= programHead+dosFloppySize && little.Uint32(program[4:]) == dosFloppySize &&
		bytes.Contains(program, []byte(dosFloppyThanks))
}

// FromDOSFloppy puts the data in that program where the CD's has them.
func FromDOSFloppy(program []byte) ([]byte, error) {
	if !IsDOSFloppy(program) {
		return nil, errOther
	}
	made, err := edition{name: "dos"}.build("program", map[string][]byte{"f0": program[programHead:][:dosFloppySize]})
	if err != nil {
		return nil, err
	}
	if err := addIntro(made.data, program[programHead:]); err != nil {
		return nil, err
	}
	for i := range whiteInksSize {
		made.data[whiteInks+i] = white
	}
	if err := addTables(made.data, dosTables); err != nil {
		return nil, err
	}
	return withHead(made.data), nil
}

// The events of the intro, each a time and the address of a routine.
const (
	introEvents       = 0x7ABC
	floppyIntroEvents = 0xA36E
	introEventCount   = 192
)

// introRoutines gives the address in the CD's program for that in the floppy's.
var introRoutines = map[uint32]uint32{
	0x9346: 0x6AC6, 0x9379: 0x6AF9, 0x939C: 0x6B1C, 0x93BF: 0x6B3F, 0x93E2: 0x6B62, 0x9431: 0x6BB1, 0x9494: 0x6C14,
	0x949F: 0x6C1F, 0x94AA: 0x6C2A, 0x94B5: 0x6C35, 0x94C0: 0x6C40, 0x94CB: 0x6C4B, 0x969E: 0x6E1E, 0x9915: 0x7074,
}

// addIntro writes the events of the intro.
func addIntro(image, floppy []byte) error {
	for i := range introEventCount {
		event := floppy[floppyIntroEvents+8*i:][:8]
		routine, ok := introRoutines[little.Uint32(event[4:])]
		if !ok {
			return errOther
		}
		copy(image[introEvents+8*i:], event[:4])
		little.PutUint32(image[introEvents+8*i+4:], routine)
	}
	return nil
}

// The inks of a page that is all white, as the VGA counts.
const (
	whiteInks     = 0x8A3C
	whiteInksSize = 3 * 256
	white         = 0x3F
)

// withHead makes the file of the program's image.
func withHead(image []byte) []byte {
	head := make([]byte, programHead)
	little.PutUint32(head[4:], uint32(len(image)))
	return append(head, image...)
}
