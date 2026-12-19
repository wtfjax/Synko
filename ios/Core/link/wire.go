// Package link implements the Synko v1 protocol shared with Android and Windows.
// The UI never sees a TLS private key, a trust token or a file path.
package link

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	port      = 47682
	blockSize = 65536
	maxPacket = 131072
	maxFile   = 32 << 30
	maxClip   = 2 << 20
)

type object map[string]any

var (
	badPacket       = errors.New("invalid Synko frame")
	identityChanged = errors.New("unexpected Synko certificate")
	occupied        = errors.New("device is paired")
	notConfirmed    = errors.New("not confirmed")
	saveError       = errors.New("could not save pairing")
)

func random(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}
func digest(b []byte) string { x := sha256.Sum256(b); return hex.EncodeToString(x[:]) }
func proof(key, phrase string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(phrase))
	return hex.EncodeToString(mac.Sum(nil))
}
func digits(phrase string) string {
	x := sha256.Sum256([]byte(phrase))
	return fmt.Sprintf("%08d", binary.BigEndian.Uint32(x[:4])%100000000)
}
func valid(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := range s {
		if !(s[i] >= 'a' && s[i] <= 'f' || s[i] >= '0' && s[i] <= '9') {
			return false
		}
	}
	return true
}
func units(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}
func label(s string) string {
	n := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" ._-", r) {
			return r
		}
		return -1
	}, s))
	if n == "" || units(n) > 48 {
		return "Dispositivo"
	}
	return n
}

// The Windows client checks CN, issuer, RSA size, validity and a SHA-256 pin.
type identity struct{ Key, DER []byte }

func newIdentity() (identity, error) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return identity{}, err
	}
	serial := new(big.Int).SetBytes([]byte(random(8)))
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "synko.local"},
		DNSNames: []string{"synko.local"}, NotBefore: now.Add(-24 * time.Hour), NotAfter: now.AddDate(10, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &k.PublicKey, k)
	if err != nil {
		return identity{}, err
	}
	return identity{x509.MarshalPKCS1PrivateKey(k), der}, nil
}
func (id identity) certificate() (tls.Certificate, error) {
	k, err := x509.ParsePKCS1PrivateKey(id.Key)
	if err != nil {
		return tls.Certificate{}, err
	}
	cert, err := x509.ParseCertificate(id.DER)
	if err != nil || !k.PublicKey.Equal(cert.PublicKey) {
		return tls.Certificate{}, identityChanged
	}
	return tls.Certificate{Certificate: [][]byte{id.DER}, PrivateKey: k, Leaf: cert}, nil
}
func tlsConfig() *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12,
		SessionTicketsDisabled: true, CipherSuites: []uint16{
			tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256, tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384}}
}
func clientTLS(pin string) *tls.Config {
	cfg := tlsConfig()
	cfg.ServerName = "synko.local"
	// The Android app uses an AndroidKeyStore identity, not a public CA.
	// Trust on first use is gated on *both* users confirming the transcript.
	// On every subsequent connection check the pin before sending any proof.
	cfg.InsecureSkipVerify = true
	cfg.VerifyConnection = func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) != 1 {
			return identityChanged
		}
		cert := cs.PeerCertificates[0]
		rsaKey, ok := cert.PublicKey.(*rsa.PublicKey)
		now := time.Now()
		if !ok || rsaKey.N.BitLen() < 2048 || cert.Subject.String() != "CN=synko.local" ||
			!bytes.Equal(cert.RawSubject, cert.RawIssuer) || now.Before(cert.NotBefore) || now.After(cert.NotAfter) ||
			(pin != "" && digest(cert.Raw) != pin) {
			return identityChanged
		}
		return nil
	}
	return cfg
}

type packet struct {
	K         string `json:"k"`
	V         int    `json:"v"`
	Name      string `json:"name"`
	Direct    bool   `json:"direct"`
	Commit    string `json:"commit"`
	Challenge string `json:"challenge"`
	Nonce     string `json:"nonce"`
	Proof     string `json:"proof"`
	Pair      *bool  `json:"pair"`
	Token     string `json:"token"`
	ID        string `json:"id"`
	Text      string `json:"text"`
	Size      *int64 `json:"size"`
	SHA       string `json:"sha"`
	data      []byte
}

func readFrame(r io.Reader) (p packet, err error) {
	var size [4]byte
	if _, err = io.ReadFull(r, size[:]); err != nil {
		return
	}
	n := int32(binary.BigEndian.Uint32(size[:]))
	switch {
	case n < 0 && n >= -blockSize:
		b := make([]byte, 32-int(n))
		if _, err = io.ReadFull(r, b); err != nil {
			return
		}
		p.ID = string(b[:32])
		if !valid(p.ID, 32) {
			return p, badPacket
		}
		p.data = b[32:]
	case n >= 2 && n <= maxPacket:
		b := make([]byte, n)
		if _, err = io.ReadFull(r, b); err != nil {
			return
		}
		if !utf8.Valid(b) || json.Unmarshal(b, &p) != nil || p.K == "" || len(p.K) > 16 {
			return p, badPacket
		}
	default:
		err = badPacket
	}
	return
}
func encode(m object) ([]byte, error) {
	b, err := json.Marshal(m)
	if err != nil || len(b) < 2 || len(b) > maxPacket {
		return nil, badPacket
	}
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...), nil
}
func frame(id string, b []byte) []byte {
	raw := make([]byte, 36+len(b))
	binary.BigEndian.PutUint32(raw, uint32(-len(b)))
	copy(raw[4:36], id)
	copy(raw[36:], b)
	return raw
}
func (s *session) expect(kind string) (packet, error) {
	p, err := readFrame(s.conn)
	if err != nil {
		return p, err
	}
	if p.K == "blocked" {
		return p, occupied
	}
	if p.K != kind {
		return p, badPacket
	}
	return p, nil
}
func (s *session) write(m object) error {
	raw, err := encode(m)
	if err != nil {
		return err
	}
	_, err = s.conn.Write(raw)
	return err
}

