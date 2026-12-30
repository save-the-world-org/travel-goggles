// Package pairing relays a phone's position to the glasses it is paired with. Pairings and positions live in memory
// only: nothing is written to disk, and a restart forgets them all.
package pairing

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"math/big"
	"strings"
	"sync"
	"time"
)

// Limits of the relay.
const (
	// PositionTTL is how long a position stays fresh after the phone last sent it.
	PositionTTL = 2 * time.Minute
	// PairingTTL is how long a pairing lives after it was last used.
	PairingTTL = 15 * time.Minute
	// MaxOpen is how many pairings the store holds at once. Each entry is under 1 KB, so a full store stays under
	// 20 MB, and one client must open about 22 pairings a second for PairingTTL to fill it.
	MaxOpen = 20000
	// CodeLength is the number of characters of a code.
	CodeLength = 6
)

// alphabet leaves out 0, O, 1, I and L, which read alike on a small display.
const alphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// Errors the store answers.
var (
	ErrFull         = errors.New("too many open pairings")
	ErrNotFound     = errors.New("no such pairing, or it expired")
	ErrUnauthorized = errors.New("unknown pairing token")
	ErrNoPosition   = errors.New("no fresh position is shared")
)

// Pairing is what the glasses get when they make one: the code they show and the token only they hold.
type Pairing struct {
	Code      string
	Token     string
	ExpiresAt time.Time
}

// Position is a phone's position as it sent it.
type Position struct {
	Lat, Lon, Accuracy float64
	At                 time.Time
}

type entry struct {
	code, token string
	used        time.Time
	pos         *Position
}

// Store holds the open pairings. Its zero value is not usable; call New.
type Store struct {
	now     func() time.Time
	mu      sync.Mutex
	byCode  map[string]*entry
	byToken map[string]*entry
}

// New answers an empty store that reads the time from now.
func New(now func() time.Time) *Store {
	return &Store{now: now, byCode: map[string]*entry{}, byToken: map[string]*entry{}}
}

// Create opens a pairing, or answers ErrFull when MaxOpen are open.
func (s *Store) Create() (Pairing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	// Sweeping walks every entry, so it runs only when the store looks full.
	if len(s.byCode) >= MaxOpen {
		s.sweep(now)
	}
	if len(s.byCode) >= MaxOpen {
		return Pairing{}, ErrFull
	}
	e := &entry{used: now}
	for e.code == "" || s.byCode[e.code] != nil {
		c, err := code()
		if err != nil {
			return Pairing{}, err
		}
		e.code = c
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return Pairing{}, err
	}
	e.token = hex.EncodeToString(b)
	s.byCode[e.code], s.byToken[e.token] = e, e
	return Pairing{Code: e.code, Token: e.token, ExpiresAt: now.Add(PairingTTL)}, nil
}

// Put sets the position of the pairing with the code.
func (s *Store) Put(c string, lat, lon, accuracy float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	e := s.live(s.byCode[strings.ToUpper(c)], now)
	if e == nil {
		return ErrNotFound
	}
	e.used = now
	e.pos = &Position{Lat: lat, Lon: lon, Accuracy: accuracy, At: now}
	return nil
}

// Clear forgets the position of the pairing with the code.
func (s *Store) Clear(c string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	e := s.live(s.byCode[strings.ToUpper(c)], now)
	if e == nil {
		return ErrNotFound
	}
	e.used = now
	e.pos = nil
	return nil
}

// Get answers the fresh position of the pairing with the token.
func (s *Store) Get(token string) (Position, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	e := s.live(s.byToken[token], now)
	if e == nil {
		return Position{}, ErrUnauthorized
	}
	e.used = now
	if e.pos == nil || now.Sub(e.pos.At) >= PositionTTL {
		e.pos = nil
		return Position{}, ErrNoPosition
	}
	return *e.pos, nil
}

// Open answers how many pairings are open, for tests.
func (s *Store) Open() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweep(s.now())
	return len(s.byCode)
}

// live answers e, or nil when it is nil or expired, in which case it is removed.
func (s *Store) live(e *entry, now time.Time) *entry {
	if e == nil {
		return nil
	}
	if now.Sub(e.used) >= PairingTTL {
		s.remove(e)
		return nil
	}
	return e
}

func (s *Store) sweep(now time.Time) {
	for _, e := range s.byCode {
		s.live(e, now)
	}
}

func (s *Store) remove(e *entry) {
	delete(s.byCode, e.code)
	delete(s.byToken, e.token)
}

func code() (string, error) {
	var b strings.Builder
	for range CodeLength {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		b.WriteByte(alphabet[n.Int64()])
	}
	return b.String(), nil
}
