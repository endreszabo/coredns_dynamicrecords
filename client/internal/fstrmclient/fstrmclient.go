// Package fstrmclient manages a single mTLS FrameStreams session to a
// dynamicrecords server.
package fstrmclient

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"time"

	framestream "github.com/farsightsec/golang-framestream"

	"github.com/endreszabo/coredns_dynamicrecords/protocol"
)

// Session wraps an active FrameStreams connection.
type Session struct {
	conn   *tls.Conn
	writer *framestream.Writer
}

// Dial opens an mTLS connection to addr, sets the FstrmALPN protocol, and
// performs the FrameStreams bidirectional handshake. The returned Session is
// ready to accept Send calls.
func Dial(addr string, tlsCfg *tls.Config) (*Session, error) {
	cfg := tlsCfg.Clone()
	cfg.NextProtos = []string{protocol.FstrmALPN}

	conn, err := tls.Dial("tcp", addr, cfg)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", addr, err)
	}

	w, err := framestream.NewWriter(conn, &framestream.WriterOptions{
		ContentTypes:  [][]byte{[]byte(protocol.FstrmContentType)},
		Bidirectional: true,
		Timeout:       10 * time.Second,
	})
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("framestreams handshake with %s: %w", addr, err)
	}

	return &Session{conn: conn, writer: w}, nil
}

// Send marshals frame, writes it as a FrameStreams data frame, flushes, then
// reads and returns the server's ACK/NACK response.
//
// readACK reads one byte at a time so it never consumes the CONTROL_FINISH
// bytes that Close needs to read from the same connection.
func (s *Session) Send(frame protocol.FstrmFrame) (protocol.APIResponse, error) {
	data, err := json.Marshal(frame)
	if err != nil {
		return protocol.APIResponse{}, fmt.Errorf("marshal frame: %w", err)
	}
	if _, err := s.writer.WriteFrame(data); err != nil {
		return protocol.APIResponse{}, fmt.Errorf("write frame: %w", err)
	}
	if err := s.writer.Flush(); err != nil {
		return protocol.APIResponse{}, fmt.Errorf("flush: %w", err)
	}
	return readACK(s.conn)
}

// Close sends CONTROL_STOP and waits for the server's CONTROL_FINISH, then
// closes the underlying connection.
func (s *Session) Close() error {
	err := s.writer.Close()
	s.conn.Close()
	return err
}

// readACK reads one newline-terminated JSON line from r and decodes it as an
// APIResponse. Reading one byte at a time avoids buffering past the
// CONTROL_FINISH frame that writer.Close() needs to read.
func readACK(r io.Reader) (protocol.APIResponse, error) {
	var line []byte
	buf := make([]byte, 1)
	for {
		if _, err := r.Read(buf); err != nil {
			return protocol.APIResponse{}, fmt.Errorf("read ACK: %w", err)
		}
		line = append(line, buf[0])
		if buf[0] == '\n' {
			break
		}
	}
	var resp protocol.APIResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		return protocol.APIResponse{}, fmt.Errorf("unmarshal ACK %q: %w", line, err)
	}
	return resp, nil
}
