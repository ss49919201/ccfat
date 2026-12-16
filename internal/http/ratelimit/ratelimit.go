package ratelimit

import (
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const sweepInterval = time.Minute

// Limiter はキーごとのトークンバケットでリクエスト数を制限する。
// 状態はメモリ上に持つため、プロセス再起動でリセットされる。
type Limiter struct {
	limit rate.Limit
	burst int
	// この時間アクセスがなければバケットは満杯に戻っているので、エントリを捨ててよい
	idleTTL time.Duration

	mu        sync.Mutex
	entries   map[string]*entry
	lastSweep time.Time
}

type entry struct {
	lim      *rate.Limiter
	lastSeen time.Time
}

// New は every ごとに1回、最大 burst 回まで連続で許可する Limiter を返す。
func New(every time.Duration, burst int) *Limiter {
	return &Limiter{
		limit:   rate.Every(every),
		burst:   burst,
		idleTTL: every * time.Duration(burst),
		entries: make(map[string]*entry),
	}
}

// Allow は key のリクエストを許可するならトークンを1つ消費して true を返す。
func (l *Limiter) Allow(key string) bool {
	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastSweep) >= sweepInterval {
		for k, e := range l.entries {
			if now.Sub(e.lastSeen) >= l.idleTTL {
				delete(l.entries, k)
			}
		}
		l.lastSweep = now
	}

	e, ok := l.entries[key]
	if !ok {
		e = &entry{lim: rate.NewLimiter(l.limit, l.burst)}
		l.entries[key] = e
	}
	e.lastSeen = now
	return e.lim.AllowN(now, 1)
}

// ClientKey はリクエスト元を識別するキーを返す。
// リバースプロキシを挟まず直接待ち受ける前提で RemoteAddr を使う。
// IPv6 は1契約に /64 が割り当てられることが多いため /64 単位でまとめる。
func ClientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	addr = addr.Unmap()
	if addr.Is6() {
		p, _ := addr.Prefix(64)
		return p.String()
	}
	return addr.String()
}
