package signtest

import (
	"bytes"
	"sync"
	"testing"

	"github.com/popcan-app/contracts/id"
	"github.com/popcan-app/contracts/sign"
)

func Run(t *testing.T, newSigner func(t *testing.T) sign.Signer) {
	t.Helper()
	t.Run("canonical id", func(t *testing.T) {
		s := newSigner(t)
		got, err := id.Canonical(s.ID())
		if err != nil || got != s.ID() {
			t.Fatal("ID() is not a canonical pop1 ID")
		}
	})
	t.Run("every context verifies only under itself", func(t *testing.T) {
		s := newSigner(t)
		for _, msg := range [][]byte{nil, []byte("m"), bytes.Repeat([]byte{0xff}, 1<<16)} {
			for _, signed := range sign.Contexts() {
				sig := s.Sign(signed, msg)
				for _, checked := range sign.Contexts() {
					err := sign.VerifyID(s.ID(), checked, msg, sig)
					if (signed == checked) != (err == nil) {
						t.Fatalf("signed under %s, verified under %s: %v", signed, checked, err)
					}
				}
			}
		}
	})
	t.Run("message bound", func(t *testing.T) {
		s := newSigner(t)
		sig := s.Sign(sign.ContextIngest, []byte("a"))
		if sign.VerifyID(s.ID(), sign.ContextIngest, []byte("b"), sig) == nil {
			t.Fatal("a signature verified for another message")
		}
	})
	t.Run("concurrent use", func(t *testing.T) {
		s := newSigner(t)
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for range 8 {
			wg.Go(func() {
				msg := []byte("concurrent")
				errs <- sign.VerifyID(s.ID(), sign.ContextMerge, msg, s.Sign(sign.ContextMerge, msg))
			})
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
	})
}
