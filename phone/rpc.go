package phone

import (
	"context"
	"io"
	"net/http"
	"time"

	"skyvan/transfer"
)

type fileInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type request struct {
	Op     string     `json:"op"`
	Client string     `json:"client"`
	Seq    int64      `json:"seq"`
	Name   string     `json:"name"`
	Files  []fileInfo `json:"files"`
	ID     int        `json:"id"`
	File   int        `json:"file"`
	Off    int64      `json:"off"`
}

type offer struct {
	ID    int        `json:"id"`
	Files []fileInfo `json:"files"`
}

type reply struct {
	Error    string  `json:"error,omitempty"`
	Computer string  `json:"computer,omitempty"`
	ID       int     `json:"id,omitempty"`
	State    string  `json:"state,omitempty"`
	File     int     `json:"file"`
	Have     int64   `json:"have"`
	Offers   []offer `json:"offers,omitempty"`
}

func (s *Session) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var req request
	nonce, data, err := open(s.aead, toComputer, nil, body, &req)
	if err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	rep, out := s.serve(req, data)
	msg, err := seal(s.aead, toPhone, nonce, rep, out)
	if err != nil {
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(msg)
}

func (s *Session) serve(req request, data []byte) (reply, []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return reply{Error: "ended"}, nil
	}
	if s.client == "" {
		if req.Op != "hello" || req.Client == "" || time.Since(s.created) > unclaimedLife {
			return reply{Error: "ended"}, nil
		}
		s.client = req.Client
		if s.name = transfer.CleanText(req.Name); s.name == "" || len(s.name) > 60 {
			s.name = "Phone"
		}
		defer s.opt.OnState(Connected, s.name)
	}
	if req.Client != s.client {
		return reply{Error: "taken"}, nil
	}
	if req.Seq <= s.seq {
		return reply{Error: "replayed"}, nil
	}
	s.seq, s.seen = req.Seq, time.Now()

	switch req.Op {
	case "hello":
		return reply{Computer: s.opt.Computer}, nil
	case "poll":
		return s.poll(req), nil
	case "offer":
		return s.offered(req), nil
	case "put":
		return s.put(req, data), nil
	case "cancel":
		if s.in != nil && s.in.id == req.ID {
			s.failIn(errPhoneCancel)
		}
		return reply{}, nil
	case "decline":
		if o := s.find(req.ID); o != nil {
			err := errPhoneCancel
			if !o.taken {
				err = transfer.ErrDeclined
			}
			s.failOut(o, err)
		}
		return reply{}, nil
	case "get":
		return s.get(req)
	case "done":
		o := s.find(req.ID)
		if o == nil {
			return reply{Error: "gone"}, nil
		}
		if o.index < len(o.files) {
			return reply{Error: "order"}, nil
		}
		s.failOut(o, nil)
		return reply{}, nil
	}
	return reply{Error: "unknown"}, nil
}

func (s *Session) find(id int) *outgoing {
	for _, o := range s.out {
		if o.id == id {
			return o
		}
	}
	return nil
}

func (s *Session) uploadState(id int) string {
	switch {
	case s.in != nil && s.in.id == id && s.in.accepted:
		return "accepted"
	case s.in != nil && s.in.id == id:
		return "asking"
	case id != 0 && id == s.finished:
		return "done"
	}
	return "stopped"
}

func (s *Session) poll(req request) reply {
	rep := reply{State: s.uploadState(req.ID)}
	for _, o := range s.out {
		of := offer{ID: o.id}
		for _, f := range o.files {
			of.Files = append(of.Files, fileInfo{Name: f.Name, Size: f.Size})
		}
		rep.Offers = append(rep.Offers, of)
	}
	return rep
}

func (s *Session) offered(req request) reply {
	if s.in != nil {
		return reply{Error: "busy"}
	}
	if len(req.Files) == 0 || len(req.Files) > maxFiles {
		return reply{Error: "count"}
	}
	files := make([]transfer.IncomingFile, len(req.Files))
	for i, f := range req.Files {
		if f.Size < 0 || f.Size > 1<<50 {
			return reply{Error: "size"}
		}
		files[i] = transfer.IncomingFile{Name: transfer.CleanText(f.Name), Size: f.Size}
	}
	s.nextID++
	ctx, cancel := context.WithCancel(s.ctx)
	in := &incoming{id: s.nextID, files: files, cancel: cancel}
	s.in = in
	go s.ask(ctx, in, s.name)
	return reply{ID: in.id}
}

