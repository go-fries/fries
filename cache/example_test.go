package cache_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-fries/fries/cache/v4"
)

func ExampleTyped() {
	type User struct{ Name string }

	// Supply the application's cache backend and database lookup at startup.
	newUserQuery := func(store cache.ReadWriter, findUser func(context.Context, string) (User, error)) func(context.Context, string) (User, error) {
		users := cache.Typed[User](store)
		return func(ctx context.Context, id string) (User, error) {
			return users.Remember(ctx, "users:"+id, 5*time.Minute, func(ctx context.Context) (User, error) {
				return findUser(ctx, id)
			})
		}
	}
	_ = newUserQuery
}

func ExampleSnapshotOnSuccess() {
	var names cache.SnapshotOnSuccess[int, string]
	attempts := 0
	load := func() (string, error) {
		attempts++
		if attempts == 1 {
			return "", errors.New("temporarily unavailable")
		}
		return "Alice", nil
	}

	for range 3 {
		name, err := names.Lookup(42, load)
		if err != nil {
			fmt.Println(err)
			continue
		}
		fmt.Println(name)
	}
	fmt.Println("loads", attempts)
	// Output:
	// temporarily unavailable
	// Alice
	// Alice
	// loads 2
}
