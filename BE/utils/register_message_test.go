package utils

import (
	"testing"
	"time"
)

func TestValidateRegisterMessage(t *testing.T) {
	wallet := "0xabcdefabcdefabcdefabcdefabcdefabcdefabcd"
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	msgAt := func(addr string, at time.Time) string {
		return "Medblock Register: " + addr + " at " + at.Format("2006-01-02T15:04:05.000Z07:00")
	}

	cases := []struct {
		name    string
		message string
		wantErr bool
	}{
		{"valid, checksum-case address", msgAt("0xABCDEFabcdefABCDEFabcdefABCDEFabcdefABCD", now.Add(-time.Minute)), false},
		{"valid, JS toISOString format", "Medblock Register: " + wallet + " at 2026-12-02T09:58:30.123Z", false},
		{"fixed legacy message", "Medblock Authentication", true},
		{"other wallet", msgAt("0x1111111111111111111111111111111111111111", now), true},
		{"stale timestamp", msgAt(wallet, now.Add(-6*time.Minute)), true},
		{"future timestamp", msgAt(wallet, now.Add(6*time.Minute)), true},
		{"bad timestamp", "Medblock Register: " + wallet + " at yesterday", true},
		{"missing separator", "Medblock Register: " + wallet, true},
	}
	for _, tc := range cases {
		err := ValidateRegisterMessage(tc.message, wallet, now)
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: err=%v, wantErr=%v", tc.name, err, tc.wantErr)
		}
	}
}

func TestIsWalletAddress(t *testing.T) {
	if !IsWalletAddress("0xAD09eA7657a69b4d58aE352F7cA3814dc33C6f12") {
		t.Error("expected valid address")
	}
	for _, bad := range []string{"", "0x123", "AD09eA7657a69b4d58aE352F7cA3814dc33C6f12", "0xZZ09eA7657a69b4d58aE352F7cA3814dc33C6f12"} {
		if IsWalletAddress(bad) {
			t.Errorf("expected %q to be rejected", bad)
		}
	}
}
