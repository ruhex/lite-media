package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	pairTTL         = 5 * time.Minute
	maxActivePairs  = 32
	pairRateWindow  = time.Minute
	pairMaxPerIPMin = 15
)

type PairStartResult struct {
	Code       string `json:"code"`
	Secret     string `json:"secret"`
	ExpiresIn  int    `json:"expires_in"`
	DeviceName string `json:"device_name,omitempty"`
}

type PairStatusResult struct {
	Status    string `json:"status"` // "pending" | "approved" | "expired"
	ExpiresIn int    `json:"expires_in,omitempty"`
	Token     string `json:"token,omitempty"`
	Username  string `json:"username,omitempty"`
}

type pairEntry struct {
	Code       string
	Secret     string
	DeviceName string
	ExpiresAt  time.Time
	Approved   bool
	Token      string
	Username   string
}

type pairRate struct {
	Count       int
	WindowStart time.Time
}

type PairManager struct {
	auth *Manager

	mu      sync.Mutex
	byCode  map[string]*pairEntry
	bySec   map[string]*pairEntry
	ipRates map[string]*pairRate
}

func NewPairManager(authMgr *Manager) *PairManager {
	return &PairManager{
		auth:    authMgr,
		byCode:  make(map[string]*pairEntry),
		bySec:   make(map[string]*pairEntry),
		ipRates: make(map[string]*pairRate),
	}
}

func (p *PairManager) Start(deviceName, remoteIP string) (PairStartResult, error) {
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pruneLocked(now)

	r := p.ipRates[remoteIP]
	if r == nil || now.Sub(r.WindowStart) > pairRateWindow {
		r = &pairRate{WindowStart: now}
		p.ipRates[remoteIP] = r
	}
	r.Count++
	if r.Count > pairMaxPerIPMin {
		return PairStartResult{}, fmt.Errorf("too many pairing requests")
	}

	if len(p.bySec) >= maxActivePairs {
		return PairStartResult{}, fmt.Errorf("too many active pairing sessions")
	}

	var code string
	for tries := 0; tries < 20; tries++ {
		c, err := randomSixDigits()
		if err != nil {
			return PairStartResult{}, err
		}
		if _, exists := p.byCode[c]; !exists {
			code = c
			break
		}
	}
	if code == "" {
		return PairStartResult{}, fmt.Errorf("failed generating pairing code")
	}
	secret, err := randomHex(32)
	if err != nil {
		return PairStartResult{}, err
	}

	dev := strings.TrimSpace(deviceName)
	if len(dev) > 64 {
		dev = dev[:64]
	}
	if dev == "" {
		dev = "Android TV"
	}

	entry := &pairEntry{
		Code:       code,
		Secret:     secret,
		DeviceName: dev,
		ExpiresAt:  now.Add(pairTTL),
	}
	p.byCode[code] = entry
	p.bySec[secret] = entry

	return PairStartResult{
		Code:       code,
		Secret:     secret,
		ExpiresIn:  int(pairTTL.Seconds()),
		DeviceName: dev,
	}, nil
}

func (p *PairManager) Approve(rawCode, username string) (string, error) {
	code := normalizePairCode(rawCode)
	if len(code) != 6 {
		return "", fmt.Errorf("invalid pairing code")
	}
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pruneLocked(now)

	var matched *pairEntry
	for k, e := range p.byCode {
		if subtle.ConstantTimeCompare([]byte(k), []byte(code)) == 1 {
			matched = e
			break
		}
	}
	if matched == nil || now.After(matched.ExpiresAt) || matched.Approved {
		return "", fmt.Errorf("pairing code expired or not found")
	}

	tok, err := p.auth.IssueSession(username)
	if err != nil {
		return "", err
	}
	matched.Approved = true
	matched.Token = tok
	matched.Username = username
	delete(p.byCode, matched.Code)
	return matched.DeviceName, nil
}

func (p *PairManager) Poll(secret string) PairStatusResult {
	if secret == "" {
		return PairStatusResult{Status: "expired"}
	}
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pruneLocked(now)

	e, ok := p.bySec[secret]
	if !ok || now.After(e.ExpiresAt) {
		return PairStatusResult{Status: "expired"}
	}
	if e.Approved {
		// One-time token pickup
		delete(p.bySec, secret)
		delete(p.byCode, e.Code)
		return PairStatusResult{
			Status:   "approved",
			Token:    e.Token,
			Username: e.Username,
		}
	}
	rem := int(time.Until(e.ExpiresAt).Seconds())
	if rem < 0 {
		rem = 0
	}
	return PairStatusResult{
		Status:    "pending",
		ExpiresIn: rem,
	}
}

func (p *PairManager) pruneLocked(now time.Time) {
	for sec, e := range p.bySec {
		if now.After(e.ExpiresAt) {
			delete(p.bySec, sec)
			delete(p.byCode, e.Code)
		}
	}
}

func normalizePairCode(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func randomSixDigits() (string, error) {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	n := binary.BigEndian.Uint32(buf[:]) % 1000000
	return fmt.Sprintf("%06d", n), nil
}
