package cache

import (
	"sync"
	"time"
)

// Snapshot is a thread-safe structure that holds a snapshot of data, used for querying data by key.
type Snapshot[K comparable, V any] struct {
	mu   sync.RWMutex
	data map[K]V
}

// Lookup queries the data for the specified key.
// If the key does not exist, it uses the result of fn to populate the value for that key.
// This method ensures that even if multiple goroutines query the same non-existent key at the same time,
// the fn willonly be called once.
func (s *Snapshot[K, V]) Lookup(key K, fn func() V) V {
	s.mu.RLock()
	v, ok := s.data[key]
	s.mu.RUnlock()
	if !ok {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.data == nil {
			s.data = make(map[K]V)
		}

		if v, ok = s.data[key]; !ok {
			v = fn()
			s.data[key] = v
		}
	}
	return v
}

func (s *Snapshot[K, V]) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = nil
}

// SnapshotWithErr is a thread-safe structure that holds a snapshot of data with error handling.
// It ensures that the data for a key can be populated with an error if needed.
type SnapshotWithErr[K comparable, V any] Snapshot[K, valueWithError[V]]

type valueWithError[V any] struct {
	value V
	err   error
}

func (c *SnapshotWithErr[K, V]) Lookup(key K, fn func() (V, error)) (V, error) {
	c.mu.RLock()
	v, ok := c.data[key]
	c.mu.RUnlock()
	if !ok {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.data == nil {
			c.data = make(map[K]valueWithError[V])
		}

		if v, ok = c.data[key]; !ok {
			v.value, v.err = fn()
			c.data[key] = v
		}
	}
	return v.value, v.err
}

func (c *SnapshotWithErr[K, V]) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data = nil
}

type SnapshotWithExpireAndErr[K comparable, V any] Snapshot[K, valueWithExpireAndError[V]]

type valueWithExpireAndError[V any] struct {
	value   V
	expired time.Time
	err     error
}

func (c *SnapshotWithExpireAndErr[K, V]) Lookup(key K, fn func() (V, error), expire time.Duration) (V, error) {
	c.mu.RLock()
	v, ok := c.data[key]
	c.mu.RUnlock()
	if !ok || time.Now().After(v.expired) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.data == nil {
			c.data = make(map[K]valueWithExpireAndError[V])
		}

		if v, ok = c.data[key]; !ok || time.Now().After(v.expired) {
			v.value, v.err = fn()
			v.expired = time.Now().Add(expire)
			c.data[key] = v
		}
	}
	return v.value, v.err
}

func (c *SnapshotWithExpireAndErr[K, V]) CleanupExpired() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, v := range c.data {
		if time.Now().After(v.expired) {
			delete(c.data, k)
		}
	}
}

func (c *SnapshotWithExpireAndErr[K, V]) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data = nil
}

// SnapshotOnSuccess caches a value only when its loader returns a nil error.
// Its zero value is ready to use. It is safe for concurrent use and must not
// be copied after first use. Loaders run under the snapshot's write lock and
// must not call back into the same snapshot.
type SnapshotOnSuccess[K comparable, V any] Snapshot[K, snapshotEntry[V]]

type snapshotEntry[V any] struct {
	value     V
	expiresAt time.Time
}

func (e snapshotEntry[V]) expired() bool {
	return !e.expiresAt.IsZero() && time.Now().After(e.expiresAt)
}

// Lookup returns the cached value or calls fn on a miss. It caches successful
// results, including nil values, without expiration. On error, Lookup returns
// both results unchanged and the next lookup can retry.
func (s *SnapshotOnSuccess[K, V]) Lookup(key K, fn func() (V, error)) (V, error) {
	return s.lookup(key, fn, nil)
}

// LookupWithTTL works like Lookup with a TTL that starts when fn succeeds.
// The value expires strictly after its deadline. A zero TTL sets the deadline
// to the load time. Both methods share entries and preserve the TTL on a hit.
func (s *SnapshotOnSuccess[K, V]) LookupWithTTL(key K, fn func() (V, error), ttl time.Duration) (V, error) {
	return s.lookup(key, fn, &ttl)
}

func (s *SnapshotOnSuccess[K, V]) lookup(key K, fn func() (V, error), ttl *time.Duration) (V, error) {
	s.mu.RLock()
	entry, ok := s.data[key]
	s.mu.RUnlock()
	if ok && !entry.expired() {
		return entry.value, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if entry, ok := s.data[key]; ok && !entry.expired() {
		return entry.value, nil
	}

	value, err := fn()
	if err != nil {
		delete(s.data, key)
		return value, err
	}
	entry = snapshotEntry[V]{value: value}
	if ttl != nil {
		entry.expiresAt = time.Now().Add(*ttl)
	}
	if s.data == nil {
		s.data = make(map[K]snapshotEntry[V])
	}
	s.data[key] = entry
	return value, nil
}

// CleanupExpired removes expired entries and keeps entries without a TTL.
func (s *SnapshotOnSuccess[K, V]) CleanupExpired() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, entry := range s.data {
		if entry.expired() {
			delete(s.data, key)
		}
	}
}

// Reset removes all entries, including those without a TTL.
func (s *SnapshotOnSuccess[K, V]) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = nil
}
