package data_structure

import "testing"

func TestListPushLen(t *testing.T) {
	var l List
	if got := l.Push("a", "b"); got != 2 {
		t.Fatalf("Push = %d, want 2", got)
	}
	if got := l.Len(); got != 2 {
		t.Fatalf("Len = %d, want 2", got)
	}
}

func TestStoreRPushCreatesAndAppends(t *testing.T) {
	s := NewStore()
	if n, ok := s.RPush("list_key", "element"); !ok || n != 1 {
		t.Fatalf("first RPush = %d, %v; want 1, true", n, ok)
	}
	if n, ok := s.RPush("list_key", "bar"); !ok || n != 2 {
		t.Fatalf("second RPush = %d, %v; want 2, true", n, ok)
	}
	if got := s.Type("list_key"); got != ObjectTypeList {
		t.Fatalf("Type = %v, want ObjectTypeList", got)
	}
}

func TestStoreRPushWrongType(t *testing.T) {
	s := NewStore()
	s.SetString("str_key", "v")
	if n, ok := s.RPush("str_key", "x"); ok || n != 0 {
		t.Fatalf("RPush on string = %d, %v; want 0, false", n, ok)
	}
}
