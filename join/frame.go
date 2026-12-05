package join

import "encoding/binary"

const (
	ALPN       = "popcan/join/1"
	HeaderSize = 4
	MaxMessage = 64 << 10
)

func EncodeFrame(msg []byte) ([]byte, error) {
	if len(msg) == 0 || len(msg) > MaxMessage {
		return nil, ErrFrame
	}
	out := binary.BigEndian.AppendUint32(make([]byte, 0, HeaderSize+len(msg)), uint32(len(msg)))
	return append(out, msg...), nil
}

func FrameSize(header []byte) (int, error) {
	if len(header) != HeaderSize {
		return 0, ErrFrame
	}
	n := binary.BigEndian.Uint32(header)
	if n == 0 || n > MaxMessage {
		return 0, ErrFrame
	}
	return int(n), nil
}

func DecodeFrame(b []byte) (msg, rest []byte, err error) {
	if len(b) < HeaderSize {
		return nil, nil, ErrIncomplete
	}
	n, err := FrameSize(b[:HeaderSize])
	if err != nil {
		return nil, nil, err
	}
	if len(b)-HeaderSize < n {
		return nil, nil, ErrIncomplete
	}
	return b[HeaderSize : HeaderSize+n], b[HeaderSize+n:], nil
}
