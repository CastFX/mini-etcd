package raft

import (
	"slices"
	"testing"
)

// Fills entries directly so tests of other methods don't depend on Append.
func logWithTerms(terms ...Term) *Log {
	l := NewLog()
	for i, t := range terms {
		l.entries = append(l.entries, Entry{Index: Index(i + 1), Term: t})
	}
	return l
}

func terms(ents []Entry) []Term {
	out := make([]Term, len(ents))
	for i, e := range ents {
		out[i] = e.Term
	}
	return out
}

func TestEmptyLog(t *testing.T) {
	l := NewLog()
	if l.LastIndex() != 0 || l.LastTerm() != 0 {
		t.Fatalf("empty log: LastIndex=%d LastTerm=%d, want 0 0", l.LastIndex(), l.LastTerm())
	}
	if got := l.Term(1); got != 0 {
		t.Fatalf("Term(1) on empty log = %d, want 0", got)
	}
	if got := l.Slice(1, 5); got != nil {
		t.Fatalf("Slice(1,5) on empty log = %v, want nil", got)
	}
}

func TestLastIndexAndTerm(t *testing.T) {
	l := logWithTerms(1, 1, 2)
	if l.LastIndex() != 3 || l.LastTerm() != 2 {
		t.Fatalf("LastIndex=%d LastTerm=%d, want 3 2", l.LastIndex(), l.LastTerm())
	}
}

func TestTerm(t *testing.T) {
	l := logWithTerms(1, 2, 3)
	tests := []struct {
		i    Index
		want Term
	}{
		{0, 0},
		{1, 1},
		{3, 3},
		{4, 0},
	}
	for _, tt := range tests {
		if got := l.Term(tt.i); got != tt.want {
			t.Errorf("Term(%d) = %d, want %d", tt.i, got, tt.want)
		}
	}
}

func TestSlice(t *testing.T) {
	l := logWithTerms(1, 2, 3, 4)
	tests := []struct {
		name   string
		lo, hi Index
		want   []Term
	}{
		{"single", 2, 2, []Term{2}},
		{"middle", 2, 3, []Term{2, 3}},
		{"whole", 1, 4, []Term{1, 2, 3, 4}},
		{"hi clamped", 3, 100, []Term{3, 4}},
		{"lo zero", 0, 2, nil},
		{"lo past end", 5, 6, nil},
		{"lo greater than hi", 3, 2, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := l.Slice(tt.lo, tt.hi)
			if tt.want == nil {
				if got != nil {
					t.Fatalf("Slice(%d,%d) = %v, want nil", tt.lo, tt.hi, got)
				}
				return
			}
			if !slices.Equal(terms(got), tt.want) {
				t.Fatalf("Slice(%d,%d) terms = %v, want %v", tt.lo, tt.hi, terms(got), tt.want)
			}
		})
	}
}

func TestSliceReturnsCopy(t *testing.T) {
	l := logWithTerms(1, 2)
	s := l.Slice(1, 2)
	s[0].Term = 99
	if l.Term(1) != 1 {
		t.Fatalf("mutating Slice result changed the log: Term(1) = %d", l.Term(1))
	}
}

func TestMatches(t *testing.T) {
	l := logWithTerms(1, 2)
	tests := []struct {
		prevIndex Index
		prevTerm  Term
		want      bool
	}{
		{0, 0, true},
		{0, 5, true},
		{2, 2, true},
		{2, 1, false},
		{3, 2, false},
	}
	for _, tt := range tests {
		if got := l.Matches(tt.prevIndex, tt.prevTerm); got != tt.want {
			t.Errorf("Matches(%d,%d) = %v, want %v", tt.prevIndex, tt.prevTerm, got, tt.want)
		}
	}
}

func TestTruncateFrom(t *testing.T) {
	tests := []struct {
		name string
		i    Index
		want []Term
	}{
		{"from first", 1, []Term{}},
		{"from middle", 2, []Term{1}},
		{"from last", 3, []Term{1, 2}},
		{"zero is no-op", 0, []Term{1, 2, 3}},
		{"past end is no-op", 4, []Term{1, 2, 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := logWithTerms(1, 2, 3)
			l.TruncateFrom(tt.i)
			if got := terms(l.All()); !slices.Equal(got, tt.want) {
				t.Fatalf("after TruncateFrom(%d) terms = %v, want %v", tt.i, got, tt.want)
			}
		})
	}
}

func TestAppend(t *testing.T) {
	tests := []struct {
		name  string
		start []Term
		ents  []Entry
		want  []Term
	}{
		{
			name: "to empty log",
			ents: []Entry{{Index: 1, Term: 1}, {Index: 2, Term: 1}},
			want: []Term{1, 1},
		},
		{
			name:  "after existing",
			start: []Term{1},
			ents:  []Entry{{Index: 2, Term: 2}},
			want:  []Term{1, 2},
		},
		{
			name:  "duplicates are skipped",
			start: []Term{1, 2, 3},
			ents:  []Entry{{Index: 2, Term: 2}},
			want:  []Term{1, 2, 3},
		},
		{
			name:  "overlap then new",
			start: []Term{1, 2},
			ents:  []Entry{{Index: 2, Term: 2}, {Index: 3, Term: 2}},
			want:  []Term{1, 2, 2},
		},
		{
			name:  "conflict truncates the tail",
			start: []Term{1, 1, 1, 1},
			ents:  []Entry{{Index: 2, Term: 2}},
			want:  []Term{1, 2},
		},
		{
			name:  "empty input",
			start: []Term{1},
			ents:  nil,
			want:  []Term{1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := logWithTerms(tt.start...)
			l.Append(tt.ents)
			if got := terms(l.All()); !slices.Equal(got, tt.want) {
				t.Fatalf("terms = %v, want %v", got, tt.want)
			}
			for i, e := range l.All() {
				if e.Index != Index(i+1) {
					t.Fatalf("entry at position %d has Index %d, want %d", i, e.Index, i+1)
				}
			}
		})
	}
}

func TestAppendPanics(t *testing.T) {
	tests := []struct {
		name string
		ents []Entry
	}{
		{"unsorted", []Entry{{Index: 2, Term: 1}, {Index: 1, Term: 1}}},
		{"gap", []Entry{{Index: 3, Term: 1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("Append(%v) did not panic", tt.ents)
				}
			}()
			logWithTerms(1).Append(tt.ents)
		})
	}
}

func TestAllReturnsCopy(t *testing.T) {
	l := logWithTerms(1)
	all := l.All()
	all[0].Term = 99
	if l.Term(1) != 1 {
		t.Fatalf("mutating All result changed the log: Term(1) = %d", l.Term(1))
	}
}
