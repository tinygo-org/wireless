package main

import "strconv"

// args holds the positional arguments and options of a command.
type args struct {
	pos   []string
	flags []string
	opts  []string
}

// boolFlags take no value. Other options take the next argument as value.
var boolFlags = []string{"-x", "-m"}

func parseArgs(f []string) *args {
	a := &args{}
	for i := 0; i < len(f); i++ {
		s := f[i]
		switch {
		case len(s) < 2 || s[0] != '-' || (s[1] >= '0' && s[1] <= '9'):
			a.pos = append(a.pos, s)
		case contains(boolFlags, s):
			a.flags = append(a.flags, s)
		case i+1 < len(f):
			a.opts = append(a.opts, s, f[i+1])
			i++
		default:
			a.opts = append(a.opts, s, "")
		}
	}
	return a
}

func (a *args) has(flag string) bool { return contains(a.flags, flag) }

func (a *args) opt(name string) string {
	for i := 0; i < len(a.opts); i += 2 {
		if a.opts[i] == name {
			return a.opts[i+1]
		}
	}
	return ""
}

func (a *args) hasOpt(name string) bool {
	for i := 0; i < len(a.opts); i += 2 {
		if a.opts[i] == name {
			return true
		}
	}
	return false
}

func (a *args) uint(name string, bits int) (uint64, bool) {
	v, err := strconv.ParseUint(a.opt(name), 0, bits)
	return v, err == nil
}

// optUint returns def when option name is not given.
func (a *args) optUint(name string, bits int, def uint64) (uint64, bool) {
	if !a.hasOpt(name) {
		return def, true
	}
	return a.uint(name, bits)
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// lineReader collects a line from the serial port without blocking.
type lineReader struct {
	buf  [128]byte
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
