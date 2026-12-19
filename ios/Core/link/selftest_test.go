//go:build !ios

package link

import "testing"

func TestShippedDiagnostics(t *testing.T) {
	if err := SelfTest("Linux"); err != nil {
		t.Fatal(err)
	}
}
