package handshake_test

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/AbdurDRahman/RetroAdas/adas-cloud/database/testdatabase"
	"github.com/AbdurDRahman/RetroAdas/adas-cloud/internal/devices"
	"github.com/AbdurDRahman/RetroAdas/adas-cloud/internal/handshake"
)

// testPepper is the server's secret mixed into every key hash. Any value of
// 32 characters or more works in tests (docs/design.md section 7).
const testPepper = "test-pepper-at-least-32-characters-long"

func TestHandle(test *testing.T) {
	testCases := []struct {
		name             string
		deviceID         string
		apiKey           string
		expectedResponse handshake.Response
		expectedError    error
	}{
		{
			name:             "a valid device gets its own ID and type back",
			deviceID:         "jetson-4f9c2a1b",
			apiKey:           "correct-key-of-the-jetson",
			expectedResponse: handshake.Response{DeviceID: "jetson-4f9c2a1b", DeviceType: devices.DeviceTypeJetsonUnit},
		},
		{
			name:          "an unknown device is unauthorized",
			deviceID:      "jetson-00000000",
			apiKey:        "correct-key-of-the-jetson",
			expectedError: handshake.ErrUnauthorized,
		},
		{
			// The same error as an unknown device on purpose: a different one
			// would tell an attacker which device IDs exist.
			name:          "a wrong key is unauthorized, exactly like an unknown device",
			deviceID:      "jetson-4f9c2a1b",
			apiKey:        "a-guessed-key",
			expectedError: handshake.ErrUnauthorized,
		},
		{
			name:          "a revoked device with its correct key is told it is revoked",
			deviceID:      "mobile-9e8d7c6b",
			apiKey:        "correct-key-of-the-phone",
			expectedError: handshake.ErrDeviceRevoked,
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			transaction := testdatabase.NewTransaction(test)
			seedDevice(test, transaction, "jetson-4f9c2a1b", "correct-key-of-the-jetson", devices.DeviceTypeJetsonUnit, false)
			seedDevice(test, transaction, "mobile-9e8d7c6b", "correct-key-of-the-phone", devices.DeviceTypeMobileApp, true)

			actualResponse, err := handshake.Handle(transaction, testPepper, testCase.deviceID, testCase.apiKey)

			if testCase.expectedError != nil {
				// errors.Is, not equality: the C-105 handler maps these named
				// errors to 401 and 403, and must keep working if one is ever
				// wrapped with more context.
				assert.ErrorIs(test, err, testCase.expectedError)
				// On a failed handshake nothing about the device leaks out.
				assert.Equal(test, handshake.Response{}, actualResponse)
				return
			}
			require.NoError(test, err)
			assert.Equal(test, testCase.expectedResponse, actualResponse)
		})
	}
}

// seedDevice inserts a device the way the provisioning tool will (C-107):
// only the hash of its key is stored, made with the same function and pepper
// the code under test uses, so the test goes through the real comparison.
func seedDevice(test *testing.T, transaction *sql.Tx, deviceID string, rawAPIKey string, deviceType string, revoked bool) {
	test.Helper()
	_, err := transaction.Exec(
		`INSERT INTO devices (device_id, api_key_hash, device_type, revoked) VALUES ($1, $2, $3, $4)`,
		deviceID, devices.HashAPIKey(testPepper, rawAPIKey), deviceType, revoked,
	)
	require.NoError(test, err)
}

// When the database can't answer, the handshake fails as a server error, not
// as "unauthorized": otherwise a brief outage would tell every device booting
// at that moment that its key is wrong.
func TestHandleReportsADatabaseFailureAsAFailureNotAsUnauthorized(test *testing.T) {
	transaction := testdatabase.NewTransaction(test)
	seedDevice(test, transaction, "jetson-4f9c2a1b", "correct-key-of-the-jetson", devices.DeviceTypeJetsonUnit, false)
	// A statement that fails puts a Postgres transaction into the aborted
	// state: every query after it fails until the rollback, like a lost
	// connection would.
	_, err := transaction.Exec(`SELECT 1 / 0`)
	require.Error(test, err)

	actualResponse, err := handshake.Handle(transaction, testPepper, "jetson-4f9c2a1b", "correct-key-of-the-jetson")

	require.Error(test, err)
	assert.NotErrorIs(test, err, handshake.ErrUnauthorized)
	assert.NotErrorIs(test, err, handshake.ErrDeviceRevoked)
	assert.Equal(test, handshake.Response{}, actualResponse)
}
