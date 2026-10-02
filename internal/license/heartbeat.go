package license

import (
	"bas-supervisor/internal/cloudlink"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Injected at build time via build.ps1 — do not hardcode here.
var heartbeatCloudURL = "https://api.stratum.ecologik.io"

// CloudURL returns the Stratum cloud this build was compiled against. Two
// binaries with the same version string but different clouds behave very
// differently, so `supervisor.exe -version` reports it.
func CloudURL() string { return heartbeatCloudURL }

// platformVersion is injected at build time via build.ps1.
var platformVersion = "alpha-0.1"

// PlatformVersion returns the running binary's version string.
//
// This is the only version anything should report. The value in a license JWT
// is whatever was current when the instance was provisioned and does not move
// when the binary is upgraded, so reading it would quietly misreport every
// upgraded supervisor in the fleet.
func PlatformVersion() string { return platformVersion }

// maxEventsPerHeartbeat bounds the audit backlog one heartbeat carries. A
// supervisor that has been offline for a week drains its queue over successive
// beats rather than sending one enormous request.
const maxEventsPerHeartbeat = 50

// LocalAccount is one local account as reported to the cloud console.
//
// Passwords and hashes are never included. The point of shipping this roster is
// visibility, not replication: an integrator should be able to see every local
// account across their fleet from one screen, which is the control Niagara
// sites have never had and the reason local accounts there quietly rot.
type LocalAccount struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	Name        string `json:"name,omitempty"`
	Role        string `json:"role"`
	Disabled    bool   `json:"disabled"`
	BreakGlass  bool   `json:"break_glass"`
	CreatedAt   int64  `json:"created_at"`
	LastLoginAt int64  `json:"last_login_at,omitempty"`
}

// AuthEventReport is one sign-in audit entry on its way to the cloud console.
type AuthEventReport struct {
	ID         int64  `json:"id"`
	Timestamp  int64  `json:"ts"`
	Kind       string `json:"kind"`
	Source     string `json:"source"`
	UserID     string `json:"user_id,omitempty"`
	Email      string `json:"email,omitempty"`
	RemoteAddr string `json:"remote_addr,omitempty"`
	Detail     string `json:"detail,omitempty"`
}

// Reporter supplies the local-account state each heartbeat carries. It is
// optional: pass nil and the heartbeat degrades to reporting platform version
// only, which is what a build without a local user store does.
type Reporter interface {
	LocalAccounts() ([]LocalAccount, error)
	PendingAuthEvents(limit int) ([]AuthEventReport, error)
	MarkAuthEventsReported(ids []int64) error
}

// HeartbeatLoop sends a heartbeat to the cloud immediately on start, then
// every 60 seconds while licensed. Stops when ctx is cancelled.
func HeartbeatLoop(ctx context.Context, configDir, instanceID string, licState *LiveState, rep Reporter, link *cloudlink.Status) {
	client := &http.Client{Timeout: 15 * time.Second}
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	sendHeartbeat(ctx, client, configDir, instanceID, licState, rep, link)

	for {
		select {
		case <-ticker.C:
			sendHeartbeat(ctx, client, configDir, instanceID, licState, rep, link)
		case <-ctx.Done():
			return
		}
	}
}

func sendHeartbeat(ctx context.Context, client *http.Client, configDir, instanceID string, licState *LiveState, rep Reporter, link *cloudlink.Status) {
	if !licState.Licensed() {
		return
	}

	raw, err := os.ReadFile(filepath.Join(configDir, "license.jwt"))
	if err != nil {
		return
	}
	jwtToken := strings.TrimSpace(string(raw))

	payload := map[string]any{"platform_version": platformVersion}

	var sentEventIDs []int64
	if rep != nil {
		if accounts, err := rep.LocalAccounts(); err != nil {
			log.Printf("heartbeat: read local accounts: %v", err)
		} else {
			payload["local_accounts"] = accounts
		}
		if events, err := rep.PendingAuthEvents(maxEventsPerHeartbeat); err != nil {
			log.Printf("heartbeat: read auth events: %v", err)
		} else if len(events) > 0 {
			payload["auth_events"] = events
			sentEventIDs = make([]int64, len(events))
			for i, e := range events {
				sentEventIDs[i] = e.ID
			}
		}
	}

	body, _ := json.Marshal(payload)
	url := fmt.Sprintf("%s/v1/instances/%s/heartbeat", heartbeatCloudURL, instanceID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+jwtToken)

	resp, err := client.Do(req)
	if err != nil {
		link.Failure(err.Error())
		log.Printf("heartbeat: %v", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		link.Failure(fmt.Sprintf("cloud returned %d", resp.StatusCode))
		log.Printf("heartbeat: cloud returned %d", resp.StatusCode)
		return
	}
	link.Success()

	// Events are marked reported only after the cloud accepts the beat that
	// carried them, so a failed send retries rather than losing the trail.
	if rep != nil && len(sentEventIDs) > 0 {
		if err := rep.MarkAuthEventsReported(sentEventIDs); err != nil {
			log.Printf("heartbeat: mark auth events reported: %v", err)
		}
	}
}
