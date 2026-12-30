package secrets

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

// countingKeychain counts the reads that reach the keychain.
type countingKeychain struct {
	*fakeKeychain
	reads int
	err   error
}

func (keychain *countingKeychain) Get(service string, account string) (string, bool, error) {
	keychain.reads++
	if keychain.err != nil {
		return "", false, keychain.err
	}
	return keychain.fakeKeychain.Get(service, account)
}

func expectValue(t *testing.T, keychain Keychain, expected string) {
	t.Helper()
	value, found, err := keychain.Get("awake", "token")
	if err != nil || !found || value != expected {
		t.Fatalf("expected %q, got %q, %v, %v", expected, value, found, err)
	}
}

func TestCachingKeychainReadsAValueOnceUntilItExpires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		backend := &countingKeychain{fakeKeychain: newFakeKeychain()}
		_ = backend.Set("awake", "token", "first")
		cache := NewCachingKeychain(backend)

		expectValue(t, cache, "first")
		expectValue(t, cache, "first")
		if backend.reads != 1 {
			t.Errorf("expected one read, got %d", backend.reads)
		}

		// Changed by another program.
		_ = backend.Set("awake", "token", "second")
		time.Sleep(cachedValueLifetime)
		synctest.Wait()
		if remaining := len(cache.(*cachingKeychain).values); remaining != 0 {
			t.Errorf("expected the expired value to leave memory, %d remain", remaining)
		}
		expectValue(t, cache, "second")
	})
}

func TestCachingKeychainSeesItsOwnChangesAtOnce(t *testing.T) {
	cache := NewCachingKeychain(newFakeKeychain())
	_ = cache.Set("awake", "token", "first")
	expectValue(t, cache, "first")

	_ = cache.Set("awake", "token", "second")
	expectValue(t, cache, "second")

	_ = cache.Delete("awake", "token")
	if _, found, _ := cache.Get("awake", "token"); found {
		t.Error("expected the deleted value to be forgotten")
	}
}

func TestCachingKeychainDoesNotRememberMissesAndFailures(t *testing.T) {
	backend := &countingKeychain{fakeKeychain: newFakeKeychain(), err: errors.New("locked")}
	cache := NewCachingKeychain(backend)

	if _, _, err := cache.Get("awake", "token"); err == nil {
		t.Fatal("expected the failure of the keychain")
	}
	backend.err = nil
	if _, found, err := cache.Get("awake", "token"); found || err != nil {
		t.Fatalf("expected a missing value, got %v, %v", found, err)
	}
	_ = backend.Set("awake", "token", "added")
	expectValue(t, cache, "added")
}
