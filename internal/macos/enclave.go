package macos

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework Security -framework SystemConfiguration
#include <stdlib.h>
#include "enclave.h"
*/
import "C"

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"unsafe"
)

// ErrNoEnclaveKey means there's no such key in the Secure Enclave.
var ErrNoEnclaveKey = errors.New("no key in the Secure Enclave")

// ErrEnclaveUnavailable means this build can't keep keys in the Secure
// Enclave: only one signed with the app's provisioning profile has the
// keychain access group it needs (ad-hoc and CI builds don't).
var ErrEnclaveUnavailable = errors.New("this build can't keep keys in the Secure Enclave: it isn't signed with the app's provisioning profile")

// errSecMissingEntitlement is the Security framework's status for a
// keychain access group the code isn't entitled to.
const errSecMissingEntitlement = -34018

// EnclaveKey is a P-256 key in the Secure Enclave (TODO item 95), as a
// crypto.Signer, which x509.CreateCertificate takes: it signs inside the
// Enclave, and its private half never reaches this process.
type EnclaveKey struct {
	group, tag string
	pub        *ecdsa.PublicKey
}

// OpenEnclaveKey returns the key tagged tag in the keychain access group
// group (the app's own: its team and bundle ID), making it if create is
// set and there's none; otherwise ErrNoEnclaveKey.
func OpenEnclaveKey(group, tag string, create bool) (*EnclaveKey, error) {
	cg, ct := cString(group), cString(tag)
	defer C.free(unsafe.Pointer(cg))
	defer C.free(unsafe.Pointer(ct))
	var out [65]C.uchar
	var cerr *C.char
	flag := C.int(0)
	if create {
		flag = 1
	}
	if status := C.lsl_enclave_public(cg, ct, flag, &out[0], &cerr); status != 0 {
		return nil, enclaveErr(status, cerr)
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), C.GoBytes(unsafe.Pointer(&out[0]), 65))
	if err != nil {
		return nil, fmt.Errorf("the Secure Enclave's public key: %w", err)
	}
	return &EnclaveKey{group: group, tag: tag, pub: pub}, nil
}

func (k *EnclaveKey) Public() crypto.PublicKey { return k.pub }

// Sign signs a SHA-256 digest, as an ASN.1 DER ECDSA signature, as
// crypto/ecdsa's keys do; the Enclave signs no other hash here.
func (k *EnclaveKey) Sign(_ io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	if opts.HashFunc() != crypto.SHA256 || len(digest) != sha256.Size {
		return nil, fmt.Errorf("the Secure Enclave's key signs SHA-256 digests only, not %v", opts.HashFunc())
	}
	cg, ct := cString(k.group), cString(k.tag)
	defer C.free(unsafe.Pointer(cg))
	defer C.free(unsafe.Pointer(ct))
	var sig [72]C.uchar
	var n C.int
	var cerr *C.char
	if status := C.lsl_enclave_sign(cg, ct, (*C.uchar)(unsafe.Pointer(&digest[0])), &sig[0], &n, &cerr); status != 0 {
		return nil, enclaveErr(status, cerr)
	}
	return C.GoBytes(unsafe.Pointer(&sig[0]), n), nil
}

// DeleteEnclaveKey deletes the key, if it's there.
func DeleteEnclaveKey(group, tag string) error {
	cg, ct := cString(group), cString(tag)
	defer C.free(unsafe.Pointer(cg))
	defer C.free(unsafe.Pointer(ct))
	if status := C.lsl_enclave_delete(cg, ct); status != 0 {
		return enclaveErr(status, nil)
	}
	return nil
}

func enclaveErr(status C.int, cerr *C.char) error {
	msg := ""
	if cerr != nil {
		msg = C.GoString(cerr)
		C.free(unsafe.Pointer(cerr))
	}
	switch status {
	case errSecItemNotFound:
		return ErrNoEnclaveKey
	case errSecMissingEntitlement:
		return ErrEnclaveUnavailable
	}
	if msg == "" {
		msg = fmt.Sprintf("keychain status %d", int(status))
	}
	return errors.New(msg)
}

// LocalHostName returns this Mac's Bonjour name, without ".local" (System
// Settings → General → Sharing → Local hostname), or "".
func LocalHostName() string {
	c := C.lsl_local_host_name()
	if c == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(c))
	return C.GoString(c)
}
