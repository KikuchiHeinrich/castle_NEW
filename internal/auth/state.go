package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	LoginLifetime   = 10 * time.Minute
	SessionLifetime = 7 * 24 * time.Hour
)

var (
	ErrInvalidState     = errors.New("invalid or expired login state")
	ErrInvalidSession   = errors.New("invalid or expired application session")
	ErrStateUnavailable = errors.New("login state store unavailable")
	consumeLogin        = redis.NewScript(`
local value = redis.call('GET', KEYS[1])
if not value then return nil end
redis.call('DEL', KEYS[1])
return value`)
	updateSession = redis.NewScript(`
local identity = redis.call('HGET', KEYS[1], 'identity')
if not identity then return nil end
if redis.call('HGET', KEYS[1], 'refresh_hash') ~= ARGV[1] then
  redis.call('DEL', KEYS[1])
  return nil
end
if ARGV[2] == '' then
  redis.call('DEL', KEYS[1])
else
  redis.call('HSET', KEYS[1], 'refresh_hash', ARGV[2])
end
return identity`)
)

type LoginParameters struct {
	ClientID              string `json:"client_id"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	RedirectURI           string `json:"redirect_uri"`
	ResponseType          string `json:"response_type"`
	Scope                 string `json:"scope"`
	State                 string `json:"state"`
	Nonce                 string `json:"nonce"`
}

func (c *Client) StartLogin(ctx context.Context) (LoginParameters, error) {
	params := LoginParameters{
		ClientID: c.oauth.ClientID, AuthorizationEndpoint: c.oauth.Endpoint.AuthURL,
		RedirectURI: c.oauth.RedirectURL, ResponseType: "code", Scope: strings.Join(c.oauth.Scopes, " "),
		State: rand.Text(), Nonce: rand.Text(),
	}
	err := c.store.Set(ctx, c.redisKey("login", params.State), params.Nonce, LoginLifetime).Err()
	return params, err
}

func (c *Client) consumeState(ctx context.Context, state string) (string, error) {
	if state == "" {
		return "", ErrInvalidState
	}
	nonce, err := consumeLogin.Run(ctx, c.store, []string{c.redisKey("login", state)}).Text()
	if errors.Is(err, redis.Nil) {
		return "", ErrInvalidState
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrStateUnavailable, err)
	}
	return nonce, err
}

func (c *Client) CreateSession(ctx context.Context, identity Identity) (string, error) {
	if identity.Subject == "" {
		return "", ErrInvalidSession
	}
	value, err := json.Marshal(identity)
	if err != nil {
		return "", err
	}
	id, secret := rand.Text(), rand.Text()
	key := c.redisKey("session", id)
	_, err = c.store.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.HSet(ctx, key, "identity", value, "refresh_hash", refreshHash(secret))
		pipe.Expire(ctx, key, SessionLifetime)
		return nil
	})
	return id + "." + secret, err
}

func (c *Client) RefreshSession(ctx context.Context, token string) (Identity, string, error) {
	var identity Identity
	secret := rand.Text()
	value, err := c.updateSession(ctx, token, refreshHash(secret))
	if err != nil {
		return identity, "", err
	}
	if err := json.Unmarshal(value, &identity); err != nil {
		return identity, "", err
	}
	if identity.Subject == "" {
		return identity, "", ErrInvalidSession
	}
	id, _, _ := strings.Cut(token, ".")
	return identity, id + "." + secret, nil
}

func (c *Client) DeleteSession(ctx context.Context, token string) error {
	_, err := c.updateSession(ctx, token, "")
	if errors.Is(err, ErrInvalidSession) {
		return nil
	}
	return err
}

func (c *Client) updateSession(ctx context.Context, token, nextHash string) ([]byte, error) {
	id, secret, ok := strings.Cut(token, ".")
	if !ok || id == "" || secret == "" {
		return nil, ErrInvalidSession
	}
	// Reusing an old refresh token revokes the session, including its current token.
	value, err := updateSession.Run(ctx, c.store, []string{c.redisKey("session", id)}, refreshHash(secret), nextHash).Text()
	if errors.Is(err, redis.Nil) {
		return nil, ErrInvalidSession
	}
	return []byte(value), err
}

func refreshHash(secret string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(secret)))
}

func (c *Client) redisKey(kind, id string) string {
	namespace := sha256.Sum256([]byte(c.oauth.ClientID + "\x00" + c.oauth.RedirectURL))
	return fmt.Sprintf("auth:%x:%s:%s", namespace, kind, id)
}
