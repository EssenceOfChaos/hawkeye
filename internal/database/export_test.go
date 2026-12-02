package database

import "time"

// SetMigrateRetry changes how often and how long MigrateUp retries after a lock timeout, for a test, and returns the function that puts it back.
func SetMigrateRetry(attempts int, wait time.Duration) func() {
	a, w := migrateAttempts, migrateRetryWait
	migrateAttempts, migrateRetryWait = attempts, wait
	return func() { migrateAttempts, migrateRetryWait = a, w }
}
