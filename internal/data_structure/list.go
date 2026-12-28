package data_structure

import (
	"errors"
	"strconv"
)

// List is an ordered list of strings backed by a slice.
type List []string

// Push appends values to the list and returns the new length.
func (l *List) Push(values ...string) int {
	*l = append(*l, values...)
	return len(*l)
}

// Len returns the number of elements in the list.
func (l List) Len() int { return len(l) }

// RPush appends values to the list stored at key, creating the list when it
// does not exist, and returns the new length. It reports ok=false when key
// holds a non-list value.
func (s *Store) RPush(key string, values ...string) (int, bool) {
	e := s.entries[key]
	if e != nil && e.expired() {
		delete(s.entries, key)
		e = nil
	}
	if e != nil && e.typ != ObjectTypeList {
		return 0, false
	}
	if e == nil {
		e = &entry{typ: ObjectTypeList}
		s.entries[key] = e
	}
	e.list.Push(values...)
	return e.list.Len(), true
}

var (
	errWrongType = errors.New("ERR WRONGTYPE Operation against a key holding the wrong kind of value")
	errIndex     = errors.New("ERR value is not an integer or out of range")
)

func (s *Store) LRANGE(key, startIndexString, endIndexString string) ([]string, error) {
	e := s.entries[key]
	if e != nil && e.expired() {
		delete(s.entries, key)
		e = nil
	}
	if e == nil {
		return []string{}, nil
	}
	if e.typ != ObjectTypeList {
		return nil, errWrongType
	}

	start, err := strconv.Atoi(startIndexString)
	if err != nil {
		return nil, errIndex
	}
	end, err := strconv.Atoi(endIndexString)
	if err != nil {
		return nil, errIndex
	}

	n := e.list.Len()
	if start < 0 || end < 0 { // optional, Redis-style negative index
		if start < 0 {
			start += n
			if start < 0 {
				start = 0
			}
		}
		if end < 0 {
			end += n
		}
		if end < 0 {
			end = -1
		}
	}
	if start >= n {
		return []string{}, nil
	}
	if end >= n {
		end = n - 1
	}
	if start > end {
		return []string{}, nil
	}
	return e.list[start : end+1], nil
}
