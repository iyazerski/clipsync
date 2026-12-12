package client_test

import (
	"testing"

	"github.com/iyazerski/clipsync/internal/client"
)

func TestParseCode(t *testing.T) {
	if code, ok := client.ParseCode("𝟜𝟚 ١٨٣-059"); !ok || code != "42183059" {
		t.Fatalf("parsed mixed-script code as %q, valid=%v", code, ok)
	}
}
