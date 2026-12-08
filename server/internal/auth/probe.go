package auth

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"net/netip"

	"github.com/mmcdole/kivo/internal/fault"
)

// ErrInvalidChallenge means a probe challenge is not 16 to 64 bytes.
var ErrInvalidChallenge = fault.New(fault.Invalid, "challenge: 16 to 64 bytes, base64url without padding")

// maxProbeHost is the longest host a proof names, which is a DNS name and
// a port.
const maxProbeHost = 255

// ServerProof is the server's signed answer to a probe's challenge.
type ServerProof struct {
	Signature []byte
	Host      string
	Local     bool
}

// ProveServer signs a proof of this server's identity for challenge, host
// and remoteIP using the server's ECDSA P-256 identity key. It returns
// ErrInvalidChallenge when challenge is outside 16 to 64 bytes, and
// ok=false when host exceeds maxProbeHost.
func (s *Service) ProveServer(challenge []byte, host string, remoteIP netip.Addr) (ServerProof, bool, error) {
	if len(challenge) < 16 || len(challenge) > 64 {
		return ServerProof{}, false, fault.About(ErrInvalidChallenge, fault.Field{Name: "challenge", Code: "invalid"})
	}
	if len(host) > maxProbeHost {
		return ServerProof{}, false, nil
	}
	local := s.deps.Settings.Get().IsLocal(remoteIP)
	sig, err := signProbe(s.deps.Settings.ServerKey(), s.deps.Settings.ServerID().String(), challenge, host, local)
	if err != nil {
		return ServerProof{}, false, err
	}
	return ServerProof{Signature: sig, Host: host, Local: local}, true, nil
}

// ServerPublicKey returns the server's P-256 public identity key as an
// uncompressed X9.63 point.
func (s *Service) ServerPublicKey() []byte {
	// A P-256 public key always encodes.
	b, _ := s.deps.Settings.ServerKey().PublicKey.Bytes()
	return b
}

// signProbe is the server's proof of claim: an ECDSA P-256 signature by
// key, with SHA-256 and ASN.1 DER encoded, over "kivo-probe-v2", then the
// challenge, server ID and host, each preceded by its length as two
// big-endian bytes, then one byte, which is 1 when local and 0 otherwise.
func signProbe(key *ecdsa.PrivateKey, serverID string, challenge []byte, host string, local bool) ([]byte, error) {
	msg := []byte("kivo-probe-v2")
	for _, f := range [][]byte{challenge, []byte(serverID), []byte(host)} {
		msg = binary.BigEndian.AppendUint16(msg, uint16(len(f)))
		msg = append(msg, f...)
	}
	flag := byte(0)
	if local {
		flag = 1
	}
	digest := sha256.Sum256(append(msg, flag))
	return ecdsa.SignASN1(rand.Reader, key, digest[:])
}
