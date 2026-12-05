package signtest_test

import (
	"testing"

	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
	"github.com/popcan-app/contracts/sign/signtest"
)

func TestIdentity(t *testing.T) {
	signtest.Run(t, func(t *testing.T) sign.Signer {
		i, err := id.FromMnemonic("legal winner thank year wave sausage worth useful legal winner thank yellow")
		if err != nil {
			t.Fatal(err)
		}
		return i
	})
}
