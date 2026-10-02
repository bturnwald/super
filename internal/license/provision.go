package license

import "sync"

// ProvisionStep is the current step in the activation wizard flow.
type ProvisionStep string

const (
	StepIdle         ProvisionStep = "idle"
	StepLoggingIn    ProvisionStep = "logging_in"
	StepProvisioning ProvisionStep = "provisioning"
	StepComplete     ProvisionStep = "complete"
	StepError        ProvisionStep = "error"
)

// ProvisionState is thread-safe state shared between activation HTTP handlers
// and the main provisioning goroutine. The session token is held in memory only —
// it is never written to disk.
//
// It also carries the break-glass account collected by the wizard, held until
// provisioning succeeds and then written in the same request. Deferring the
// write is what keeps the supervisor from ever exposing an unauthenticated
// "create the first owner" endpoint: by the time the API is reachable in
// licensed mode, the account already exists.
//
// pendingOwner is an opaque value produced by localuser.PrepareAccount, so what
// sits in memory for the length of the wizard is a password hash and not a
// password. It is typed as any to keep this package free of a dependency on the
// local account service.
type ProvisionState struct {
	mu           sync.RWMutex
	step         ProvisionStep
	detail       string
	sessionToken string
	pendingOwner any
	ConfigDir    string
	InstanceID   string
	done         chan struct{}
}

// SetPendingOwner stores the break-glass account to create once the instance is
// licensed.
func (s *ProvisionState) SetPendingOwner(account any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pendingOwner = account
}

// PendingOwner returns the account awaiting creation, or nil.
func (s *ProvisionState) PendingOwner() any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pendingOwner
}

// ClearPendingOwner drops the held account once it has been written.
func (s *ProvisionState) ClearPendingOwner() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pendingOwner = nil
}

func NewProvisionState(configDir, instanceID string) *ProvisionState {
	return &ProvisionState{
		step:       StepIdle,
		ConfigDir:  configDir,
		InstanceID: instanceID,
		done:       make(chan struct{}),
	}
}

func (s *ProvisionState) Step() ProvisionStep {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.step
}

func (s *ProvisionState) Detail() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.detail
}

func (s *ProvisionState) SetStep(step ProvisionStep, detail string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.step = step
	s.detail = detail
}

func (s *ProvisionState) SetSessionToken(tok string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessionToken = tok
}

func (s *ProvisionState) SessionToken() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessionToken
}

// Done returns a channel closed when provisioning completes successfully.
func (s *ProvisionState) Done() <-chan struct{} {
	return s.done
}

// SignalDone closes the done channel; safe to call only once.
func (s *ProvisionState) SignalDone() {
	close(s.done)
}
