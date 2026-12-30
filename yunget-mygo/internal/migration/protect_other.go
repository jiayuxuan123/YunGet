//go:build !windows

package migration

import "errors"

func protectOS(_ []byte) ([]byte, error) {
	return nil, errors.New("dpapi not available on non-windows platform; pass explicit AES-256-GCM key")
}

func unprotectOS(_ []byte) ([]byte, error) {
	return nil, errors.New("dpapi not available on non-windows platform; pass explicit AES-256-GCM key")
}
