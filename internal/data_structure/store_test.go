package data_structure

import (
	"testing"
	"time"
)

func TestStoreSetGet(t *testing.T) {
	s := NewStore()
	s.SetString("f", "bar")
	got, ok := s.GetString("f")
	if !ok || got != "bar" {
		t.Fatalf("GetString(f) = %q, %v; want bar, true", got, ok)
	}
}

func TestStoreMissing(t *testing.T) {
	s := NewStore()
	if got, ok := s.GetString("missing"); ok || got != "" {
		t.Fatalf("GetString(missing) = %q, %v; want empty, false", got, ok)
	}
	if s.Type("missing") != ObjectTypeNone {
		t.Fatalf("Type(missing) = %v, want None", s.Type("missing"))
	}
}

func TestStoreEmptyValueIsNotMissing(t *testing.T) {
	s := NewStore()
	s.SetString("empty", "")
	got, ok := s.GetString("empty")
	if !ok || got != "" {
		t.Fatalf("GetString(empty) = %q, %v; want empty, true", got, ok)
	}
}

func TestStoreOverwrite(t *testing.T) {
	s := NewStore()
	s.SetString("k", "v1")
	s.SetString("k", "v2")
	if got, ok := s.GetString("k"); !ok || got != "v2" {
		t.Fatalf("GetString(k) = %q, %v; want v2, true", got, ok)
	}
}

func TestStoreDel(t *testing.T) {
	s := NewStore()
	s.SetString("k", "v")
	if !s.Del("k") {
		t.Fatal("Del(k) = false, want true")
	}
	if s.Del("k") {
		t.Fatal("second Del(k) = true, want false")
	}
	if _, ok := s.GetString("k"); ok {
		t.Fatal("GetString(k) after Del = present, want missing")
	}
	if s.Type("k") != ObjectTypeNone {
		t.Fatalf("Type(k) after Del = %v, want None", s.Type("k"))
	}
}

func TestStoreType(t *testing.T) {
	s := NewStore()
	s.SetString("f", "bar")
	if got := s.Type("f"); got != ObjectTypeString {
		t.Fatalf("Type(f) = %v, want String", got)
	}
}

func TestStoreExpireAndTTL(t *testing.T) {
	s := NewStore()
	s.SetString("k", "v")
	if got := s.TTLString("k"); got != -1 {
		t.Fatalf("TTLString(no expiry) = %d, want -1", got)
	}
	if !s.ExpireString("k", 200*time.Millisecond) {
		t.Fatal("ExpireString(k) = false, want true")
	}
	if got := s.TTLString("k"); got < 0 || got > 1 {
		t.Fatalf("TTLString(after ExpireString 200ms) = %d, want 0 or 1", got)
	}
	time.Sleep(300 * time.Millisecond)
	if _, ok := s.GetString("k"); ok {
		t.Fatal("GetString(expired key) = present, want missing")
	}
	if got := s.TTLString("k"); got != -2 {
		t.Fatalf("TTLString(expired) = %d, want -2", got)
	}
}

func TestStoreExpireMissing(t *testing.T) {
	s := NewStore()
	if s.ExpireString("nope", time.Second) {
		t.Fatal("ExpireString(missing) = true, want false")
	}
	if got := s.TTLString("nope"); got != -2 {
		t.Fatalf("TTLString(missing) = %d, want -2", got)
	}
}

func TestStoreExpireZeroDeletes(t *testing.T) {
	s := NewStore()
	s.SetString("k", "v")
	if !s.ExpireString("k", 0) {
		t.Fatal("ExpireString(k, 0) = false, want true")
	}
	if _, ok := s.GetString("k"); ok {
		t.Fatal("GetString(k) after ExpireString 0 = present, want missing")
	}
	if got := s.TTLString("k"); got != -2 {
		t.Fatalf("TTLString(k) after ExpireString 0 = %d, want -2", got)
	}
	if s.ExpireString("k", time.Second) {
		t.Fatal("ExpireString(missing, 1s) = true, want false")
	}
}

func TestStorePersist(t *testing.T) {
	s := NewStore()
	s.SetString("k", "v")
	if s.PersistString("k") {
		t.Fatal("PersistString(no expiry) = true, want false")
	}
	if !s.ExpireString("k", time.Minute) {
		t.Fatal("ExpireString(k) = false, want true")
	}
	if !s.PersistString("k") {
		t.Fatal("PersistString(k) = false, want true")
	}
	if got := s.TTLString("k"); got != -1 {
		t.Fatalf("TTLString(after PersistString) = %d, want -1", got)
	}
	if s.PersistString("k") {
		t.Fatal("second PersistString(no expiry) = true, want false")
	}
}

func TestStoreSetClearsExpiry(t *testing.T) {
	s := NewStore()
	s.SetString("k", "v1")
	s.ExpireString("k", 50*time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	s.SetString("k", "v2")
	if got := s.TTLString("k"); got != -1 {
		t.Fatalf("TTLString(k) after overwrite = %d, want -1 (SET should clear expiry)", got)
	}
	if got, ok := s.GetString("k"); !ok || got != "v2" {
		t.Fatalf("GetString(k) after overwrite = %q, %v; want v2, true", got, ok)
	}
	time.Sleep(100 * time.Millisecond)
	if got, ok := s.GetString("k"); !ok || got != "v2" {
		t.Fatalf("GetString(k) after old expiry = %q, %v; want v2, true (SET should clear expiry)", got, ok)
	}
}

func TestStoreExpiredExpireDoesNotResurrect(t *testing.T) {
	s := NewStore()
	s.SetString("k", "v")
	s.ExpireString("k", 20*time.Millisecond)
	time.Sleep(40 * time.Millisecond)
	if s.ExpireString("k", time.Second) {
		t.Fatal("ExpireString(expired key) = true, want false")
	}
	if _, ok := s.GetString("k"); ok {
		t.Fatal("GetString(expired key) = present, want missing")
	}
}

func TestStoreTypeExpired(t *testing.T) {
	s := NewStore()
	s.SetString("k", "v")
	s.ExpireString("k", 20*time.Millisecond)
	time.Sleep(40 * time.Millisecond)
	if got := s.Type("k"); got != ObjectTypeNone {
		t.Fatalf("Type(expired key) = %v, want None", got)
	}
	if _, ok := s.GetString("k"); ok {
		t.Fatal("GetString(expired key) = present, want missing")
	}
}

func TestStoreDelExpired(t *testing.T) {
	s := NewStore()
	s.SetString("k", "v")
	s.ExpireString("k", 20*time.Millisecond)
	time.Sleep(40 * time.Millisecond)
	if s.Del("k") {
		t.Fatal("Del(expired key) = true, want false")
	}
	if _, ok := s.GetString("k"); ok {
		t.Fatal("GetString(expired key) = present, want missing")
	}
}

func TestStorePersistExpired(t *testing.T) {
	s := NewStore()
	s.SetString("k", "v")
	s.ExpireString("k", 20*time.Millisecond)
	time.Sleep(40 * time.Millisecond)
	if s.PersistString("k") {
		t.Fatal("PersistString(expired key) = true, want false")
	}
	if _, ok := s.GetString("k"); ok {
		t.Fatal("GetString(expired key) = present, want missing")
	}
}
