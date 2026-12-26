package amiga

import "errors"

var errPacked = errors.New("damaged packed data")

// explode unpacks the start of d, which the File Imploder made. It goes
// backwards: literal bytes and copies of what is behind them take turns.
func explode(d []byte) ([]byte, error) {
	const (
		sizeAt, endAt = 4, 8 // behind the name; the packed bytes begin with 0

		header   = 12 // its place is for the last bytes, which are at the end
		literals = 12 // from the end on: the first of them, how many
		flags    = 16 // whether the last byte counts, and the first bits
		offsets  = 18 // for copies: eight words, then the bits of 12 more
		extra    = 34
		trailer  = 46

		mostSize = 1 << 24
	)
	if len(d) < header || string(d[:4]) != "ATN!" && string(d[:4]) != "IMP!" {
		return nil, errPacked
	}
	size, end := int(big.Uint32(d[sizeAt:])), int(big.Uint32(d[endAt:]))
	if size > mostSize || end < header || end > len(d)-trailer {
		return nil, errPacked
	}
	tail := d[end:]
	in := make([]byte, 0, end)
	in = append(append(append(in, tail[8:12]...), tail[4:8]...), tail[0:4]...)
	in = append(in, d[header:end]...)
	if tail[flags]&0x80 == 0 {
		in = in[:len(in)-1]
	}
	var (
		run    = int(big.Uint32(tail[literals:]))
		buffer = tail[flags+1]
		out    = make([]byte, size)
		to     = size
		short  = false
	)
	next := func() byte {
		if len(in) == 0 {
			short = true
			return 0
		}
		b := in[len(in)-1]
		in = in[:len(in)-1]
		return b
	}
	bit := func() int {
		b := buffer >> 7
		buffer <<= 1
		if buffer == 0 {
			n := next()
			b, buffer = n>>7, n<<1|b
		}
		return int(b)
	}
	bits := func(n int) (v int) {
		for range n {
			v = v<<1 | bit()
		}
		return v
	}
	// choice reads 0, 10 or 11.
	choice := func() int {
		if bit() == 0 {
			return 0
		}
		return 1 + bit()
	}
	for {
		if run > to || run > len(in) {
			return nil, errPacked
		}
		to -= run
		copy(out[to:], in[len(in)-run:])
		in = in[:len(in)-run]
		if to == 0 {
			return out, nil
		}

		length := 2
		for length < 6 && bit() == 1 {
			length++
		}
		kind := min(length-2, 3) // chooses from the tables
		if length == 6 {
			if bit() == 0 {
				length += bits(3)
			} else {
				length = int(next())
			}
		}
		c := choice()
		run = [3][4]int{{}, {2, 2, 2, 2}, {6, 10, 10, 18}}[c][kind]
		run += bits([3][4]int{{1, 1, 1, 1}, {2, 3, 3, 4}, {4, 5, 7, 14}}[c][kind])
		c = choice()
		from := to
		if c > 0 {
			from += int(big.Uint16(tail[offsets+2*(4*(c-1)+kind):]))
		}
		from += bits(int(tail[extra+4*c+kind])) + 1
		if short || length > to || from > size {
			return nil, errPacked
		}
		for range length {
			to--
			from--
			out[to] = out[from]
		}
	}
}
