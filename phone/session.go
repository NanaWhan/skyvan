// Package phone lets a phone's browser exchange files with this computer over
// the local network, without installing anything. The computer shows a QR code
// holding its address and a one-time key. The key sits after the # of the link,
// which browsers never put on the network, and every message is encrypted with it.
//
// The page itself travels over plain HTTP, since a browser will not trust a
// certificate made by a home computer. Someone listening on the network learns
// nothing, but someone able to alter traffic could alter the page. That makes
// this weaker than a transfer between two paired computers, so it is off until
// asked for and each code works for one phone.
package phone

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/chacha20poly1305"

	"skyvan/transfer"
)

const (
	DefaultPort = 51890

	chunkSize     = 1 << 20
	maxRequest    = chunkSize + 1<<20
	maxFiles      = 5000
	maxToPhone    = 2 << 30
	unclaimedLife = 10 * time.Minute
	stallLimit    = 2 * time.Minute
	idleLimit     = 30 * time.Minute
)

var (
	ErrNotConnected = errors.New("no phone is connected")
	ErrTooBig       = errors.New("a phone's browser cannot take more than 2 GB at once, send fewer files")
	errEnded        = errors.New("the phone was disconnected")
	errStalled      = errors.New("the phone stopped responding")
	errPhoneCancel  = errors.New("cancelled on the phone")
)

// State is what the app shows about the phone.
type State string

const (
	Waiting   State = "waiting"
	Connected State = "connected"
	Off       State = "off"
)

// Options are the hooks a Session needs from the app. Callbacks must not call
// back into the Session.
type Options struct {
	Computer string
	Page     http.Handler
	NewSink  func() transfer.FileSink
	Accept   func(ctx context.Context, phone string, files []transfer.IncomingFile) bool
	NewObs   func(phone string) transfer.Observer
	OnState  func(state State, phone string)
}

// Session is one QR code: a small web server that serves a single phone.
type Session struct {
	opt     Options
	aead    cipher.AEAD
	key     string
	port    int
	srv     *http.Server
	ctx     context.Context
	cancel  context.CancelFunc
	created time.Time

	mu       sync.Mutex
	ended    bool
	client   string
	name     string
	seq      int64
	seen     time.Time
	nextID   int
	in       *incoming
	finished int
	out      []*outgoing
}

type incoming struct {
	id       int
	files    []transfer.IncomingFile
	accepted bool
	cancel   context.CancelFunc
	sink     transfer.FileSink
	obs      transfer.Observer
	index    int
	have     int64
	target   transfer.FileTarget
	started  time.Time
}

type outgoing struct {
	id      int
	files   []transfer.SendFile
	total   int64
	taken   bool
	obs     transfer.Observer
	index   int
	off     int64
	src     io.ReadCloser
	started time.Time
	done    chan error

	lastFile int
	lastOff  int64
	last     []byte
}

// Start opens the server and begins waiting for a phone.
func Start(opt Options, port int) (*Session, error) {
	key := make([]byte, chacha20poly1305.KeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp4", ":"+strconv.Itoa(port))
	if err != nil && port != 0 {
		ln, err = net.Listen("tcp4", ":0")
	}
	if err != nil {
		return nil, fmt.Errorf("could not open a port for the phone: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Session{
		opt: opt, aead: aead, key: base64.RawURLEncoding.EncodeToString(key),
		port: ln.Addr().(*net.TCPAddr).Port, ctx: ctx, cancel: cancel,
		created: time.Now(),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /rpc", s.handle)
	mux.Handle("GET /", guard(opt.Page))
	s.srv = &http.Server{
		Handler: mux, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute,
		WriteTimeout: time.Minute, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10,
	}
	go s.srv.Serve(ln)
	go s.watch()
	opt.OnState(Waiting, "")
	return s, nil
}

// Link is what the QR code holds, for one of this computer's addresses.
func (s *Session) Link(ip string) string {
	return "http://" + net.JoinHostPort(ip, strconv.Itoa(s.port)) + "/#" + s.key
}

// Stop disconnects the phone and closes the server. Safe to call twice.
func (s *Session) Stop() {
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return
	}
	s.ended = true
	s.failIn(errEnded)
	for len(s.out) > 0 {
		s.failOut(s.out[0], errEnded)
	}
	s.mu.Unlock()
	s.cancel()
	_ = s.srv.Close()
	s.opt.OnState(Off, "")
}

// Send offers files to the phone and blocks until they are taken or refused.
func (s *Session) Send(files []transfer.SendFile) error {
	if len(files) == 0 {
		return errors.New("nothing to send")
	}
	if len(files) > maxFiles {
		return fmt.Errorf("too many files for a phone: %d (the limit is %d)", len(files), maxFiles)
	}
	var total int64
	for _, f := range files {
		if total += f.Size; total > maxToPhone {
			return ErrTooBig
		}
	}
	s.mu.Lock()
	if s.ended || s.client == "" {
		s.mu.Unlock()
		return ErrNotConnected
	}
	s.nextID++
	o := &outgoing{id: s.nextID, files: files, total: total, lastFile: -1, done: make(chan error, 1), obs: s.opt.NewObs(s.name)}
	s.out = append(s.out, o)
	if c, ok := o.obs.(transfer.Canceler); ok {
		c.SetCancel(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.failOut(o, context.Canceled)
		})
	}
	o.obs.WaitingForAccept(s.name)
	s.mu.Unlock()
	return <-o.done
}

func (s *Session) watch() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-t.C:
			if s.sweep(now) {
				s.Stop()
				return
			}
		}
	}
}

// sweep gives up on stalled transfers and reports whether the session is over.
func (s *Session) sweep(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == "" {
		return now.Sub(s.created) > unclaimedLife
	}
	quiet := now.Sub(s.seen)
	if quiet > stallLimit {
		s.failIn(errStalled)
		for len(s.out) > 0 {
			s.failOut(s.out[0], errStalled)
		}
	}
	return quiet > idleLimit
}

func (s *Session) failIn(err error) {
	in := s.in
	if in == nil {
		return
	}
	s.in = nil
	in.cancel()
	if in.target != nil {
		_ = in.target.Discard()
	}
	if in.obs != nil {
		clearCancel(in.obs)
		in.obs.SessionEnd(transfer.Receiving, s.name, err)
	}
}

func (s *Session) failOut(o *outgoing, err error) {
	for i, x := range s.out {
		if x != o {
			continue
		}
		s.out = append(s.out[:i], s.out[i+1:]...)
		if o.src != nil {
			_ = o.src.Close()
		}
		clearCancel(o.obs)
		o.obs.SessionEnd(transfer.Sending, s.name, err)
		o.done <- err
		return
	}
}

func clearCancel(obs transfer.Observer) {
	if c, ok := obs.(transfer.Canceler); ok {
		c.SetCancel(nil)
	}
}

func rate(n int64, since time.Time) int64 {
	if el := time.Since(since).Seconds(); el > 0 {
		return int64(float64(n) / el)
	}
	return 0
}

func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
