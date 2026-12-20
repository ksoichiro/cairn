package prism

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// readCfgSection reads the keys of one section of a Qt INI file
// (instance.cfg, prismlauncher.cfg). Keys outside the section and keys
// containing "\" (Qt subgroups such as mods_Page\Columns) are skipped, so
// the long Base64-like UI values never need to be understood.
// An empty section name matches keys before any section header and the
// Qt default section [General].
func readCfgSection(path, section string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	values := map[string]string{}
	current := ""
	sc := bufio.NewScanner(f)
	// UI state values can be long; allow lines up to 4 MiB.
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == ';' || line[0] == '#' {
			continue
		}
		if line[0] == '[' && line[len(line)-1] == ']' {
			current = line[1 : len(line)-1]
			if current == "General" {
				current = ""
			}
			continue
		}
		if current != section {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if strings.Contains(key, `\`) {
			continue
		}
		values[key] = unescapeCfgValue(strings.TrimSpace(value))
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

// unescapeCfgValue reverses the escaping Qt applies to INI string values:
// double quotes around parts that hold special characters, and backslash
// escapes such as \" \\ \n \t and \xHHHH.
func unescapeCfgValue(s string) string {
	if !strings.ContainsAny(s, `"\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			// Quotes only group text in Qt INI; they are not part of the value.
		case c == '\\' && i+1 < len(s):
			i++
			switch e := s[i]; e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case 'x':
				j := i + 1
				for j < len(s) && j < i+5 && isHex(s[j]) {
					j++
				}
				if n, err := strconv.ParseUint(s[i+1:j], 16, 32); err == nil && j > i+1 {
					b.WriteRune(rune(n))
					i = j - 1
				} else {
					b.WriteByte('x')
				}
			default:
				b.WriteByte(e)
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func isHex(c byte) bool {
	return ('0' <= c && c <= '9') || ('a' <= c && c <= 'f') || ('A' <= c && c <= 'F')
}
