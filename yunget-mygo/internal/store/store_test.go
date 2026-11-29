package store

import "testing"

func TestEncryptedAccountRoundTripWithoutKeystoreCrash(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if err := s.SaveAccount("quark", "夸克测试", "__pus=abc; __puus=xyz"); err != nil {
		t.Fatalf("SaveAccount failed: %v", err)
	}
	nick, sec, ok := s.AccountSecret("quark")
	if !ok || nick != "夸克测试" || sec != "__pus=abc; __puus=xyz" {
		t.Fatalf("unexpected account: ok=%v nick=%q sec=%q", ok, nick, sec)
	}
}
