package tui

import "unicode/utf8"

// decodeKeys turns one terminal read into key names: "up", "down", "pgup",
// "pgdn", "home", "end", "enter", "esc", "backspace", "ctrl-c" or the typed
// character. Unknown escape sequences are dropped. A read that is only ESC is
// the Esc key, because terminals send a whole sequence in one write.
func decodeKeys(b []byte) []string {
	var keys []string
	for len(b) > 0 {
		switch c := b[0]; {
		case c == 0x1b:
			if len(b) == 1 {
				return append(keys, "esc")
			}
			key, n := decodeEscape(b)
			if key != "" {
				keys = append(keys, key)
			}
			b = b[n:]
		case c == 0x03:
			keys, b = append(keys, "ctrl-c"), b[1:]
		case c == '\r' || c == '\n':
			keys, b = append(keys, "enter"), b[1:]
		case c == 0x7f || c == 0x08:
			keys, b = append(keys, "backspace"), b[1:]
		case c < ' ':
			b = b[1:]
		default:
			r, n := utf8.DecodeRune(b)
			if r != utf8.RuneError {
				keys = append(keys, string(r))
			}
			b = b[n:]
		}
	}
	return keys
}

// decodeEscape reads an escape sequence that starts at b[0] and returns the
// key (empty when unknown) and the bytes consumed.
func decodeEscape(b []byte) (string, int) {
	if b[1] != '[' && b[1] != 'O' {
		return "esc", 1 // ESC followed by an ordinary key
	}
	i := 2
	for i < len(b) && (b[i] >= '0' && b[i] <= '?') { // parameter bytes
		i++
	}
	if i >= len(b) {
		return "", len(b)
	}
	seq := string(b[2 : i+1])
	n := i + 1
	switch seq {
	case "A":
		return "up", n
	case "B":
		return "down", n
	case "H", "1~":
		return "home", n
	case "F", "4~":
		return "end", n
	case "5~":
		return "pgup", n
	case "6~":
		return "pgdn", n
	}
	return "", n
}
