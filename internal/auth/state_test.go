package auth

import (
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func testStore(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("set REDIS_TEST_ADDR to run Redis integration tests")
	}
	store := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { store.Close() })
	return store
}

func TestLoginStateSingleUseAndExpiry(t *testing.T) {
	client := &Client{store: testStore(t)}
	login, err := client.StartLogin(t.Context())
	if err != nil || login.State == "" || login.Nonce == "" || login.State == login.Nonce {
		t.Fatalf("create login state: %+v, %v", login, err)
	}
	var success atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if nonce, err := client.consumeState(t.Context(), login.State); err == nil && nonce == login.Nonce {
				success.Add(1)
			}
		})
	}
	wg.Wait()
	if success.Load() != 1 {
		t.Fatalf("state consumed %d times", success.Load())
	}
	login, err = client.StartLogin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := client.store.PExpire(t.Context(), client.redisKey("login", login.State), time.Millisecond).Err(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if _, err := client.consumeState(t.Context(), login.State); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("accepted expired state: %v", err)
	}
}

func TestRefreshSessionLifecycle(t *testing.T) {
	store := testStore(t)
	client := &Client{store: store}
	create := func() string {
		t.Helper()
		token, err := client.CreateSession(t.Context(), Identity{Subject: "user-1", Name: "Alice"})
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	token := create()
	id, secret, _ := strings.Cut(token, ".")
	key := client.redisKey("session", id)
	if hash, err := store.HGet(t.Context(), key, "refresh_hash").Result(); err != nil || hash != refreshHash(secret) || hash == secret {
		t.Fatalf("refresh secret was not hashed: %v", err)
	}
	if err := store.PExpire(t.Context(), key, SessionLifetime-time.Hour).Err(); err != nil {
		t.Fatal(err)
	}
	identity, next, err := client.RefreshSession(t.Context(), token)
	if err != nil || identity.Subject != "user-1" || identity.Name != "Alice" || next == "" || next == token {
		t.Fatalf("refresh failed: %+v, %v", identity, err)
	}
	if ttl, err := store.PTTL(t.Context(), key).Result(); err != nil || ttl <= 0 || ttl > SessionLifetime-time.Hour {
		t.Fatalf("refresh changed the session lifetime: %v, %v", ttl, err)
	}
	for _, reused := range []string{token, next} {
		if _, _, err := client.RefreshSession(t.Context(), reused); !errors.Is(err, ErrInvalidSession) {
			t.Fatalf("replay did not revoke the session: %v", err)
		}
	}
	token = create()
	if err := client.DeleteSession(t.Context(), token); err != nil {
		t.Fatal(err)
	}
	if _, _, err := client.RefreshSession(t.Context(), token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("accepted revoked token: %v", err)
	}
	token = create()
	id, _, _ = strings.Cut(token, ".")
	if err := store.PExpire(t.Context(), client.redisKey("session", id), time.Millisecond).Err(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if _, _, err := client.RefreshSession(t.Context(), token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("accepted expired token: %v", err)
	}
}
