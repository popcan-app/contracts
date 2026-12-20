package phone

import _ "embed"

//go:embed testdata/snapshot.json
var example []byte

// Example is a valid snapshot of a widget whose face has one button that opens a page; the server's tests draw the same
// widget and compare places and links with it.
func Example() []byte { return append([]byte(nil), example...) }
