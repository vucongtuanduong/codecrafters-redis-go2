package data_structure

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
