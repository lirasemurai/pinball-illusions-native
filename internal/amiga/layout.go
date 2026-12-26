package amiga

import (
	"embed"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

// The layouts say which bytes of the DOS version's files are where in the
// Amiga's, and in which order. tools/amiga_layout.py makes them and explains
// their form.
//
//go:embed layout/*/*.txt
var layouts embed.FS

// A built file is one of the DOS version's, put together from the Amiga's.
type built struct {
	data     []byte
	pointers []uint32 // the places of addresses in it

	animations map[uint32]uint32 // where the display's are, by number
}

// build puts a DOS file together from the sources.
func (e edition) build(layout string, sources map[string][]byte) (*built, error) {
	text, err := fs.ReadFile(layouts, "layout/"+string(e)+"/"+layout+".txt")
	if err != nil {
		return nil, err
	}
	var (
		words  = strings.Fields(string(text))
		source []byte // nil for what only DOS has
		at     int    // in the file
		from   int    // in the source

		pointers []uint32
		later    []uint32 // places of pointers into the table's data

		dos        []byte
		moved      = map[uint32]uint32{} // where the bytes of the table's data are now
		animations = map[uint32]uint32{}
	)
	const tableData = "4"
	name := ""
	number := func(s string) int {
		n, e := strconv.ParseUint(s, 16, 32)
		if e != nil && err == nil {
			err = fmt.Errorf("layout %s: %w", layout, e)
		}
		return int(n)
	}
	for i := 0; i < len(words) && err == nil; i++ {
		w, arg := words[i][0], words[i][1:]
		if w == 's' { // size
			i++
			dos = make([]byte, number(words[i]))
			continue
		}
		if w == 'n' {
			i++
			animations[uint32(number(arg))] = uint32(number(words[i]))
			continue
		}
		size := 0
		switch w {
		case '@':
			at, source, name = number(arg), nil, ""
			if i+2 < len(words) && sources[words[i+1]] != nil && !strings.ContainsAny(words[i+1][:1], "@=.") {
				name, source, from = words[i+1], sources[words[i+1]], number(words[i+2])
				i += 2
			}
			continue
		case '.':
			size = number(arg)
		case '=':
			b, e := hex.DecodeString(arg)
			if e != nil || at+len(b) > len(dos) {
				return nil, fmt.Errorf("layout %s: bad bytes at %X", layout, at)
			}
			size = copy(dos[at:], b)
		case 'p', 'r':
			size = 4
			if at+size > len(dos) {
				return nil, fmt.Errorf("layout %s: %X is outside", layout, at)
			}
			pointers = append(pointers, uint32(at))
			if w == 'r' {
				binary.LittleEndian.PutUint32(dos[at:], uint32(number(arg)))
				break
			}
			if from+size > len(source) {
				return nil, errOther
			}
			binary.LittleEndian.PutUint32(dos[at:], big.Uint32(source[from:]))
			later = append(later, uint32(at))
		case 'b', 'w', 'l':
			size = number(arg)
			if from+size > len(source) || at+size > len(dos) {
				return nil, errOther
			}
			n := map[byte]int{'b': 1, 'w': 2, 'l': 4}[w]
			for k := 0; k < size; k++ {
				dos[at+k] = source[from+k/n*n+n-1-k%n]
				if name == tableData {
					if _, ok := moved[uint32(from+k)]; !ok {
						moved[uint32(from+k)] = uint32(at + k)
					}
				}
			}
		default:
			return nil, fmt.Errorf("layout %s: what is %q?", layout, words[i])
		}
		if w == 'p' {
			for k := range uint32(4) {
				if _, ok := moved[uint32(from)+k]; !ok {
					moved[uint32(from)+k] = uint32(at) + k
				}
			}
		}
		at += size
		from += size
	}
	for _, p := range later {
		to, ok := moved[binary.LittleEndian.Uint32(dos[p:])]
		if !ok {
			return nil, errOther
		}
		binary.LittleEndian.PutUint32(dos[p:], to)
	}
	return &built{dos, pointers, animations}, err
}

var errOther = errors.New("this is another version of Pinball Illusions than those that the port knows")
