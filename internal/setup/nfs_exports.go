package setup

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"time"
)

// Export is an NFS export and the clients the NAS allows to mount it
// (empty means everyone).
type Export struct {
	Path    string   `json:"path"`
	Allowed []string `json:"allowed"`
}

// Exports lists the NFS exports a server offers, asking its mountd directly
// over ONC RPC (what showmount does), so no NFS client is needed.
func (s *Service) Exports(ctx context.Context, server string) ([]Export, error) {
	if !serverPattern.MatchString(server) {
		return nil, &InputError{"server: enter the NAS host name or IPv4 address"}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// portmapper GETPORT(mountd v3 over TCP)
	reply, err := rpcCall(ctx, net.JoinHostPort(server, "111"), 100000, 2, 3, xdrUints(100005, 3, 6, 0))
	if err != nil {
		return nil, fmt.Errorf("ask %s for its NFS services (is NFS turned on?): %w", server, err)
	}
	port, err := reply.uint()
	if err != nil || port == 0 {
		return nil, fmt.Errorf("%s isn't running an NFS mount service; turn on NFS on the NAS", server)
	}
	reply, err = rpcCall(ctx, net.JoinHostPort(server, strconv.Itoa(int(port))), 100005, 3, 5, nil)
	if err != nil {
		return nil, fmt.Errorf("list exports on %s: %w", server, err)
	}
	exports := []Export{}
	for {
		more, err := reply.uint()
		if err != nil {
			return nil, fmt.Errorf("read exports from %s: %w", server, err)
		}
		if more == 0 {
			return exports, nil
		}
		ex := Export{Allowed: []string{}}
		if ex.Path, err = reply.str(); err != nil {
			return nil, fmt.Errorf("read exports from %s: %w", server, err)
		}
		for {
			if more, err = reply.uint(); err != nil {
				return nil, fmt.Errorf("read exports from %s: %w", server, err)
			}
			if more == 0 {
				break
			}
			g, err := reply.str()
			if err != nil {
				return nil, fmt.Errorf("read exports from %s: %w", server, err)
			}
			ex.Allowed = append(ex.Allowed, g)
		}
		exports = append(exports, ex)
	}
}

func xdrUints(vs ...uint32) []byte {
	b := make([]byte, 0, 4*len(vs))
	for _, v := range vs {
		b = binary.BigEndian.AppendUint32(b, v)
	}
	return b
}

// xdr reads XDR-encoded values.
type xdr struct{ *bytes.Reader }

func (x xdr) uint() (uint32, error) {
	var v uint32
	err := binary.Read(x, binary.BigEndian, &v)
	return v, err
}

func (x xdr) str() (string, error) {
	n, err := x.uint()
	if err != nil || n > 4096 {
		return "", errors.Join(err, errors.New("bad string"))
	}
	b := make([]byte, (n+3)&^3) // padded to 4 bytes
	if _, err := io.ReadFull(x, b); err != nil {
		return "", err
	}
	return string(b[:n]), nil
}

// rpcCall makes one ONC RPC call over TCP with no credentials and returns
// the reply's results.
func rpcCall(ctx context.Context, addr string, prog, vers, proc uint32, args []byte) (xdr, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return xdr{}, err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	// xid, CALL, RPC v2, program, version, procedure, AUTH_NONE cred and verifier
	msg := append(xdrUints(1, 0, 2, prog, vers, proc, 0, 0, 0, 0), args...)
	if _, err := conn.Write(append(xdrUints(1<<31|uint32(len(msg))), msg...)); err != nil {
		return xdr{}, err
	}
	var body []byte
	for {
		var mark uint32
		if err := binary.Read(conn, binary.BigEndian, &mark); err != nil {
			return xdr{}, err
		}
		n := mark &^ (1 << 31)
		if len(body)+int(n) > 1<<20 {
			return xdr{}, errors.New("reply too large")
		}
		frag := make([]byte, n)
		if _, err := io.ReadFull(conn, frag); err != nil {
			return xdr{}, err
		}
		body = append(body, frag...)
		if mark&(1<<31) != 0 {
			break
		}
	}
	r := xdr{bytes.NewReader(body)}
	head := make([]uint32, 3) // xid, REPLY, reply status
	for i := range head {
		if head[i], err = r.uint(); err != nil {
			return xdr{}, err
		}
	}
	if head[1] != 1 || head[2] != 0 {
		return xdr{}, errors.New("the RPC call was refused")
	}
	r.uint() // verifier flavor
	vlen, _ := r.uint()
	r.Seek(int64((vlen+3)&^3), io.SeekCurrent)
	if status, err := r.uint(); err != nil || status != 0 {
		return xdr{}, fmt.Errorf("the RPC call failed (status %d)", status)
	}
	return r, nil
}
