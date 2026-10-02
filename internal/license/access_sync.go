package license

import (
	"bas-supervisor/internal/access"
	"bas-supervisor/internal/cloudlink"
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

// accessSyncInterval is how quickly a revocation made in the cloud console
// reaches this supervisor. Sessions last 24h, so anything on this order shrinks
// the exposure window from a day to minutes without polling aggressively.
const accessSyncInterval = 5 * time.Minute

// SetLocalPolicy applies the cloud's local-accounts setting for this instance.
// Supplied by the local account service; may be nil on a build without one.
type SetLocalPolicy func(enabled bool)

// AccessSyncLoop keeps the cached access list current, so revoked users and
// changed passwords stop working here without waiting for their token to
// expire. It also carries the instance's local-accounts policy down from the
// console. It runs once immediately, then every accessSyncInterval.
//
// Failures leave the previous list and policy in place: a cloud outage must not
// revoke everyone's access to a building controller.
func AccessSyncLoop(ctx context.Context, configDir, instanceID string, licState *LiveState, list *access.List, setPolicy SetLocalPolicy, link *cloudlink.Status) {
	client := &http.Client{Timeout: 15 * time.Second}
	ticker := time.NewTicker(accessSyncInterval)
	defer ticker.Stop()

	syncAccess(ctx, client, configDir, instanceID, licState, list, setPolicy, link)

	for {
		select {
		case <-ticker.C:
			syncAccess(ctx, client, configDir, instanceID, licState, list, setPolicy, link)
		case <-ctx.Done():
			return
		}
	}
}

type accessMember struct {
	UserID       string `json:"user_id"`
	Role         string `json:"role"`
	TokenVersion int    `json:"token_version"`
}

func syncAccess(ctx context.Context, client *http.Client, configDir, instanceID string, licState *LiveState, list *access.List, setPolicy SetLocalPolicy, link *cloudlink.Status) {
	if !licState.Licensed() {
		return
	}

	raw, err := os.ReadFile(filepath.Join(configDir, "license.jwt"))
	if err != nil {
		return
	}

	url := fmt.Sprintf("%s/v1/instances/%s/access", heartbeatCloudURL, instanceID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(raw)))

	resp, err := client.Do(req)
	if err != nil {
		link.Failure(err.Error())
		log.Printf("access sync: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		link.Failure(fmt.Sprintf("cloud returned %d", resp.StatusCode))
		log.Printf("access sync: cloud returned %d", resp.StatusCode)
		return
	}

	var result struct {
		Members []accessMember `json:"members"`
		// Pointer so a cloud that has not shipped this field yet leaves the
		// policy alone instead of reading as "disabled" and locking every local
		// operator out on the next sync.
		LocalAccountsEnabled *bool `json:"local_accounts_enabled"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		link.Failure("decode: " + err.Error())
		log.Printf("access sync: decode: %v", err)
		return
	}
	link.Success()

	if setPolicy != nil && result.LocalAccountsEnabled != nil {
		setPolicy(*result.LocalAccountsEnabled)
	}

	// An instance always has at least an owner. An empty list means something
	// went wrong upstream, and applying it would lock everyone out.
	if len(result.Members) == 0 {
		log.Printf("access sync: cloud returned no members — keeping previous list")
		return
	}

	entries := make(map[string]int, len(result.Members))
	for _, m := range result.Members {
		entries[m.UserID] = m.TokenVersion
	}

	first := !list.Populated()
	list.Set(entries)
	if first {
		log.Printf("access sync: %d user(s) may sign in to this supervisor", len(entries))
	}
}
