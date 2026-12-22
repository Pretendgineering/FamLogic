package main

import (
	"io"
	"sync"
)

// syncWriter lets the server's background loops share one log writer. Each loop
// reports its own problems from its own goroutine, and a plain buffer or file
// writer is not safe for that.
type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}
