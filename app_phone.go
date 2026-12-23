package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"rsc.io/qr"

	"skyvan/phone"
	"skyvan/transfer"
)

// PhoneLink is one address a phone can open, with its QR code as an SVG path.
type PhoneLink struct {
	IP   string `json:"ip"`
	URL  string `json:"url"`
	Size int    `json:"size"`
	Path string `json:"path"`
}

// StartPhone begins waiting for a phone and returns a QR code for each of this
// computer's addresses, likeliest first. Any earlier code stops working.
func (a *App) StartPhone() ([]PhoneLink, error) {
	a.StopPhone()
	ips := phone.Addresses()
	if len(ips) == 0 {
		return nil, errors.New("connect this computer to Wi-Fi first")
	}
	pages, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		return nil, err
	}
	s, err := phone.Start(phone.Options{
		Computer: a.GetConfig().DeviceName,
		Page:     phone.Page(pages),
		NewSink:  func() transfer.FileSink { return transfer.NewDirSink(a.GetConfig().SaveDir) },
		Accept:   a.askAccept,
		NewObs:   func(peer string) transfer.Observer { return a.newObserver("phone", peer) },
		OnState: func(state phone.State, name string) {
			runtime.EventsEmit(a.ctx, "phone:state", map[string]string{"state": string(state), "name": name})
		},
	}, phone.DefaultPort)
	if err != nil {
		return nil, err
	}
	links := make([]PhoneLink, 0, len(ips))
	for _, ip := range ips {
		l, err := phoneLink(ip, s.Link(ip))
		if err != nil {
			s.Stop()
			return nil, err
		}
		links = append(links, l)
	}
	a.mu.Lock()
	a.phone = s
	a.mu.Unlock()
	return links, nil
}

func phoneLink(ip, url string) (PhoneLink, error) {
	code, err := qr.Encode(url, qr.M)
	if err != nil {
		return PhoneLink{}, err
	}
	var b strings.Builder
	for y := 0; y < code.Size; y++ {
		for x := 0; x < code.Size; x++ {
			if code.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	return PhoneLink{IP: ip, URL: url, Size: code.Size, Path: b.String()}, nil
}

// StopPhone disconnects the phone and closes its server.
func (a *App) StopPhone() {
	a.mu.Lock()
	s := a.phone
	a.phone = nil
	a.mu.Unlock()
	if s != nil {
		s.Stop()
	}
}

// SendToPhone offers files to the connected phone and waits until it takes them.
func (a *App) SendToPhone(paths []string) error {
	a.mu.Lock()
	s := a.phone
	a.mu.Unlock()
	if s == nil {
		return phone.ErrNotConnected
	}
	files, err := transfer.FilesFromPaths(paths)
	if err != nil {
		return err
	}
	err = s.Send(files)
	if errors.Is(err, transfer.ErrDeclined) {
		return errors.New("the phone declined the transfer")
	}
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
