package web

import (
	"os"
	"strings"
	"testing"
)

// The voucher sheet does not print the phone today, so its handler is checked by source: it must pass the saved one.
func TestVoucherSheetGetsTheSavedSupportPhone(t *testing.T) {
	b, err := os.ReadFile("admin_packages.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"Support": s.live().SupportPhone`) {
		t.Error("the voucher sheet is not given the saved support phone")
	}
}
