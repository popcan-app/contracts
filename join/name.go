package join

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxName = 64

func CheckName(s string) error {
	if s == "" || len(s) > MaxName || !utf8.ValidString(s) || strings.TrimSpace(s) != s {
		return ErrName
	}
	visible, inTag := false, false
	prev := rune(-1)
	for i, r := range s {
		tag := r >= 0xE0020 && r <= 0xE007F
		switch {
		case inTag != tag && (!tag || prev != 0x1F3F4):
			return ErrName
		case unicode.IsControl(r), unicode.In(r, unicode.Zl, unicode.Zp), blank(r):
			return ErrName
		case i == 0 && unicode.Is(unicode.M, r):
			return ErrName
		case r == 0x200D:
			if i == 0 || prev == 0x200D || i+utf8.RuneLen(r) == len(s) {
				return ErrName
			}
		case unicode.Is(unicode.Cf, r) && !tag:
			return ErrName
		case unicode.In(r, unicode.L, unicode.N, unicode.S):
			visible = true
		}
		inTag = tag && r != 0xE007F
		prev = r
	}
	if !visible || inTag {
		return ErrName
	}
	return nil
}

func blank(r rune) bool {
	switch r {
	case 0x115F, 0x1160, 0x3164, 0xFFA0, 0x2800:
		return true
	}
	return false
}
