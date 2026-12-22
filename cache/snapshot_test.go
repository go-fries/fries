package cache

import (
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type snapshotValue struct {
	value string
}

func TestSnapshot(t *testing.T) {
	var (
		snap  Snapshot[string, *snapshotValue]
		total atomic.Int32
	)

	for range 100 {
		value := snap.Lookup("key", func() *snapshotValue {
			total.Add(1)
			return &snapshotValue{value: "value"}
		})
		assert.Equal(t, "value", value.value)

		emptyValue := snap.Lookup("empty", func() *snapshotValue {
			total.Add(1)
			return nil
		})
		assert.Nil(t, emptyValue)
	}

	assert.Equal(t, int32(2), total.Load())
}

func TestSnapshot_Reset(t *testing.T) {
	var (
		snap  Snapshot[string, *snapshotValue]
		total atomic.Int32
	)

	for range 100 {
		value := snap.Lookup("key", func() *snapshotValue {
			total.Add(1)
			return &snapshotValue{value: "value"}
		})
		assert.Equal(t, "value", value.value)
	}

	assert.Equal(t, int32(1), total.Load())

	snap.Reset()

	for range 100 {
		value := snap.Lookup("key", func() *snapshotValue {
			total.Add(1)
			return &snapshotValue{value: "new_value"}
		})
		assert.Equal(t, "new_value", value.value)
	}

	assert.Equal(t, int32(2), total.Load())
}

func TestSnapshotWithErr(t *testing.T) {
	var (
		snap  SnapshotWithErr[string, *snapshotValue]
		total atomic.Int32
	)

	tests := []struct {
		name      string
		fn        func() (*snapshotValue, error)
		wantValue *snapshotValue
		wantErr   error
	}{
		{"with value, but no error", func() (*snapshotValue, error) {
			total.Add(1)
			return &snapshotValue{value: "value"}, nil
		}, &snapshotValue{value: "value"}, nil},
		{"with value and error", func() (*snapshotValue, error) {
			total.Add(1)
			return nil, assert.AnError
		}, nil, assert.AnError},
		{"empty value and nil error", func() (*snapshotValue, error) {
			total.Add(1)
			return nil, nil
		}, nil, nil},
		{"empty value and error", func() (*snapshotValue, error) {
			total.Add(1)
			return nil, assert.AnError
		}, nil, assert.AnError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for range 100 {
				value, err := snap.Lookup(tt.name, tt.fn)
				assert.Equal(t, tt.wantErr, err)
				assert.Equal(t, tt.wantValue, value)
			}
		})
	}

	assert.Equal(t, int32(len(tests)), total.Load())
}

func TestSnapshotWithErr_Reset(t *testing.T) {
	var (
		snap  SnapshotWithErr[string, *snapshotValue]
		total atomic.Int32
	)

	for range 100 {
		value, err := snap.Lookup("key", func() (*snapshotValue, error) {
			total.Add(1)
			return &snapshotValue{value: "value"}, nil
		})
		assert.NoError(t, err)
		assert.Equal(t, "value", value.value)
	}

	assert.Equal(t, int32(1), total.Load())

	snap.Reset()

	for range 100 {
		value, err := snap.Lookup("key", func() (*snapshotValue, error) {
			total.Add(1)
			return &snapshotValue{value: "new_value"}, nil
		})
		assert.NoError(t, err)
		assert.Equal(t, "new_value", value.value)
	}

	assert.Equal(t, int32(2), total.Load())
}

func TestSnapshotWithExpireAndErr(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const ttl = time.Second
		var snap SnapshotWithExpireAndErr[string, *snapshotValue]
		var calls int
		lookup := func(loadValue string) *snapshotValue {
			t.Helper()
			value, err := snap.Lookup("key", func() (*snapshotValue, error) {
				calls++
				return &snapshotValue{value: loadValue}, nil
			}, ttl)
			require.NoError(t, err)
			return value
		}

		assert.Equal(t, &snapshotValue{value: "value"}, lookup("value"))
		assert.Equal(t, 1, calls)

		time.Sleep(ttl - time.Nanosecond)
		assert.Equal(t, &snapshotValue{value: "value"}, lookup("before expiry"))
		assert.Equal(t, 1, calls)

		// Expiration is exclusive: the cached value is still valid at the deadline.
		time.Sleep(time.Nanosecond)
		assert.Equal(t, &snapshotValue{value: "value"}, lookup("at expiry"))
		assert.Equal(t, 1, calls)

		time.Sleep(time.Nanosecond)
		assert.Equal(t, &snapshotValue{value: "new_value"}, lookup("new_value"))
		assert.Equal(t, 2, calls)

		time.Sleep(ttl - time.Nanosecond)
		assert.Equal(t, &snapshotValue{value: "new_value"}, lookup("cached again"))
		assert.Equal(t, 2, calls)
	})
}

func TestSnapshotWithExpireAndErr_Reset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const ttl = time.Second
		var snap SnapshotWithExpireAndErr[string, *snapshotValue]
		var calls int
		lookup := func(loadValue string) *snapshotValue {
			t.Helper()
			value, err := snap.Lookup("key", func() (*snapshotValue, error) {
				calls++
				return &snapshotValue{value: loadValue}, nil
			}, ttl)
			require.NoError(t, err)
			return value
		}

		assert.Equal(t, &snapshotValue{value: "value"}, lookup("value"))
		assert.Equal(t, 1, calls)

		time.Sleep(ttl / 2)
		assert.Equal(t, &snapshotValue{value: "value"}, lookup("before reset"))
		assert.Equal(t, 1, calls)

		snap.Reset()
		assert.Equal(t, &snapshotValue{value: "new_value"}, lookup("new_value"))
		assert.Equal(t, 2, calls)

		// The replacement outlives the original entry's expiration time.
		time.Sleep(ttl/2 + time.Nanosecond)
		assert.Equal(t, &snapshotValue{value: "new_value"}, lookup("after reset"))
		assert.Equal(t, 2, calls)
	})
}

