package id

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/sha512"
	_ "embed"
	"io"
	"strings"
	"sync"
	"unicode"
)

const (
	Words        = 12
	EntropyBytes = 16
	MaxPhrase    = 1024
)

//go:embed english.txt
var englishTxt string

type wordlist struct {
	words []string
	index map[string]int
}

var english = sync.OnceValue(func() wordlist {
	words := strings.Fields(englishTxt)
	index := make(map[string]int, len(words))
	for i, w := range words {
		index[w] = i
	}
	return wordlist{words: words, index: index}
})

func NewMnemonic(r io.Reader) (string, error) {
	if r == nil {
		return "", ErrEntropy
	}
	entropy := make([]byte, EntropyBytes)
	if _, err := io.ReadFull(r, entropy); err != nil {
		return "", ErrEntropy
	}
	return MnemonicFromEntropy(entropy)
}

func MnemonicFromEntropy(entropy []byte) (string, error) {
	if len(entropy) != EntropyBytes {
		return "", ErrEntropy
	}
	sum := sha256.Sum256(entropy)
	bits := append(append([]byte{}, entropy...), sum[0])
	wl := english()
	words := make([]string, Words)
	for i := range words {
		words[i] = wl.words[readBits(bits, i*11, 11)]
	}
	return strings.Join(words, " "), nil
}

func ParseMnemonic(phrase string) (string, error) {
	if len(phrase) > MaxPhrase {
		return "", ErrWordCount
	}
	fields := strings.FieldsFunc(strings.ToLower(phrase), unicode.IsSpace)
	if len(fields) != Words {
		return "", ErrWordCount
	}
	wl := english()
	bits := make([]byte, EntropyBytes+1)
	for i, w := range fields {
		idx, ok := wl.index[w]
		if !ok {
			return "", &UnknownWordError{Position: i + 1}
		}
		writeBits(bits, i*11, 11, idx)
	}
	sum := sha256.Sum256(bits[:EntropyBytes])
	if sum[0]&0xf0 != bits[EntropyBytes]&0xf0 {
		return "", ErrChecksum
	}
	return strings.Join(fields, " "), nil
}

func Seed(mnemonic, passphrase string) ([]byte, error) {
	return pbkdf2.Key(sha512.New, mnemonic, []byte("mnemonic"+passphrase), 2048, 64)
}

func readBits(b []byte, off, n int) int {
	v := 0
	for i := range n {
		bit := off + i
		v = v<<1 | int(b[bit/8]>>(7-bit%8)&1)
	}
	return v
}

func writeBits(b []byte, off, n, v int) {
	for i := range n {
		bit := off + i
		if v>>(n-1-i)&1 == 1 {
			b[bit/8] |= 1 << (7 - bit%8)
		}
	}
}
