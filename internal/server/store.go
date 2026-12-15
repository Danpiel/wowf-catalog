package server

import (
	"log"
	"sync"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
)

// Store is the current snapshot and the answers made from it (made again when the snapshot changes). Base is the
// snapshot read from GitHub; Merge (the portal's) adds the published uploads to it.
type Store struct {
	mu    sync.Mutex
	base  *catalog.Snapshot
	snap  *catalog.Snapshot
	cache map[string][]byte
	gen   int // counts the snapshots, so an answer made from an old one is not kept
	Merge func(base *catalog.Snapshot) (*catalog.Snapshot, error)
}

// NewStore is a Store with that snapshot (nil: none yet).
func NewStore(snap *catalog.Snapshot) *Store {
	s := &Store{cache: map[string][]byte{}}
	if snap != nil {
		s.Set(snap)
	}
	return s
}

// Set puts a new base snapshot in.
func (s *Store) Set(base *catalog.Snapshot) {
	s.mu.Lock()
	s.base = base
	s.mu.Unlock()
	s.Rebuild()
}

// Rebuild makes the snapshot again from the base (the uploads changed).
func (s *Store) Rebuild() {
	s.mu.Lock()
	base, merge := s.base, s.Merge
	s.mu.Unlock()
	snap := base
	if merge != nil && base != nil {
		merged, err := merge(base)
		if err != nil {
			log.Printf("wowf: adding the uploads failed: %v", err) // (the GitHub part of the catalog still works)
		} else {
			snap = merged
		}
	}
	s.mu.Lock()
	s.snap = snap
	s.cache = map[string][]byte{}
	s.gen++
	s.mu.Unlock()
}

// Snapshot is the current snapshot, nil before the first one.
func (s *Store) Snapshot() *catalog.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snap
}

// Base is the snapshot read from GitHub, nil before the first one.
func (s *Store) Base() *catalog.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.base
}

// Get is the answer under key, made by make from the current snapshot when it is not cached yet.
func (s *Store) Get(key string, make func(*catalog.Snapshot) []byte) []byte {
	s.mu.Lock()
	snap, gen, cached := s.snap, s.gen, s.cache[key]
	s.mu.Unlock()
	if cached != nil {
		return cached
	}
	value := make(snap)
	s.mu.Lock()
	if s.gen == gen {
		s.cache[key] = value
	}
	s.mu.Unlock()
	return value
}
