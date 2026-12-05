package id

import (
	"errors"
	"strconv"
)

var (
	ErrInvalidID = errors.New("id: not a pop1… ID")
	ErrBech32    = errors.New("id: invalid bech32m string")
	ErrWordCount = errors.New("id: a recovery phrase has " + strconv.Itoa(Words) + " words")
	ErrChecksum  = errors.New("id: the recovery phrase's checksum doesn't match, check for a typo")
	ErrEntropy   = errors.New("id: entropy must be " + strconv.Itoa(EntropyBytes) + " bytes from the given reader")
	ErrDerive    = errors.New("id: key derivation failed")
)

type UnknownWordError struct {
	Position int
}

func (e *UnknownWordError) Error() string {
	return "id: word " + strconv.Itoa(e.Position) + " is not in the BIP39 English wordlist"
}
