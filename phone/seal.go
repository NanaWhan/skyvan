package phone

import (
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"

	"golang.org/x/crypto/chacha20poly1305"
)

const (
	toComputer = "skyvan-phone-1 to computer"
	toPhone    = "skyvan-phone-1 to phone"
)

var errSealed = errors.New("message could not be opened")

// seal encrypts one message under a fresh random nonce. A reply also binds the
// nonce of the request it answers, so replies cannot be swapped around.
func seal(aead cipher.AEAD, label string, request []byte, head any, data []byte) ([]byte, error) {
	h, err := json.Marshal(head)
	if err != nil {
		return nil, err
	}
	plain := binary.BigEndian.AppendUint32(make([]byte, 0, 4+len(h)+len(data)), uint32(len(h)))
	plain = append(append(plain, h...), data...)
	out := make([]byte, chacha20poly1305.NonceSizeX, chacha20poly1305.NonceSizeX+len(plain)+aead.Overhead())
	if _, err := rand.Read(out); err != nil {
		return nil, err
	}
	return aead.Seal(out, out, plain, append([]byte(label), request...)), nil
}

func open(aead cipher.AEAD, label string, request, msg []byte, head any) (nonce, data []byte, err error) {
	if len(msg) < chacha20poly1305.NonceSizeX {
		return nil, nil, errSealed
	}
	nonce = msg[:chacha20poly1305.NonceSizeX]
	plain, err := aead.Open(nil, nonce, msg[len(nonce):], append([]byte(label), request...))
	if err != nil || len(plain) < 4 {
		return nil, nil, errSealed
	}
	n := binary.BigEndian.Uint32(plain)
	if uint64(n) > uint64(len(plain)-4) || json.Unmarshal(plain[4:4+n], head) != nil {
		return nil, nil, errSealed
	}
	return nonce, plain[4+n:], nil
}
