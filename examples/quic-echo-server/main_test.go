// See LICENSE file in the project root for license information.

package main

import (
	"fmt"
	"io"
	"testing"

	"github.com/quic-go/quic-go"
)

func TestCleanClose(t *testing.T) {
	if !cleanClose(fmt.Errorf("receive: %w", &quic.ApplicationError{Remote: true, ErrorCode: 0})) {
		t.Fatal("ordinary client shutdown reported as a failure")
	}
	for _, err := range []error{io.ErrUnexpectedEOF, &quic.ApplicationError{Remote: true, ErrorCode: 1}, &quic.TransportError{ErrorCode: 0}} {
		if cleanClose(err) {
			t.Errorf("ignored %v", err)
		}
	}
}
