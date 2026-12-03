package waitlist

// HashForTest is the stored form of a confirmation token, for tests that set one directly.
func HashForTest(raw string) []byte { return hash(raw) }