func (s *session) serverPair(old trust) error {
	if err := s.write(object{"k": "hello", "v": 1, "name": s.engine.name, "direct": false}); err != nil {
		return err
	}
	begin, err := s.expect("begin")
	if err != nil {
		return err
	}
	if begin.V != 1 || !valid(begin.Commit, 64) || units(begin.Name) > 48 {
		return badPacket
	}
	challenge := random(32)
	if err = s.write(object{"k": "challenge", "challenge": challenge}); err != nil {
		return err
	}
	resp, err := s.expect("proof")
	if err != nil {
		return err
	}
	if !valid(resp.Nonce, 64) || digest([]byte(resp.Nonce)) != begin.Commit {
		return badPacket
	}
	phrase := "Synko-1|" + s.engine.pin + "|" + resp.Nonce + "|" + challenge
	fresh := old.Token == ""
	if !fresh && (old.Client || !hmac.Equal([]byte(proof(old.Token, phrase)), []byte(resp.Proof))) {
		_ = s.write(object{"k": "blocked", "reason": "paired"})
		return occupied
	}
	if fresh {
		if resp.Proof != "" {
			_ = s.write(object{"k": "blocked", "reason": "paired"})
			return occupied
		}
		old = trust{Name: label(begin.Name), Token: random(32)}
		if !s.prompt(old.Name, digits(phrase)) {
			return notConfirmed
		}
	}
	if err = s.write(object{"k": "auth", "pair": fresh}); err != nil {
		return err
	}
	if fresh {
		s.conn.SetDeadline(time.Now().Add(90 * time.Second))
	}
	if _, err = s.expect("confirm"); err != nil {
		return err
	}
	token := ""
	if fresh {
		if !s.waitApproval() {
			return notConfirmed
		}
		token = old.Token
	}
	s.conn.SetDeadline(time.Now().Add(12 * time.Second))
	if err = s.write(object{"k": "ready", "token": token}); err != nil {
		return err
	}
	if _, err = s.expect("paired"); err != nil {
		return err
	}
	old.IP = s.remote
	if !s.remember(old) {
		return saveError
	}
	return s.write(object{"k": "online"})
}

func (s *session) clientPair(old trust) error {
	hello, err := s.expect("hello")
	if err != nil {
		return err
	}
	if hello.V != 1 || units(hello.Name) > 48 {
		return badPacket
	}
	pin := digest(s.conn.ConnectionState().PeerCertificates[0].Raw)
	nonce := random(32)
	if err = s.write(object{"k": "begin", "v": 1, "name": s.engine.name, "commit": digest([]byte(nonce))}); err != nil {
		return err
	}
	ch, err := s.expect("challenge")
	if err != nil {
		return err
	}
	if !valid(ch.Challenge, 64) {
		return badPacket
	}
	phrase := "Synko-1|" + pin + "|" + nonce + "|" + ch.Challenge
	answer := ""
	if old.Token != "" {
		answer = proof(old.Token, phrase)
	}
	if err = s.write(object{"k": "proof", "nonce": nonce, "proof": answer}); err != nil {
		return err
	}
	auth, err := s.expect("auth")
	if err != nil {
		return err
	}
	if auth.Pair == nil || *auth.Pair != (old.Token == "") {
		return occupied
	}
	s.conn.SetDeadline(time.Now().Add(90 * time.Second))
	if *auth.Pair {
		if !s.prompt(label(hello.Name), digits(phrase)) || !s.waitApproval() {
			return notConfirmed
		}
	}
	if err = s.write(object{"k": "confirm"}); err != nil {
		return err
	}
	ready, err := s.expect("ready")
	if err != nil {
		return err
	}
	if *auth.Pair {
		if !valid(ready.Token, 64) {
			return badPacket
		}
		old = trust{Name: label(hello.Name), Token: ready.Token, Pin: pin, Client: true}
	}
	old.IP = s.remote
	s.conn.SetDeadline(time.Now().Add(12 * time.Second))
	// The peer is already confirmed. Persist before acknowledging, so a lost
	// "online" cannot leave the other side paired without our credential.
	if !s.remember(old) {
		return saveError
	}
	if err = s.write(object{"k": "paired"}); err != nil {
		return err
	}
	_, err = s.expect("online")
	s.wireDirect = hello.Direct
	return err
}
