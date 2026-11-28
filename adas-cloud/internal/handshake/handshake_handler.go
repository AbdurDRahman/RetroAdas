// Package handshake implements POST /v1/devices/handshake — the once-at-boot
// identity check (docs/design.md sections 7 and 8).
package handshake

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/AbdurDRahman/RetroAdas/adas-cloud/internal/devices"
)

// The two ways a handshake is refused. The HTTP handler (C-105) maps them to
// status codes; it never has to know how authentication works.
var (
	// ErrUnauthorized means no such device, or a wrong key: one error for
	// both, so a caller can't find out which device IDs exist. → 401.
	ErrUnauthorized = errors.New("unknown device or wrong API key")

	// ErrDeviceRevoked means the key is right but the device was revoked. →
	// 403.
	ErrDeviceRevoked = errors.New("device revoked")
)

// Response is the JSON body of a successful handshake: who the device is,
// and nothing else. Polling values come back on every GET /v1/hazards
// instead, because they depend on the current speed (section 8).
type Response struct {
	DeviceID   string `json:"device_id"`
	DeviceType string `json:"device_type"`
}

// Handle checks the device's ID and key and returns its identity. All of the
// checking is devices.Authenticate's (the dummy hash, the constant-time
// comparison, revoked only after the key matched); this only turns its answer
// into the handshake's.
func Handle(transaction *sql.Tx, pepper string, deviceID string, rawAPIKey string) (Response, error) {
	result, deviceType, err := devices.Authenticate(transaction, pepper, deviceID, rawAPIKey)
	// A database failure stays a failure (→ 500). Reporting it as
	// ErrUnauthorized would tell every device at boot that its key is wrong
	// whenever the database is briefly unreachable.
	if err != nil {
		return Response{}, fmt.Errorf("handshake: %w", err)
	}
	switch result {
	case devices.AuthenticationOK:
		return Response{DeviceID: deviceID, DeviceType: deviceType}, nil
	case devices.AuthenticationRevoked:
		return Response{}, ErrDeviceRevoked
	default:
		// Unknown device or wrong key, and any result added later: refusing
		// is the safe answer for anything not known to be OK.
		return Response{}, ErrUnauthorized
	}
}