func TestSnapshotOnSuccess_Lookup(t *testing.T) {
	var snap SnapshotOnSuccess[string, *snapshotValue]
	partial := &snapshotValue{value: "partial"}
	fail := func() (*snapshotValue, error) { return partial, assert.AnError }

	value, err := snap.Lookup("key", fail)
	require.ErrorIs(t, err, assert.AnError)
	assert.Same(t, partial, value)

	value, err = snap.Lookup("key", func() (*snapshotValue, error) { return nil, nil })
	require.NoError(t, err)
	assert.Nil(t, value)

	// A successful nil result is a hit.
	value, err = snap.Lookup("key", fail)
	require.NoError(t, err)
	assert.Nil(t, value)
}

func TestSnapshotOnSuccess_LookupWithTTL(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var snap SnapshotOnSuccess[string, string]
		const ttl = time.Second
		fail := func() (string, error) { return "partial", assert.AnError }

		value, err := snap.LookupWithTTL("key", func() (string, error) {
			time.Sleep(ttl)
			return "first", nil
		}, ttl)
		require.NoError(t, err)
		assert.Equal(t, "first", value)

		// A hit at the deadline does not extend the original TTL.
		time.Sleep(ttl)
		value, err = snap.LookupWithTTL("key", fail, time.Hour)
		require.NoError(t, err)
		assert.Equal(t, "first", value)

		time.Sleep(time.Nanosecond)
		value, err = snap.LookupWithTTL("key", fail, time.Hour)
		require.ErrorIs(t, err, assert.AnError)
		assert.Equal(t, "partial", value)

		value, err = snap.Lookup("key", func() (string, error) { return "second", nil })
		require.NoError(t, err)
		assert.Equal(t, "second", value)

		// A TTL supplied on a hit cannot shorten a non-expiring entry either.
		value, err = snap.LookupWithTTL("key", fail, ttl)
		require.NoError(t, err)
		assert.Equal(t, "second", value)
		time.Sleep(2 * ttl)
		value, err = snap.Lookup("key", fail)
		require.NoError(t, err)
		assert.Equal(t, "second", value)
	})
}

func TestSnapshotOnSuccess_LookupHonorsZeroTTL(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var snap SnapshotOnSuccess[string, int]
		_, err := snap.LookupWithTTL("key", func() (int, error) { return 1, nil }, 0)
		require.NoError(t, err)

		reload := func() (int, error) { return 2, nil }
		value, err := snap.Lookup("key", reload)
		require.NoError(t, err)
		assert.Equal(t, 1, value)

		time.Sleep(time.Nanosecond)
		value, err = snap.Lookup("key", reload)
		require.NoError(t, err)
		assert.Equal(t, 2, value)
	})
}

func TestSnapshotOnSuccess_CleanupExpired(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var snap SnapshotOnSuccess[string, int]
		load := func() (int, error) { return 1, nil }
		_, err := snap.Lookup("permanent", load)
		require.NoError(t, err)
		_, err = snap.LookupWithTTL("expired", load, time.Second)
		require.NoError(t, err)
		_, err = snap.LookupWithTTL("at deadline", load, 2*time.Second)
		require.NoError(t, err)

		time.Sleep(2 * time.Second)
		snap.CleanupExpired()

		reload := func() (int, error) { return 2, nil }
		for _, key := range []string{"permanent", "at deadline"} {
			value, err := snap.Lookup(key, reload)
			require.NoError(t, err)
			assert.Equal(t, 1, value, key)
		}
		value, err := snap.Lookup("expired", reload)
		require.NoError(t, err)
		assert.Equal(t, 2, value)
	})
}

func TestSnapshotOnSuccess_Reset(t *testing.T) {
	var snap SnapshotOnSuccess[string, int]
	load := func() (int, error) { return 1, nil }
	_, err := snap.Lookup("permanent", load)
	require.NoError(t, err)
	_, err = snap.LookupWithTTL("temporary", load, time.Hour)
	require.NoError(t, err)

	snap.Reset()

	for _, key := range []string{"permanent", "temporary"} {
		value, err := snap.Lookup(key, func() (int, error) { return 2, nil })
		require.NoError(t, err)
		assert.Equal(t, 2, value, key)
	}
}

func TestSnapshotOnSuccess_ConcurrentSafe(t *testing.T) {
	var snap SnapshotOnSuccess[string, int32]
	var calls, failures atomic.Int32
	load := func() (int32, error) {
		n := calls.Add(1)
		if n == 1 {
			return n, assert.AnError
		}
		return n, nil
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			<-start
			value, err := snap.Lookup("key", load)
			if err != nil {
				failures.Add(1)
				assert.ErrorIs(t, err, assert.AnError)
				assert.Equal(t, int32(1), value)
				return
			}
			assert.Equal(t, int32(2), value)
		})
	}
	close(start)
	wg.Wait()
	assert.Equal(t, int32(1), failures.Load())
	assert.Equal(t, int32(2), calls.Load())
}
