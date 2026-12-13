package runproject

import (
	"crypto/sha256"
	"strings"
	"sync"
)

func sum256(b []byte) [32]byte { return sha256.Sum256(b) }

// syncBuffer is a strings.Builder safe for the server goroutine and the test.
type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