func (s *Session) ask(ctx context.Context, in *incoming, phone string) {
	ok := s.opt.Accept(ctx, phone, in.files)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.in != in {
		return
	}
	if !ok {
		s.failIn(transfer.ErrDeclined)
		return
	}
	var total int64
	for _, f := range in.files {
		total += f.Size
	}
	in.accepted, in.sink, in.obs = true, s.opt.NewSink(), s.opt.NewObs(phone)
	if c, isC := in.obs.(transfer.Canceler); isC {
		c.SetCancel(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.in == in {
				s.failIn(context.Canceled)
			}
		})
	}
	in.obs.SessionStart(transfer.Receiving, phone, len(in.files), total)
}

func (s *Session) put(req request, data []byte) reply {
	in := s.in
	if in == nil || in.id != req.ID || !in.accepted {
		return reply{State: s.uploadState(req.ID)}
	}
	if req.File != in.index || req.Off != in.have {
		return reply{State: "accepted", File: in.index, Have: in.have}
	}
	f := in.files[in.index]
	if int64(len(data)) > f.Size-in.have {
		s.failIn(io.ErrShortWrite)
		return reply{State: "stopped"}
	}
	fail := func(err error) reply {
		in.obs.FileDone(transfer.FileResult{Dir: transfer.Receiving, Index: in.index + 1, Total: len(in.files), Name: f.Name, Size: f.Size, Err: err})
		s.failIn(err)
		return reply{State: "stopped"}
	}
	if in.target == nil {
		t, err := in.sink.Create(f.Name, "", f.Size)
		if err != nil {
			return fail(err)
		}
		in.target, in.started = t, time.Now()
		in.obs.FileStart(transfer.Receiving, in.index+1, len(in.files), t.Label(), f.Size)
	}
	if _, err := in.target.Write(data); err != nil {
		return fail(err)
	}
	in.have += int64(len(data))
	label := in.target.Label()
	in.obs.Progress(transfer.FileProgress{
		Dir: transfer.Receiving, Index: in.index + 1, Total: len(in.files), Name: label,
		Bytes: in.have, Size: f.Size, BytesPerSec: rate(in.have, in.started),
	})
	if in.have == f.Size {
		path, err := in.target.Commit()
		if err != nil {
			return fail(err)
		}
		in.obs.FileDone(transfer.FileResult{Dir: transfer.Receiving, Index: in.index + 1, Total: len(in.files), Name: label, Size: f.Size, SavedTo: path, Verified: true})
		in.target, in.have = nil, 0
		in.index++
	}
	if in.index == len(in.files) {
		s.finished = in.id
		s.failIn(nil)
		return reply{State: "done"}
	}
	return reply{State: "accepted", File: in.index, Have: in.have}
}

func (s *Session) get(req request) (reply, []byte) {
	o := s.find(req.ID)
	if o == nil {
		return reply{Error: "gone"}, nil
	}
	if req.File == o.lastFile && req.Off == o.lastOff {
		return reply{}, o.last
	}
	if req.File != o.index || req.Off != o.off || o.index >= len(o.files) {
		return reply{Error: "order"}, nil
	}
	if !o.taken {
		o.taken = true
		o.obs.SessionStart(transfer.Sending, s.name, len(o.files), o.total)
	}
	f := o.files[o.index]
	label := f.Name
	if f.Rel != "" {
		label = f.Rel
	}
	fail := func(err error) (reply, []byte) {
		o.obs.FileDone(transfer.FileResult{Dir: transfer.Sending, Index: o.index + 1, Total: len(o.files), Name: label, Size: f.Size, Err: err})
		s.failOut(o, err)
		return reply{Error: "gone"}, nil
	}
	if o.src == nil {
		src, err := f.Open()
		if err != nil {
			return fail(err)
		}
		o.src, o.started = src, time.Now()
		o.obs.FileStart(transfer.Sending, o.index+1, len(o.files), label, f.Size)
	}
	buf := make([]byte, min(chunkSize, f.Size-o.off))
	if _, err := io.ReadFull(o.src, buf); err != nil {
		return fail(err)
	}
	o.lastFile, o.lastOff, o.last = o.index, o.off, buf
	o.off += int64(len(buf))
	o.obs.Progress(transfer.FileProgress{
		Dir: transfer.Sending, Index: o.index + 1, Total: len(o.files), Name: label,
		Bytes: o.off, Size: f.Size, BytesPerSec: rate(o.off, o.started),
	})
	if o.off == f.Size {
		_ = o.src.Close()
		o.src, o.off = nil, 0
		o.obs.FileDone(transfer.FileResult{Dir: transfer.Sending, Index: o.index + 1, Total: len(o.files), Name: label, Size: f.Size, Verified: true})
		o.index++
	}
	return reply{}, buf
}
