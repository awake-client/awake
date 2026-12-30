package secrets

import (
	"sync"
	"time"
)

// cachedValueLifetime bounds how long a value read from the keychain stays in
// memory, and so how late a change made by another program is seen.
const cachedValueLifetime = time.Minute

// cachingKeychain keeps the values read recently in memory, since each read
// of the operating system keychain may start a process or prompt the user.
type cachingKeychain struct {
	keychain Keychain

	// mutex is held while the keychain is read, so requests sent together
	// read, and prompt for, a value only once.
	mutex  sync.Mutex
	values map[keychainEntry]*cachedValue
}

type keychainEntry struct {
	service string
	account string
}

type cachedValue struct {
	value string
}

// NewCachingKeychain returns keychain with its values kept in memory for a
// short time. Missing values are not remembered. Every writer must go through
// the returned keychain for its changes to be seen at once.
func NewCachingKeychain(keychain Keychain) Keychain {
	return &cachingKeychain{keychain: keychain, values: map[keychainEntry]*cachedValue{}}
}

func (cache *cachingKeychain) Get(service string, account string) (string, bool, error) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()

	entry := keychainEntry{service: service, account: account}
	if cached, found := cache.values[entry]; found {
		return cached.value, true, nil
	}
	value, found, err := cache.keychain.Get(service, account)
	if err != nil || !found {
		return "", false, err
	}
	cache.remember(entry, value)
	return value, true, nil
}

func (cache *cachingKeychain) Set(service string, account string, value string) error {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()

	// The former value is forgotten first: after a failure, the next read
	// asks the keychain what it holds.
	delete(cache.values, keychainEntry{service: service, account: account})
	return cache.keychain.Set(service, account, value)
}

func (cache *cachingKeychain) Delete(service string, account string) error {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()

	delete(cache.values, keychainEntry{service: service, account: account})
	return cache.keychain.Delete(service, account)
}

// remember keeps a value until its lifetime ends, then drops it from memory
// even if nothing reads it again. The mutex must be held.
func (cache *cachingKeychain) remember(entry keychainEntry, value string) {
	cached := &cachedValue{value: value}
	cache.values[entry] = cached
	time.AfterFunc(cachedValueLifetime, func() {
		cache.mutex.Lock()
		defer cache.mutex.Unlock()
		// A newer value of the same entry has its own timer.
		if cache.values[entry] == cached {
			delete(cache.values, entry)
		}
	})
}
