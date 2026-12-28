package data_structure

import (
	"fmt"
	"strconv"
	"time"
)

// ObjectType identifies the value type stored in a Store. Future data
// structures add constants and typed fields in entry.
type ObjectType uint8

const (
	ObjectTypeNone ObjectType = iota
	ObjectTypeString
	ObjectTypeList
	// Future: ObjectTypeSet, ObjectTypeHash, ObjectTypeZSet.
)

// entry is one key's value plus its type and optional deadline. Expiry lives
// on the entry so any future type can share the same lazy expiry logic; only
// strings exist today. The zero expireAt means the key never expires.
type entry struct {
	typ      ObjectType
	str      string
	list     List
	expireAt time.Time
}

// expired reports whether the entry's deadline has passed. It is called only
// from the single event-loop goroutine.
func (e *entry) expired() bool {
	return !e.expireAt.IsZero() && !time.Now().Before(e.expireAt)
}

// Store is the single source of truth for keys. It is not concurrency-safe:
// every access must happen on the single event-loop goroutine. If a timer or
// cleanup goroutine is added that mutates the map, re-sync this invariant with
// a mutex or by moving expiry handling into that goroutine.
type Store struct {
	entries map[string]*entry
}

// NewStore returns an empty Store.
func NewStore() *Store {
	return &Store{entries: make(map[string]*entry)}
}

// SetString inserts or overwrites a string key without expiry, clearing any
// previous expiry.
func (s *Store) SetString(key, value string) {
	s.entries[key] = &entry{typ: ObjectTypeString, str: value}
}

// SetStringWithExpiry inserts or overwrites a string key with an expiry.
// expiryType is "EX" (seconds) or "PX" (milliseconds) and expiryTime is its
// numeric value. It returns an error for an unsupported type or non-numeric
// value before modifying the key.
func (s *Store) SetStringWithExpiry(key, value, expiryType, expiryTime string) error {
	var ttl time.Duration
	switch expiryType {
	case "EX":
		n, err := strconv.ParseInt(expiryTime, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid EX value %q: %w", expiryTime, err)
		}
		ttl = time.Duration(n) * time.Second
	case "PX":
		n, err := strconv.ParseInt(expiryTime, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid PX value %q: %w", expiryTime, err)
		}
		ttl = time.Duration(n) * time.Millisecond
	default:
		return fmt.Errorf("invalid expiry type %q", expiryType)
	}
	s.entries[key] = &entry{typ: ObjectTypeString, str: value}
	s.ExpireString(key, ttl)
	return nil
}

// GetString returns the value for a string key. Missing, non-string, or
// expired keys return false; an expired key is removed from the Store.
func (s *Store) GetString(key string) (string, bool) {
	e := s.entries[key]
	if e == nil || e.typ != ObjectTypeString {
		return "", false
	}
	if e.expired() {
		delete(s.entries, key)
		return "", false
	}
	return e.str, true
}

// Del removes key and reports whether it existed. An expired key is treated as
// missing and removed.
func (s *Store) Del(key string) bool {
	e := s.entries[key]
	if e == nil {
		return false
	}
	if e.expired() {
		delete(s.entries, key)
		return false
	}
	delete(s.entries, key)
	return true
}

// Type returns the stored type for key, or ObjectTypeNone when missing or
// logically expired. An expired key is removed.
func (s *Store) Type(key string) ObjectType {
	e := s.entries[key]
	if e == nil {
		return ObjectTypeNone
	}
	if e.expired() {
		delete(s.entries, key)
		return ObjectTypeNone
	}
	return e.typ
}

// ExpireString sets a ttl on a string key. A non-positive ttl deletes the key
// and returns true; a missing, non-string, or already expired key returns
// false. This is the storage primitive for future EXPIRE-style commands.
func (s *Store) ExpireString(key string, ttl time.Duration) bool {
	e := s.entries[key]
	if e == nil || e.typ != ObjectTypeString {
		return false
	}
	if e.expired() {
		delete(s.entries, key)
		return false
	}
	if ttl <= 0 {
		delete(s.entries, key)
		return true
	}
	e.expireAt = time.Now().Add(ttl)
	return true
}

// TTLString returns remaining seconds: -1 with no expiry, -2 when missing,
// non-string, or expired (and an expired key is removed).
func (s *Store) TTLString(key string) int64 {
	e := s.entries[key]
	if e == nil || e.typ != ObjectTypeString {
		return -2
	}
	if e.expired() {
		delete(s.entries, key)
		return -2
	}
	if e.expireAt.IsZero() {
		return -1
	}
	remaining := time.Until(e.expireAt)
	if remaining <= 0 {
		delete(s.entries, key)
		return -2
	}
	return int64(remaining / time.Second)
}

// PersistString removes the expiry. It returns false when the key is missing,
// non-string, expired, or has no expiry.
func (s *Store) PersistString(key string) bool {
	e := s.entries[key]
	if e == nil || e.typ != ObjectTypeString {
		return false
	}
	if e.expireAt.IsZero() {
		return false
	}
	if e.expired() {
		delete(s.entries, key)
		return false
	}
	e.expireAt = time.Time{}
	return true
}
