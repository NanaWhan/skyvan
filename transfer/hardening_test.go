package transfer

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"
)

// startReceiver serves r on a free loopback port and stops it, waiting for its
// goroutines, when the test ends.
func startReceiver(t *testing.T, r *Receiver) string {
	t.Helper()
	r.Port = freePort(t)
	r.Concurrent = true
	if r.Dir == "" {
		r.Dir = t.TempDir()
	}
	if err := r.Listen(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = r.Serve(ctx); close(done) }()
	t.Cleanup(func() { cancel(); _ = r.Close(); <-done })
	return fmt.Sprintf("127.0.0.1:%d", r.Port)
}

func newIdentity(t *testing.T, name string) *Identity {
	t.Helper()
	id, err := LoadOrCreateIdentity(t.TempDir(), name)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func dialRaw(t *testing.T, target string, id *Identity) *tls.Conn {
	t.Helper()
	tc, _, err := dialTLS(context.Background(), target, id, nil, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tc.Close() })
	_ = tc.SetDeadline(time.Now().Add(10 * time.Second))
	return tc
}

func TestPairingShowsTheSameCodeOnBothSides(t *testing.T) {
	a, b := newIdentity(t, "A"), newIdentity(t, "B")
	store := LoadPairedStore(filepath.Join(t.TempDir(), "p.json"))
	codeB := make(chan string, 1)
	result := make(chan bool, 1)
	target := startReceiver(t, &Receiver{
		Name: "B", Identity: b, Paired: store,
		OnPair:       func(_, code string) bool { codeB <- code; return true },
		OnPairResult: func(_ PairedDevice, ok bool) { result <- ok },
	})

	var codeA string
	dev, err := Pair(context.Background(), target, a, "A", func(_, code string) bool { codeA = code; return true }, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if got := <-codeB; got != codeA || len(codeA) != 6 {
		t.Fatalf("codes differ: %q and %q", codeA, got)
	}
	if !<-result || dev.Fingerprint != b.FP || !store.IsPaired(a.FP) {
		t.Fatal("pairing did not store the right identities")
	}
}

type readWriter struct {
	io.Reader
	io.Writer
}

// A peer that reveals a nonce other than the one it committed to is trying to
// steer the code, so the exchange must stop before any code exists.
func TestPairingRejectsAChangedNonce(t *testing.T) {
	committed, revealed := bytes.Repeat([]byte{1}, nonceLen), bytes.Repeat([]byte{2}, nonceLen)
	in := append(commitNonce("fpA", "fpB", committed), revealed...)
	if _, _, err := initiatorNonces(readWriter{bytes.NewReader(in), io.Discard}, "fpA", "fpB"); !errors.Is(err, errBadCommitment) {
		t.Fatalf("want errBadCommitment, got %v", err)
	}
	in = append(commitNonce("fpA", "fpB", committed), committed...)
	if _, _, err := initiatorNonces(readWriter{bytes.NewReader(in), io.Discard}, "fpA", "fpB"); err != nil {
		t.Fatalf("an honest reveal was refused: %v", err)
	}
}

// The responder must not reveal its nonce until the initiator's has arrived.
func TestResponderCommitsBeforeRevealing(t *testing.T) {
	var out bytes.Buffer
	if _, _, err := responderNonces(readWriter{bytes.NewReader(nil), &out}, "fpA", "fpB"); err == nil {
		t.Fatal("expected an error when the initiator sends nothing")
	}
	if out.Len() != 32 {
		t.Fatalf("sent %d bytes before the initiator's nonce, want only the 32-byte commitment", out.Len())
	}
}

func TestRetiredPairingIsRefused(t *testing.T) {
	prompted := make(chan struct{}, 1)
	target := startReceiver(t, &Receiver{
		Name: "B", Identity: newIdentity(t, "B"), Paired: LoadPairedStore(filepath.Join(t.TempDir(), "p.json")),
		OnPair: func(string, string) bool { prompted <- struct{}{}; return true },
	})
	tc := dialRaw(t, target, newIdentity(t, "Old"))
	_, _ = tc.Write(append([]byte(magicV3), 0x02))
	_ = writeName(tc, "Old")
	if _, err := tc.Read(make([]byte, 1)); err == nil {
		t.Fatal("the retired pairing exchange got an answer")
	}
	select {
	case <-prompted:
		t.Fatal("the retired pairing exchange reached the person")
	default:
	}
}

// An unpaired peer is refused right after its intent byte, before it has sent any
// file list.
func TestUnpairedIsDeclinedBeforeTheManifest(t *testing.T) {
	target := startReceiver(t, &Receiver{
		Name: "B", Identity: newIdentity(t, "B"), Paired: LoadPairedStore(filepath.Join(t.TempDir(), "p.json")),
		Accept: func(string, string, []IncomingFile) bool {
			t.Error("a stranger reached the accept prompt")
			return true
		},
	})
	tc := dialRaw(t, target, newIdentity(t, "Stranger"))
	_, _ = tc.Write(append([]byte(magicV3), intentTransfer))
	ans := make([]byte, 1)
	if _, err := io.ReadFull(tc, ans); err != nil || ans[0] != 0x00 {
		t.Fatalf("want an immediate decline, got %v, %v", ans, err)
	}
}

// A sender the receiver has forgotten still gets a clear answer, even when its
// file list is long.
func TestForgottenSenderHearsTheDecline(t *testing.T) {
	sender, recvr, senderStore, _ := pairedIdentities(t)
	target := startReceiver(t, &Receiver{Name: "B", Identity: recvr, Paired: LoadPairedStore(filepath.Join(t.TempDir(), "p.json"))})
	files := make([]SendFile, 20_000)
	for i := range files {
		files[i] = SendFile{Name: fmt.Sprintf("file-%d.txt", i), Size: 1, Open: bytesSource([]byte("x"))}
	}
	if err := SendFiles(context.Background(), target, files, sender, senderStore, nil, 5*time.Second); !errors.Is(err, ErrDeclined) {
		t.Fatalf("want ErrDeclined, got %v", err)
	}
}

func TestSilentConnectionsAreDropped(t *testing.T) {
	old := helloTimeout
	helloTimeout = 300 * time.Millisecond
	t.Cleanup(func() { helloTimeout = old })
	target := startReceiver(t, &Receiver{Name: "B", Identity: newIdentity(t, "B"), Paired: LoadPairedStore(filepath.Join(t.TempDir(), "p.json"))})

	raw, err := net.Dial("tcp", target)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(10 * time.Second))
	for name, c := range map[string]net.Conn{"before the handshake": raw, "after the handshake": dialRaw(t, target, newIdentity(t, "Quiet"))} {
		_, err := c.Read(make([]byte, 1))
		var ne net.Error
		if err == nil || (errors.As(err, &ne) && ne.Timeout()) {
			t.Fatalf("a connection silent %s was not dropped: %v", name, err)
		}
	}
}

func TestSendFilesRejectsTooMany(t *testing.T) {
	sender, _, senderStore, _ := pairedIdentities(t)
	if err := SendFiles(context.Background(), "127.0.0.1:1", make([]SendFile, maxFileCount+1), sender, senderStore, nil, time.Second); err == nil {
		t.Fatal("expected an error above the file limit")
	}
}
