package raft

// Index and Term start at 1 so that 0 can stand for "empty log" in
// RequestVote and AppendEntries without a separate flag.
type Index uint64
type Term uint64

type EntryType uint8

type Entry struct {
	Term  Term
	Index Index
	Type  EntryType
	Data  []byte
}

// entries has no gaps and starts at index 1, so an entry is looked up
// at entries[i-1] without searching.
type Log struct {
	entries []Entry
}
