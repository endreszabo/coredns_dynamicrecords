package dynamicrecords

import (
	"encoding/json"
	"fmt"
	"net"
	"time"

	framestream "github.com/farsightsec/golang-framestream"
	"github.com/miekg/dns"

	"github.com/endreszabo/coredns_dynamicrecords/protocol"
)

// FstrmContentType and FstrmFrame are re-exported from the protocol package
// so existing code in this package continues to compile unchanged.
const FstrmContentType = protocol.FstrmContentType

// FstrmFrame is a type alias for protocol.FstrmFrame.
type FstrmFrame = protocol.FstrmFrame

// Deadlines are applied to the raw conn per phase rather than through the
// framestream Timeout option: the library installs deadlines on the shared
// conn during the handshake and never clears the write side afterwards, which
// makes the raw-conn ACK writes below fail once the handshake deadline passes.
var (
	fstrmHandshakeTimeout = 10 * time.Second
	fstrmACKWriteTimeout  = 10 * time.Second
)

// acceptFstrmConns accepts incoming FrameStreams TLS connections and dispatches
// each one to a handler goroutine.
func (s *SharedServer) acceptFstrmConns(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			// Listener closed — normal shutdown.
			return
		}
		go s.handleFstrmConn(conn)
	}
}

// handleFstrmConn drives the server side of a single FrameStreams connection.
// NewReader performs the bidirectional handshake (READY → ACCEPT → START).
// After each data frame the server writes a JSON ACK/NACK directly on conn
// (the library only uses the write side for ACCEPT and FINISH, both outside
// the data loop, so there is no conflict). Reads are left without a deadline
// once the handshake is done, so idle connections are not killed.
func (s *SharedServer) handleFstrmConn(conn net.Conn) {
	defer conn.Close()

	conn.SetDeadline(time.Now().Add(fstrmHandshakeTimeout))
	r, err := framestream.NewReader(conn, &framestream.ReaderOptions{
		ContentTypes:  [][]byte{[]byte(FstrmContentType)},
		Bidirectional: true,
	})
	if err != nil {
		fmt.Printf("dynamicrecords: fstrm handshake from %s: %v\n", conn.RemoteAddr(), err)
		return
	}
	conn.SetDeadline(time.Time{})

	enc := json.NewEncoder(conn)
	// writeACK sends one JSON response under a bounded write deadline. A client
	// that cannot be acknowledged cannot be served, so a failure ends the
	// connection rather than being swallowed.
	writeACK := func(resp APIResponse) error {
		conn.SetWriteDeadline(time.Now().Add(fstrmACKWriteTimeout))
		if err := enc.Encode(resp); err != nil {
			fmt.Printf("dynamicrecords: fstrm ACK to %s: %v\n", conn.RemoteAddr(), err)
			return err
		}
		conn.SetWriteDeadline(time.Time{})
		return nil
	}

	buf := make([]byte, framestream.DEFAULT_MAX_PAYLOAD_SIZE)
	for {
		n, err := r.ReadFrame(buf)
		if err != nil {
			if err != framestream.EOF {
				fmt.Printf("dynamicrecords: fstrm read from %s: %v\n", conn.RemoteAddr(), err)
			}
			return
		}

		var f FstrmFrame
		if err := json.Unmarshal(buf[:n], &f); err != nil {
			if writeACK(APIResponse{OK: false, Error: err.Error()}) != nil {
				return
			}
			continue
		}

		msg, err := s.processFstrmFrame(&f)
		if err != nil {
			err = writeACK(APIResponse{OK: false, Error: err.Error()})
		} else {
			err = writeACK(APIResponse{OK: true, Message: msg})
		}
		if err != nil {
			return
		}
	}
}

// processFstrmFrame applies a decoded FrameStreams frame to the record buffer.
// It returns a human-readable success message and any error.
func (s *SharedServer) processFstrmFrame(f *FstrmFrame) (string, error) {
	if len(f.Records) == 0 {
		operationsCount.WithLabelValues("add", "framestreams", "error").Inc()
		return "", fmt.Errorf("missing records field")
	}

	var records []dns.RR
	for _, rs := range f.Records {
		rr, err := dns.NewRR(rs)
		if err != nil {
			operationsCount.WithLabelValues("add", "framestreams", "error").Inc()
			return "", fmt.Errorf("invalid record %q: %v", rs, err)
		}
		records = append(records, rr)
	}

	first := records[0]
	qname := first.Header().Name
	qtype := first.Header().Rrtype

	for i, rr := range records[1:] {
		if rr.Header().Name != qname || rr.Header().Rrtype != qtype {
			operationsCount.WithLabelValues("add", "framestreams", "error").Inc()
			return "", fmt.Errorf("record %d: mixed qname/qtype in single frame", i+1)
		}
	}

	switch f.Op {
	case "add":
		if f.Expiry == 0 {
			operationsCount.WithLabelValues("add", "framestreams", "error").Inc()
			return "", fmt.Errorf("expiry is required for op \"add\"")
		}
		expiry := time.Unix(f.Expiry, 0)
		for _, rr := range records {
			if rr.Header().Ttl == 0 {
				rr.Header().Ttl = s.defaultTTL
			}
		}
		s.store.Add(qname, qtype, records, expiry, f.Replace)
		operationsCount.WithLabelValues("add", "framestreams", "success").Inc()
		return fmt.Sprintf("Added %d records for %s/%s", len(records), qname, dns.TypeToString[qtype]), nil

	case "delete":
		deleted := s.store.DeleteRecords(qname, qtype, records)
		operationsCount.WithLabelValues("remove", "framestreams", "success").Inc()
		return fmt.Sprintf("Deleted %d records for %s/%s", deleted, qname, dns.TypeToString[qtype]), nil

	default:
		operationsCount.WithLabelValues(f.Op, "framestreams", "error").Inc()
		return "", fmt.Errorf("unknown op %q (want \"add\" or \"delete\")", f.Op)
	}
}
