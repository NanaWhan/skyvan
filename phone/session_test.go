package phone

import (
	"bytes"
	"context"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"golang.org/x/crypto/chacha20poly1305"

	"skyvan/transfer"
)

type recorder struct {
	transfer.NopObserver
	mu     sync.Mutex
	ends   []error
	cancel func()
}

func (r *recorder) SessionEnd(_ transfer.Direction, _ string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ends = append(r.ends, err)
}

func (r *recorder) SetCancel(c func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cancel = c
}

func (r *recorder) stop() {
	r.mu.Lock()
	c := r.cancel
	r.mu.Unlock()
	c()
}

type rig struct {
	t      *testing.T
	s      *Session
	dir    string
	obs    *recorder
	accept bool
	aead   cipher.AEAD
	client string
	seq    int64
	raw    []byte
}

func newRig(t *testing.T) *rig {
	r := &rig{t: t, dir: t.TempDir(), obs: &recorder{}, accept: true, client: "phone-1"}
	s, err := Start(Options{
		Computer: "Laptop",
		Page:     Page(fstest.MapFS{"phone.html": {Data: []byte("page")}, "assets/a.js": {Data: []byte("js")}, "index.html": {Data: []byte("app")}}),
		NewSink:  func() transfer.FileSink { return transfer.NewDirSink(r.dir) },
		Accept:   func(context.Context, string, []transfer.IncomingFile) bool { return r.accept },
		NewObs:   func(string) transfer.Observer { return r.obs },
		OnState:  func(State, string) {},
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	r.s = s
	link := s.Link("127.0.0.1")
	key, err := base64.RawURLEncoding.DecodeString(link[strings.Index(link, "#")+1:])
	if err != nil {
		t.Fatal(err)
	}
	r.aead, _ = chacha20poly1305.NewX(key)
	return r
}

func (r *rig) url() string { return strings.Split(r.s.Link("127.0.0.1"), "#")[0] }

func (r *rig) post(body []byte) (int, []byte) {
	r.t.Helper()
	res, err := http.Post(r.url()+"rpc", "application/octet-stream", bytes.NewReader(body))
	if err != nil {
		r.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func (r *rig) call(req request, data []byte) (reply, []byte) {
	r.t.Helper()
	r.seq++
	req.Seq, req.Client = r.seq, r.client
	msg, err := seal(r.aead, toComputer, nil, req, data)
	if err != nil {
		r.t.Fatal(err)
	}
	r.raw = msg
	code, body := r.post(msg)
	if code != 200 {
		r.t.Fatalf("status %d", code)
	}
	var rep reply
	_, out, err := open(r.aead, toPhone, msg[:chacha20poly1305.NonceSizeX], body, &rep)
	if err != nil {
		r.t.Fatal(err)
	}
	return rep, out
}

func (r *rig) hello() { r.call(request{Op: "hello", Name: "iPhone"}, nil) }

func (r *rig) offer(want string, files ...fileInfo) int {
	r.t.Helper()
	rep, _ := r.call(request{Op: "offer", Files: files}, nil)
	if rep.Error != "" {
		r.t.Fatal(rep.Error)
	}
	for i := 0; i < 200; i++ {
		p, _ := r.call(request{Op: "poll", ID: rep.ID}, nil)
		if p.State == want {
			return rep.ID
		}
		time.Sleep(5 * time.Millisecond)
	}
	r.t.Fatalf("never became %q", want)
	return 0
}

func (r *rig) saved() []string {
	var out []string
	es, _ := os.ReadDir(r.dir)
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func TestPhoneToComputer(t *testing.T) {
	r := newRig(t)
	r.hello()
	big := bytes.Repeat([]byte("skyvan"), 400_000)
	id := r.offer("accepted", fileInfo{"photo.jpg", int64(len(big))}, fileInfo{"empty.txt", 0}, fileInfo{"photo.jpg", 3}, fileInfo{"../../evil.sh", 1})
	first := request{Op: "put", ID: id}
	r.call(first, big[:chunkSize])
	if rep, _ := r.call(first, big[:chunkSize]); rep.Have != chunkSize {
		t.Fatalf("a repeated piece moved the file to %d", rep.Have)
	}
	r.call(request{Op: "put", ID: id, Off: chunkSize}, big[chunkSize:2*chunkSize])
	r.call(request{Op: "put", ID: id, Off: 2 * chunkSize}, big[2*chunkSize:])
	r.call(request{Op: "put", ID: id, File: 1}, nil)
	r.call(request{Op: "put", ID: id, File: 2}, []byte("abc"))
	last := request{Op: "put", ID: id, File: 3}
	for range 2 {
		if rep, _ := r.call(last, []byte("x")); rep.State != "done" {
			t.Fatalf("state %q after the last piece", rep.State)
		}
	}
	got, err := os.ReadFile(filepath.Join(r.dir, "photo.jpg"))
	if err != nil || !bytes.Equal(got, big) {
		t.Fatalf("photo.jpg did not arrive intact: %v", err)
	}
	if n := r.saved(); len(n) != 4 {
		t.Fatalf("saved %v, want 4 files inside the folder", n)
	}
	if len(r.obs.ends) != 1 || r.obs.ends[0] != nil {
		t.Fatalf("ends %v", r.obs.ends)
	}
}

func TestComputerToPhone(t *testing.T) {
	r := newRig(t)
	r.hello()
	body := bytes.Repeat([]byte("abc"), 500_000)
	src := t.TempDir()
	_ = os.WriteFile(filepath.Join(src, "a.bin"), body, 0o600)
	_ = os.WriteFile(filepath.Join(src, "b.txt"), nil, 0o600)
	files, err := transfer.FilesFromPaths([]string{filepath.Join(src, "a.bin"), filepath.Join(src, "b.txt")})
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { result <- r.s.Send(files) }()
	var of offer
	for len(of.Files) == 0 {
		if p, _ := r.call(request{Op: "poll"}, nil); len(p.Offers) > 0 {
			of = p.Offers[0]
		}
	}
	if rep, _ := r.call(request{Op: "done", ID: of.ID}, nil); rep.Error != "order" {
		t.Fatal("finished before anything was fetched")
	}
	var got []byte
	for off := int64(0); off < of.Files[0].Size; {
		_, a := r.call(request{Op: "get", ID: of.ID, Off: off}, nil)
		_, b := r.call(request{Op: "get", ID: of.ID, Off: off}, nil)
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Fatal("a repeated request gave a different piece")
		}
		got, off = append(got, a...), off+int64(len(a))
	}
	r.call(request{Op: "get", ID: of.ID, File: 1}, nil)
	r.call(request{Op: "done", ID: of.ID}, nil)
	if err := <-result; err != nil || !bytes.Equal(got, body) {
		t.Fatalf("send: %v, intact: %v", err, bytes.Equal(got, body))
	}
}

func TestOnlyTheKeyHolderIsServed(t *testing.T) {
	r := newRig(t)
	other, _ := chacha20poly1305.NewX(make([]byte, 32))
	bad, _ := seal(other, toComputer, nil, request{Op: "hello", Client: "x", Seq: 1}, nil)
	if code, _ := r.post(bad); code != http.StatusForbidden {
		t.Fatalf("wrong key got %d", code)
	}
	r.hello()
	sent := bytes.Clone(r.raw)
	sent[len(sent)-1] ^= 1
	if code, _ := r.post(sent); code != http.StatusForbidden {
		t.Fatalf("altered message got %d", code)
	}
	_, body := r.post(r.raw)
	var rep reply
	if _, _, err := open(r.aead, toPhone, r.raw[:24], body, &rep); err != nil || rep.Error != "replayed" {
		t.Fatalf("replay answered %q, %v", rep.Error, err)
	}
}

func TestCodeWorksForOnePhone(t *testing.T) {
	r := newRig(t)
	r.hello()
	r.client = "phone-2"
	if rep, _ := r.call(request{Op: "hello"}, nil); rep.Error != "taken" {
		t.Fatalf("second phone got %q", rep.Error)
	}
}

func TestCodeExpires(t *testing.T) {
	r := newRig(t)
	if r.s.sweep(time.Now().Add(unclaimedLife - time.Minute)) {
		t.Fatal("expired early")
	}
	if !r.s.sweep(time.Now().Add(unclaimedLife + time.Minute)) {
		t.Fatal("never expired")
	}
	r.s.created = time.Now().Add(-unclaimedLife - time.Minute)
	if rep, _ := r.call(request{Op: "hello"}, nil); rep.Error != "ended" {
		t.Fatalf("expired code answered %q", rep.Error)
	}
}

func TestNothingIsWrittenWithoutAccept(t *testing.T) {
	r := newRig(t)
	r.accept = false
	r.hello()
	id := r.offer("stopped", fileInfo{"a.txt", 1})
	if rep, _ := r.call(request{Op: "put", ID: id}, []byte("x")); rep.State != "stopped" || len(r.saved()) != 0 {
		t.Fatalf("state %q, saved %v", rep.State, r.saved())
	}
}

func TestPartialFilesAreRemoved(t *testing.T) {
	for name, end := range map[string]func(*rig, int){
		"phone cancels":    func(r *rig, id int) { r.call(request{Op: "cancel", ID: id}, nil) },
		"computer cancels": func(r *rig, _ int) { r.obs.stop() },
		"phone goes quiet": func(r *rig, _ int) { r.s.sweep(time.Now().Add(stallLimit + time.Second)) },
		"disconnected":     func(r *rig, _ int) { r.s.Stop() },
		"sends too much":   func(r *rig, id int) { r.call(request{Op: "put", ID: id, Off: 5}, make([]byte, 50)) },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.hello()
			id := r.offer("accepted", fileInfo{"a.txt", 10})
			r.call(request{Op: "put", ID: id}, []byte("12345"))
			if len(r.saved()) != 1 {
				t.Fatal("nothing was being written")
			}
			end(r, id)
			if len(r.saved()) != 0 || len(r.obs.ends) != 1 || r.obs.ends[0] == nil {
				t.Fatalf("saved %v, ends %v", r.saved(), r.obs.ends)
			}
		})
	}
}

func TestSendRefusals(t *testing.T) {
	r := newRig(t)
	one := []transfer.SendFile{{Name: "a", Size: 1, Open: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("")), nil }}}
	if err := r.s.Send(one); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("no phone: %v", err)
	}
	r.hello()
	if err := r.s.Send([]transfer.SendFile{{Name: "big", Size: maxToPhone + 1}}); !errors.Is(err, ErrTooBig) {
		t.Fatalf("too big: %v", err)
	}
	for op, check := range map[string]func(error) bool{
		"decline": func(err error) bool { return errors.Is(err, transfer.ErrDeclined) },
		"get":     func(err error) bool { return err != nil },
	} {
		result := make(chan error, 1)
		go func() { result <- r.s.Send(one) }()
		for {
			if p, _ := r.call(request{Op: "poll"}, nil); len(p.Offers) > 0 {
				r.call(request{Op: op, ID: p.Offers[0].ID}, nil)
				break
			}
		}
		if err := <-result; !check(err) {
			t.Fatalf("%s: %v", op, err)
		}
	}
}

func TestStopClosesThePort(t *testing.T) {
	r := newRig(t)
	for path, want := range map[string]int{"": 200, "assets/a.js": 200, "index.html": 404, "assets/../index.html": 404} {
		req, _ := http.NewRequest("GET", r.url(), nil)
		req.URL.Path = "/" + path
		res, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want && !(want == 404 && res.StatusCode/100 == 3) {
			t.Fatalf("%q gave %d", path, res.StatusCode)
		}
	}
	r.s.Stop()
	c := http.Client{Timeout: time.Second}
	if _, err := c.Get(r.url()); err == nil {
		t.Fatal("still answering after Stop")
	}
}
