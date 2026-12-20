package main

// lineReader collects a line from the serial port without blocking.
type lineReader struct {
	buf  [256]byte
	n    int
	last byte
}

// poll reads the bytes waiting on the serial port and returns a line once
// enter is pressed.
func (l *lineReader) poll() (string, bool) {
	for {
		c, ok := readByte()
		if !ok {
			return "", false
		}
		prev := l.last
		l.last = c
		switch c {
		case '\r', '\n':
			if c == '\n' && prev == '\r' {
				continue
			}
			println()
			s := string(l.buf[:l.n])
			l.n = 0
			return s, true
		case 0x08, 0x7f:
			if l.n > 0 {
				l.n--
				print("\b \b")
			}
		default:
			if c >= 0x20 && c < 0x7f && l.n < len(l.buf) {
				l.buf[l.n] = c
				l.n++
				print(string(c))
			}
		}
	}
}
