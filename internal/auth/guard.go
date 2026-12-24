package auth

import (
	"context"
	"crypto/sha256"
	"strings"
	"sync"
	"time"
)

// Guard slows down password guessing on a single account. After maxFails
// wrong passwords for the same e-mail, that e-mail is locked for a period
// that doubles with each further failure, up to maxLock. It counts e-mails
// that do not exist too, so a lock does not reveal which accounts exist.
type Guard interface {
	// Check reports how long the e-mail is still locked; zero means it may try.
	Check(ctx context.Context, email string) (time.Duration, error)
	// Fail records a wrong password.
	Fail(ctx context.Context, email string) error
	// Success clears the failures of an e-mail after a correct login.
	Success(ctx context.Context, email string) error
}

const (
	maxFails = 5
	baseLock = time.Minute
	maxLock  = 15 * time.Minute
)

// LoginGuard is a Guard in memory: enough for one API instance. With
// several, RedisGuard shares the count between them.
type LoginGuard struct {
	mu sync.Mutex
	// entries is keyed by a hash of the e-mail, so every entry has the same size.
	entries   map[[sha256.Size]byte]*attempts
	lastSweep time.Time
	maxFails  int
	baseLock  time.Duration
	maxLock   time.Duration
	now       func() time.Time
}

type attempts struct {
	fails       int
	lockedUntil time.Time
	lastFail    time.Time
}

const (
	// sweepAt is how many tracked e-mails trigger a cleanup of stale entries.
	sweepAt = 10_000
	// sweepEvery is how often stale entries are cleaned up below that size.
	sweepEvery = time.Minute
)

func NewLoginGuard() *LoginGuard {
	return &LoginGuard{
		entries:  map[[sha256.Size]byte]*attempts{},
		maxFails: maxFails,
		baseLock: baseLock,
		maxLock:  maxLock,
		now:      time.Now,
	}
}

func (g *LoginGuard) Check(_ context.Context, email string) (time.Duration, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	g.sweepIfDue(now)
	a, ok := g.entries[key(email)]
	if !ok {
		return 0, nil
	}
	return max(a.lockedUntil.Sub(now), 0), nil
}

func (g *LoginGuard) Fail(_ context.Context, email string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	g.sweepIfDue(now)
	a, ok := g.entries[key(email)]
	if !ok {
		a = &attempts{}
		g.entries[key(email)] = a
	}
	// Failures far apart (longer than the max lock) start the count over.
	if now.Sub(a.lastFail) > g.maxLock {
		a.fails = 0
	}
	a.fails++
	a.lastFail = now
	if a.fails >= g.maxFails {
		lock := g.baseLock << (a.fails - g.maxFails)
		if lock > g.maxLock || lock <= 0 {
			lock = g.maxLock
		}
		a.lockedUntil = now.Add(lock)
	}
	return nil
}

func (g *LoginGuard) Success(_ context.Context, email string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.entries, key(email))
	return nil
}

// sweepIfDue drops stale entries while the guard is being used, so it needs
// no goroutine of its own. The caller holds g.mu.
func (g *LoginGuard) sweepIfDue(now time.Time) {
	if len(g.entries) < sweepAt && now.Sub(g.lastSweep) < sweepEvery {
		return
	}
	g.lastSweep = now
	for k, a := range g.entries {
		if now.After(a.lockedUntil) && now.Sub(a.lastFail) > g.maxLock {
			delete(g.entries, k)
		}
	}
}

// key identifies an e-mail in a Guard: a hash of its normalized form.
func key(email string) [sha256.Size]byte {
	return sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
}
