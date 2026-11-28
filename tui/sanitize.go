package tui

import (
	"strings"
)

func sanitizeLine(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	for i := 0; i < len(s); i++ {
		if s[i] == '\r' {
			continue
		}
		if s[i] != 0x1b {
			b.WriteByte(s[i])
			continue
		}
		if i+1 >= len(s) {
			break
		}

		switch s[i+1] {
		case '[': // CSI
			j := i + 2
			for j < len(s) {
				c := s[j]
				if c >= 0x40 && c <= 0x7e {
					// Keep SGR only.
					if c == 'm' {
						b.WriteString(s[i : j+1])
					}
					i = j
					break
				}
				j++
			}
			if j >= len(s) {
				return b.String()
			}
		case ']': // OSC — terminate on BEL or ST
			j := i + 2
			for j < len(s) {
				if s[j] == 0x07 {
					i = j
					break
				}
				if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
					i = j + 1
					break
				}
				j++
			}
			if j >= len(s) {
				return b.String()
			}
		default:
			// Drop ESC and the next byte.
			i++
		}
	}

	return b.String()
}

func stripANSI(s string) string {
	s = sanitizeLine(s)
	var b strings.Builder
	b.Grow(len(s))

	for i := 0; i < len(s); i++ {
		if s[i] != 0x1b || i+1 >= len(s) || s[i+1] != '[' {
			b.WriteByte(s[i])
			continue
		}

		j := i + 2
		for j < len(s) {
			if s[j] >= 0x40 && s[j] <= 0x7e {
				i = j
				break
			}
			j++
		}
		if j >= len(s) {
			break
		}
	}

	return b.String()
}
