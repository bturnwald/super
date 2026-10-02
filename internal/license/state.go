package license

import "sync/atomic"

// LiveState holds the current license validation result and can be updated
// atomically after an OTP activation without restarting the server.
type LiveState struct {
	result atomic.Pointer[ValidationResult]
}

func NewLiveState(initial ValidationResult) *LiveState {
	s := &LiveState{}
	r := initial
	s.result.Store(&r)
	return s
}

func (s *LiveState) Get() ValidationResult {
	if r := s.result.Load(); r != nil {
		return *r
	}
	return ValidationResult{State: StateProvisioning, Reason: "not initialised"}
}

func (s *LiveState) Set(r ValidationResult) {
	s.result.Store(&r)
}

func (s *LiveState) Licensed() bool {
	return s.Get().State == StateLicensed
}
