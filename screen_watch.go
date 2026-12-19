package main

// screenWatchState requires consecutive changes before releasing touch.
// Its caller serializes access with drawing and framebuffer capture.
type screenWatchState struct {
	armed bool
	bad   int
}

func (s *screenWatchState) reset() {
	s.armed = false
	s.bad = 0
}

func (s *screenWatchState) observe(changed bool) bool {
	if !s.armed || !changed {
		s.bad = 0
		return false
	}
	s.bad++
	return s.bad >= 3
}
