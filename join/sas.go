package join

import (
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
)

const (
	NonceSize = 32

	commitDomain = "popcan-join-commit-v1"
	proofDomain  = "popcan-join-proof-v1"
	sasSalt      = "popcan-join-sas-v1"

	crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
)

type SAS [8]byte

type Emoji struct {
	Char string
	Name string
}

func (s SAS) Indices() [4]int {
	v := uint32(s[0])<<16 | uint32(s[1])<<8 | uint32(s[2])
	return [4]int{int(v >> 18 & 63), int(v >> 12 & 63), int(v >> 6 & 63), int(v & 63)}
}

func (s SAS) Emoji() [4]Emoji {
	table := EmojiTable()
	var out [4]Emoji
	for i, idx := range s.Indices() {
		out[i] = table[idx]
	}
	return out
}

func (s SAS) Fingerprint() string {
	v := uint64(s[3])<<32 | uint64(s[4])<<24 | uint64(s[5])<<16 | uint64(s[6])<<8 | uint64(s[7])
	out := make([]byte, 0, 9)
	for i := range 8 {
		if i == 4 {
			out = append(out, '-')
		}
		out = append(out, crockford[v>>(35-5*i)&31])
	}
	return string(out)
}

func EmojiTable() [64]Emoji {
	runes := [64]struct {
		r    rune
		name string
	}{
		{'\U0001F436', "dog"},
		{'\U0001F431', "cat"},
		{'\U0001F981', "lion"},
		{'\U0001F434', "horse"},
		{'\U0001F984', "unicorn"},
		{'\U0001F437', "pig"},
		{'\U0001F418', "elephant"},
		{'\U0001F430', "rabbit"},
		{'\U0001F43C', "panda"},
		{'\U0001F414', "chicken"},
		{'\U0001F427', "penguin"},
		{'\U0001F422', "turtle"},
		{'\U0001F41F', "fish"},
		{'\U0001F419', "octopus"},
		{'\U0001F98B', "butterfly"},
		{'\U0001F41D', "bee"},
		{'\U0001F337', "tulip"},
		{'\U0001F333', "tree"},
		{'\U0001F335', "cactus"},
		{'\U0001F344', "mushroom"},
		{'\U0001F340', "clover"},
		{'\U0001F30F', "globe"},
		{'\U0001F319', "moon"},
		{'\u2B50', "star"},
		{'\U0001F308', "rainbow"},
		{'\U0001F525', "fire"},
		{'\U0001F30A', "wave"},
		{'\U0001F302', "umbrella"},
		{'\U0001F34E', "apple"},
		{'\U0001F34C', "banana"},
		{'\U0001F347', "grapes"},
		{'\U0001F353', "strawberry"},
		{'\U0001F349', "watermelon"},
		{'\U0001F955', "carrot"},
		{'\U0001F33D', "corn"},
		{'\U0001F355', "pizza"},
		{'\U0001F354', "hamburger"},
		{'\U0001F382', "cake"},
		{'\U0001F369', "doughnut"},
		{'\u2615', "coffee"},
		{'\U0001F388', "balloon"},
		{'\U0001F381', "gift"},
		{'\U0001F3B8', "guitar"},
		{'\U0001F3BA', "trumpet"},
		{'\U0001F941', "drum"},
		{'\U0001F514', "bell"},
		{'\u26BD', "soccer ball"},
		{'\U0001F3C0', "basketball"},
		{'\U0001F3B2', "dice"},
		{'\U0001F697', "car"},
		{'\U0001F6B2', "bicycle"},
		{'\U0001F680', "rocket"},
		{'\u26F5', "sailboat"},
		{'\U0001F682', "train"},
		{'\U0001F3E0', "house"},
		{'\U0001F511', "key"},
		{'\U0001F528', "hammer"},
		{'\U0001F4CE', "paperclip"},
		{'\U0001F4DA', "books"},
		{'\U0001F4A1', "light bulb"},
		{'\u23F0', "alarm clock"},
		{'\U0001F3A9', "top hat"},
		{'\U0001F453', "glasses"},
		{'\U0001F9E6', "socks"},
	}
	var out [64]Emoji
	for i, e := range runes {
		out[i] = Emoji{Char: string(e.r), Name: e.name}
	}
	return out
}

func commitOf(nonce [NonceSize]byte) [32]byte {
	return sha256.Sum256(append([]byte(commitDomain), nonce[:]...))
}

func proofOf(secret [SecretSize]byte, main, joiner ed25519.PublicKey, commit [32]byte) [32]byte {
	m := hmac.New(sha256.New, secret[:])
	m.Write([]byte(proofDomain))
	m.Write(main)
	m.Write(joiner)
	m.Write(commit[:])
	var out [32]byte
	copy(out[:], m.Sum(nil))
	return out
}

func deriveSAS(secret [SecretSize]byte, main, joiner ed25519.PublicKey, mainNonce, joinerNonce [NonceSize]byte) (SAS, error) {
	info := make([]byte, 0, 2*ed25519.PublicKeySize+2*NonceSize)
	info = append(info, main...)
	info = append(info, joiner...)
	info = append(info, mainNonce[:]...)
	info = append(info, joinerNonce[:]...)
	key, err := hkdf.Key(sha256.New, secret[:], []byte(sasSalt), string(info), len(SAS{}))
	if err != nil {
		return SAS{}, ErrKey
	}
	return SAS(key), nil
}
