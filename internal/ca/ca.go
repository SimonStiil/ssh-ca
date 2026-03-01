package ca

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"os"
	"time"

	"golang.org/x/crypto/ssh"
)

const certValidity = 48 * time.Hour

type CA struct {
	signer ssh.Signer
}

func Load(keyPath string) (*CA, error) {
	data, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read CA key: %w", err)
	}

	signer, err := ssh.ParsePrivateKey(data)
	if err != nil {
		return nil, fmt.Errorf("parse CA key: %w", err)
	}

	return &CA{signer: signer}, nil
}

// Issue generates a new EC keypair, signs it as an SSH user cert valid for 48h,
// and returns the private key PEM and the certificate.
func (c *CA) Issue(username string) (privateKeyPEM []byte, certBytes []byte, err error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate key: %w", err)
	}

	pub, err := ssh.NewPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, nil, fmt.Errorf("ssh public key: %w", err)
	}

	now := time.Now()
	serial := uint64(now.UnixNano())

	cert := &ssh.Certificate{
		CertType:        ssh.UserCert,
		Key:             pub,
		KeyId:           fmt.Sprintf("%s-%d", username, serial),
		ValidPrincipals: []string{username},
		ValidAfter:      uint64(now.Add(-30 * time.Second).Unix()), // small clock skew buffer
		ValidBefore:     uint64(now.Add(certValidity).Unix()),
		Permissions: ssh.Permissions{
			Extensions: map[string]string{
				"permit-pty":              "",
				"permit-user-rc":          "",
				"permit-agent-forwarding": "",
			},
		},
	}

	if err := cert.SignCert(rand.Reader, c.signer); err != nil {
		return nil, nil, fmt.Errorf("sign cert: %w", err)
	}

	// Marshal private key to OpenSSH PEM
	privBlock, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		return nil, nil, fmt.Errorf("marshal private key: %w", err)
	}
	privPEM := pem.EncodeToMemory(privBlock)

	certBytes = ssh.MarshalAuthorizedKey(cert)
	return privPEM, certBytes, nil
}
