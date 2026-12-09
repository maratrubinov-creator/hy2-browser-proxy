package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"sync"
)

// Native messaging framing (Firefox and Chrome): a 4-byte length in the
// machine's native byte order, followed by that many bytes of UTF-8 JSON.

const (
	maxIncoming = 64 << 20 // browser -> host
	maxOutgoing = 1 << 20  // host -> browser (browser limit)
)

// readFrame reads one message. It returns io.EOF on a clean close.
func readFrame(r io.Reader) ([]byte, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.NativeEndian.Uint32(hdr[:])
	if n > maxIncoming {
		return nil, fmt.Errorf("message too large: %d bytes", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// writer serialises writes: responses and async events share stdout.
type writer struct {
	mu sync.Mutex
	w  io.Writer
}

func (w *writer) sendRaw(data []byte) error {
	if len(data) > maxOutgoing {
		return fmt.Errorf("message too large: %d bytes", len(data))
	}
	buf := make([]byte, 4+len(data))
	binary.NativeEndian.PutUint32(buf, uint32(len(data)))
	copy(buf[4:], data)

	w.mu.Lock()
	defer w.mu.Unlock()
	_, err := w.w.Write(buf) // single write so frames never interleave
	return err
}
