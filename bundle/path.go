package bundle

const (
	MaxTabIcon   = 2 << 10
	maxPathValue = 1000
)

func ValidTabIcon(d string) bool {
	if d == "" || len(d) > MaxTabIcon {
		return false
	}
	i := 0
	skip := func() {
		for i < len(d) && (d[i] == ' ' || d[i] == ',') {
			i++
		}
	}
	skip()
	if i >= len(d) || (d[i] != 'M' && d[i] != 'm') {
		return false
	}
	last := byte(0)
	for {
		skip()
		if i >= len(d) {
			break
		}
		c := d[i]
		switch {
		case isCommand(c):
			last = c
			i++
		case c == '-' || c == '.' || (c >= '0' && c <= '9'):
			n, ok := scanNumber(d[i:])
			if !ok || last == 0 || last == 'Z' || last == 'z' {
				return false
			}
			i += n
		default:
			return false
		}
	}
	return last == 'Z' || last == 'z'
}

func isCommand(c byte) bool {
	switch c {
	case 'M', 'm', 'L', 'l', 'H', 'h', 'V', 'v', 'C', 'c', 'S', 's', 'Q', 'q', 'T', 't', 'A', 'a', 'Z', 'z':
		return true
	}
	return false
}

func scanNumber(s string) (int, bool) {
	i := 0
	if i < len(s) && s[i] == '-' {
		i++
	}
	whole, frac, dot := 0, 0, false
	value := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			if dot {
				frac++
				if frac > 6 {
					return 0, false
				}
			} else {
				whole++
				value = value*10 + int(c-'0')
				if value > maxPathValue {
					return 0, false
				}
			}
		case c == '.' && !dot:
			dot = true
		default:
			return i, whole+frac > 0
		}
		i++
	}
	return i, whole+frac > 0
}
