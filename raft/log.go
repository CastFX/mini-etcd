package raft

import (
	"cmp"
	"slices"
)

func NewLog() *Log {
	return &Log{entries: make([]Entry, 0)}
}

func (l *Log) LastIndex() Index {
	if len(l.entries) == 0 {
		return 0
	}

	return l.entries[len(l.entries)-1].Index
}

func (l *Log) LastTerm() Term {
	if len(l.entries) == 0 {
		return 0
	}

	return l.entries[len(l.entries)-1].Term
}

// Missing entries return 0 instead of failing, so callers can compare terms
// for any index a peer sends without checking bounds first.
func (l *Log) Term(i Index) Term {
	if i == 0 || int(i) > int(l.LastIndex()) {
		return 0
	}

	return l.entries[int(i)-1].Term
}

// hi is clamped so a leader can ask for "everything from nextIndex" without
// knowing the log length. The result is a copy because it ends up in RPC
// messages, and the log reuses its backing array when truncating.
func (l *Log) Slice(lo, hi Index) []Entry {
	if lo < 1 || lo > hi || int(lo) > len(l.entries) {
		return nil
	}

	hi = min(Index(len(l.entries)), hi)
	return slices.Clone(l.entries[lo-1 : hi])
}

// AppendEntries consistency check. prevIndex 0 always matches because
// nothing comes before the first entry.
func (l *Log) Matches(prevIndex Index, prevTerm Term) bool {
	if prevIndex == 0 {
		return true
	}

	return l.Term(prevIndex) == prevTerm
}

// Used to drop entries from a deposed leader that conflict with the current one.
func (l *Log) TruncateFrom(i Index) {
	if i < 1 || int(i) > len(l.entries) {
		return
	}
	l.entries = l.entries[:i-1]
}

// Entries already present with the same term are skipped rather than
// rewritten: a delayed or duplicated AppendEntries must not truncate entries
// that arrived after it. Only a term conflict truncates.
// Unsorted input or a gap is a caller bug, so it panics.
func (l *Log) Append(ents []Entry) {
	isSorted := slices.IsSortedFunc(ents, func(e1 Entry, e2 Entry) int {
		return cmp.Compare(e1.Index, e2.Index)
	})
	if !isSorted {
		panic("input entries log to append not sorted")
	}

	for _, e := range ents {
		if e.Index <= l.LastIndex() {
			if l.Matches(e.Index, e.Term) {
				continue
			}
			l.TruncateFrom(e.Index)
		}

		if e.Index > l.LastIndex()+1 {
			panic("entry index will create a gap in the entry log")
		}

		l.entries = append(l.entries, e)
	}
}

func (l *Log) All() []Entry {
	return slices.Clone(l.entries)
}
