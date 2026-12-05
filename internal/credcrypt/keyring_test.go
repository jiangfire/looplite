package credcrypt

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

// material builds a base64 key of the given byte, so that every test case
// gets its own 32 bytes.
func material(fill byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{fill}, 32))
}

func TestParseRefusesBrokenKeyrings(t *testing.T) {
	if ring, err := Parse("   "); ring != nil || err != nil {
		t.Fatalf("空值应当既没有 keyring 也没有报错，得到 %v %v", ring, err)
	}
	broken := []string{
		"nokey",
		"k1:" + base64.StdEncoding.EncodeToString([]byte("short")),
		"bad kid!:" + material(1),
		"k1:" + material(1) + ",k1:" + material(2),
		"k1:%%%",
	}
	for _, raw := range broken {
		if _, err := Parse(raw); err == nil {
			t.Errorf("Parse 接受了 %q", raw)
		}
	}
}

func TestParseTakesTheFirstEntryAsTheWriteKey(t *testing.T) {
	ring, err := Parse("new:" + material(2) + ", old:" + material(1))
	if err != nil {
		t.Fatal(err)
	}
	if ring.CurrentKID() != "new" {
		t.Fatalf("CurrentKID = %q, want %q", ring.CurrentKID(), "new")
	}
}

func TestFromEnvReadsTheKeyringVariable(t *testing.T) {
	t.Setenv(EnvKeys, "envkid:"+material(3))
	ring, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if ring.CurrentKID() != "envkid" {
		t.Fatalf("FromEnv 的写密钥 = %q, want %q", ring.CurrentKID(), "envkid")
	}
}

func TestSealAndOpenRoundTrip(t *testing.T) {
	ring, err := Parse("k1:" + material(1))
	if err != nil {
		t.Fatal(err)
	}
	secret := []byte(`{"token":"s3cr3t"}`)
	sealed, err := ring.Seal(secret, "entry-42|resource-hub")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sealed, "lf1:k1:") {
		t.Fatalf("密文前缀不对: %q", sealed)
	}
	if strings.Contains(sealed, "s3cr3t") {
		t.Fatalf("密文里露出了明文: %q", sealed)
	}
	again, err := ring.Seal(secret, "entry-42|resource-hub")
	if err != nil {
		t.Fatal(err)
	}
	if again == sealed {
		t.Fatal("两次封装用了同一个 nonce")
	}
	plain, err := ring.Open(sealed, "entry-42|resource-hub")
	if err != nil || !bytes.Equal(plain, secret) {
		t.Fatalf("Open = %q, %v", plain, err)
	}
}

func TestOpenRefusesTheWrongOwnerAndTamperedValues(t *testing.T) {
	ring, err := Parse("k1:" + material(1))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := ring.Seal([]byte(`{"token":"s3cr3t"}`), "entry-42|resource-hub")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ring.Open(sealed, "entry-99|resource-hub"); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("换了一个属主也解开了: %v", err)
	}
	tampered := sealed[:len(sealed)-4] + "AAAA"
	if _, err := ring.Open(tampered, "entry-42|resource-hub"); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("篡改之后也解开了: %v", err)
	}
	if _, err := ring.Open("lf1:k1:not-base64", "entry-42|resource-hub"); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("残缺的值也解开了: %v", err)
	}
	if _, err := ring.Open("plain", "entry-42|resource-hub"); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("明文被当成了密文: %v", err)
	}
}

func TestRotationKeepsOldValuesReadable(t *testing.T) {
	old, err := Parse("k1:" + material(1))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := old.Seal([]byte("v"), "owner")
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := Parse("k2:" + material(2) + ",k1:" + material(1))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := rotated.Open(sealed, "owner")
	if err != nil || string(plain) != "v" {
		t.Fatalf("轮换之后旧密钥读不到了: %q %v", plain, err)
	}
}

func TestNeedsRewrapTellsLegacyAndOldKeysApart(t *testing.T) {
	older, err := Parse("k1:" + material(1))
	if err != nil {
		t.Fatal(err)
	}
	stale, err := older.Seal([]byte("v"), "owner")
	if err != nil {
		t.Fatal(err)
	}
	ring, err := Parse("k2:" + material(2) + ",k1:" + material(1))
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := ring.Seal([]byte("v"), "owner")
	if err != nil {
		t.Fatal(err)
	}
	if !ring.NeedsRewrap(stale) {
		t.Fatal("旧密钥写的值应当需要重新封装")
	}
	if ring.NeedsRewrap(fresh) {
		t.Fatal("写密钥写的值不需要重新封装")
	}
	if !ring.NeedsRewrap("legacy-plaintext") {
		t.Fatal("历史明文应当需要重新封装")
	}
	if ring.NeedsRewrap("") {
		t.Fatal("空值不需要重新封装")
	}
}

func TestMissingKeysAreReported(t *testing.T) {
	ring, err := Parse("k1:" + material(1))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := ring.Seal([]byte("v"), "owner")
	if err != nil {
		t.Fatal(err)
	}
	dropped, err := Parse("k2:" + material(2))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dropped.Open(sealed, "owner"); !errors.Is(err, ErrKeyMissing) {
		t.Fatalf("缺 kid 的报错 = %v", err)
	}
	var none *Keyring
	if _, err := none.Seal([]byte("v"), "owner"); !errors.Is(err, ErrKeyMissing) {
		t.Fatalf("没有 keyring 时的封装报错 = %v", err)
	}
	if _, err := none.Open(sealed, "owner"); !errors.Is(err, ErrKeyMissing) {
		t.Fatalf("没有 keyring 时的解封报错 = %v", err)
	}
}

func TestSealedHelpersReadTheKeyId(t *testing.T) {
	ring, err := Parse("k1:" + material(1))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := ring.Seal([]byte("v"), "owner")
	if err != nil {
		t.Fatal(err)
	}
	if !IsSealed(sealed) {
		t.Fatal("IsSealed 没有认出密文")
	}
	if KID(sealed) != "k1" {
		t.Fatalf("KID = %q, want %q", KID(sealed), "k1")
	}
	if KID("plain") != "" {
		t.Fatalf("明文的 KID = %q, want 空", KID("plain"))
	}
}
