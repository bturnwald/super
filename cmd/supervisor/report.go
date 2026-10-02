package main

import (
	"bas-supervisor/internal/license"
	"bas-supervisor/internal/localuser"
)

// localReporter adapts the local account service to license.Reporter.
//
// The adapter lives here rather than in either package so that localuser does
// not have to know about the heartbeat and license does not have to know about
// local accounts. It exists to give the cloud console the one thing that keeps
// local accounts from rotting the way they do on every other BAS platform: a
// fleet-wide view of who has one and when they last used it.
type localReporter struct{ svc *localuser.Service }

func (r localReporter) LocalAccounts() ([]license.LocalAccount, error) {
	users, err := r.svc.Roster()
	if err != nil {
		return nil, err
	}
	out := make([]license.LocalAccount, 0, len(users))
	for _, u := range users {
		a := license.LocalAccount{
			ID:         u.ID,
			Email:      u.Email,
			Name:       u.Name,
			Role:       u.Role,
			Disabled:   u.Disabled,
			BreakGlass: u.BreakGlass,
			CreatedAt:  u.CreatedAt.Unix(),
		}
		if !u.LastLoginAt.IsZero() {
			a.LastLoginAt = u.LastLoginAt.Unix()
		}
		out = append(out, a)
	}
	return out, nil
}

func (r localReporter) PendingAuthEvents(limit int) ([]license.AuthEventReport, error) {
	events, err := r.svc.PendingEvents(limit)
	if err != nil {
		return nil, err
	}
	out := make([]license.AuthEventReport, 0, len(events))
	for _, e := range events {
		out = append(out, license.AuthEventReport{
			ID:         e.ID,
			Timestamp:  e.Timestamp.Unix(),
			Kind:       e.Kind,
			Source:     e.Source,
			UserID:     e.UserID,
			Email:      e.Email,
			RemoteAddr: e.RemoteAddr,
			Detail:     e.Detail,
		})
	}
	return out, nil
}

func (r localReporter) MarkAuthEventsReported(ids []int64) error {
	return r.svc.MarkEventsReported(ids)
}
