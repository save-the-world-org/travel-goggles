package pairing

import (
	"errors"
	"strings"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }
func newStore() (*Store, *clock) {
	c := &clock{t: time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)}
	return New(c.now), c
}
func mustCreate(t *testing.T, s *Store) Pairing {
	t.Helper()
	p, err := s.Create()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCreate(t *testing.T) {
	s, c := newStore()
	p := mustCreate(t, s)
	if len(p.Code) != CodeLength || strings.Trim(p.Code, alphabet) != "" {
		t.Fatalf("code %q: want %d characters of %s", p.Code, CodeLength, alphabet)
	}
	if strings.ContainsAny(p.Code, "0O1IL") {
		t.Fatalf("code %q has an ambiguous character", p.Code)
	}
	if len(p.Token) != 32 {
		t.Fatalf("token has %d hex characters, want 32 (128 bits)", len(p.Token))
	}
	if !p.ExpiresAt.Equal(c.t.Add(PairingTTL)) {
		t.Fatalf("expiresAt %v, want %v", p.ExpiresAt, c.t.Add(PairingTTL))
	}
	if q := mustCreate(t, s); q.Code == p.Code || q.Token == p.Token {
		t.Fatal("two pairings share a code or token")
	}
}

func TestRelay(t *testing.T) {
	tests := []struct {
		name string
		// steps run against a fresh pairing p; the last answer is checked.
		run     func(s *Store, c *clock, p Pairing) (Position, error)
		want    error
		wantLat float64
	}{
		{"no position yet", func(s *Store, c *clock, p Pairing) (Position, error) { return s.Get(p.Token) }, ErrNoPosition, 0},
		{"put then get", func(s *Store, c *clock, p Pairing) (Position, error) {
			_ = s.Put(p.Code, 38.9531, -77.4565, 12)
			return s.Get(p.Token)
		}, nil, 38.9531},
		{"code in lower case", func(s *Store, c *clock, p Pairing) (Position, error) {
			_ = s.Put(strings.ToLower(p.Code), 1, 2, 3)
			return s.Get(p.Token)
		}, nil, 1},
		{"the code is not the token", func(s *Store, c *clock, p Pairing) (Position, error) {
			_ = s.Put(p.Code, 1, 2, 3)
			return s.Get(p.Code)
		}, ErrUnauthorized, 0},
		{"wrong token", func(s *Store, c *clock, p Pairing) (Position, error) {
			_ = s.Put(p.Code, 1, 2, 3)
			return s.Get(strings.Repeat("0", 32))
		}, ErrUnauthorized, 0},
		{"cleared", func(s *Store, c *clock, p Pairing) (Position, error) {
			_ = s.Put(p.Code, 1, 2, 3)
			_ = s.Clear(p.Code)
			return s.Get(p.Token)
		}, ErrNoPosition, 0},
		{"fresh just under 2 minutes", func(s *Store, c *clock, p Pairing) (Position, error) {
			_ = s.Put(p.Code, 1, 2, 3)
			c.advance(PositionTTL - time.Second)
			return s.Get(p.Token)
		}, nil, 1},
		{"stale at 2 minutes", func(s *Store, c *clock, p Pairing) (Position, error) {
			_ = s.Put(p.Code, 1, 2, 3)
			c.advance(PositionTTL)
			return s.Get(p.Token)
		}, ErrNoPosition, 0},
		{"a new put keeps it fresh", func(s *Store, c *clock, p Pairing) (Position, error) {
			_ = s.Put(p.Code, 1, 2, 3)
			c.advance(PositionTTL - time.Second)
			_ = s.Put(p.Code, 4, 5, 6)
			c.advance(PositionTTL - time.Second)
			return s.Get(p.Token)
		}, nil, 4},
		{"unused pairing expires", func(s *Store, c *clock, p Pairing) (Position, error) {
			c.advance(PairingTTL)
			if err := s.Put(p.Code, 1, 2, 3); !errors.Is(err, ErrNotFound) {
				return Position{}, err
			}
			return s.Get(p.Token)
		}, ErrUnauthorized, 0},
		{"use keeps the pairing open", func(s *Store, c *clock, p Pairing) (Position, error) {
			c.advance(PairingTTL - time.Second)
			_, _ = s.Get(p.Token)
			c.advance(PairingTTL - time.Second)
			_ = s.Put(p.Code, 7, 8, 9)
			return s.Get(p.Token)
		}, nil, 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, c := newStore()
			got, err := tt.run(s, c, mustCreate(t, s))
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if got.Lat != tt.wantLat {
				t.Fatalf("lat = %v, want %v", got.Lat, tt.wantLat)
			}
		})
	}
}

func TestUnknownCode(t *testing.T) {
	s, _ := newStore()
	if err := s.Put("ABCDEF", 1, 2, 3); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Put = %v, want ErrNotFound", err)
	}
	if err := s.Clear("ABCDEF"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Clear = %v, want ErrNotFound", err)
	}
}

func TestCap(t *testing.T) {
	s, c := newStore()
	for range MaxOpen {
		mustCreate(t, s)
	}
	if _, err := s.Create(); !errors.Is(err, ErrFull) {
		t.Fatalf("pairing %d: err = %v, want ErrFull", MaxOpen+1, err)
	}
	c.advance(PairingTTL)
	if _, err := s.Create(); err != nil {
		t.Fatalf("after the others expired: %v", err)
	}
	if n := s.Open(); n != 1 {
		t.Fatalf("open = %d, want the expired swept and 1 left", n)
	}
}

// One client opening pairings with no identity must not fill the store at a modest rate (TG-SEC-001): at 1,000
// a pairing a second for PairingTTL kept it full.
func TestCapOutlastsSustainedCreates(t *testing.T) {
	s, c := newStore()
	const perSecond = 20
	for i := range int(PairingTTL/time.Second) * perSecond {
		if _, err := s.Create(); err != nil {
			t.Fatalf("pairing %d at %d a second: %v", i+1, perSecond, err)
		}
		if i%perSecond == perSecond-1 {
			c.advance(time.Second)
		}
	}
}
