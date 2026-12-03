//go:build windows

package vault

import (
	"encoding/base64"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

func encryptDPAPI(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	raw := []byte(plaintext)
	inBlob := windows.DataBlob{
		Size: uint32(len(raw)),
		Data: &raw[0],
	}
	var outBlob windows.DataBlob
	// CRYPTPROTECT_UI_FORBIDDEN prevents modal prompts on headless calls.
	err := windows.CryptProtectData(&inBlob, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &outBlob)
	if err != nil {
		return "", fmt.Errorf("dpapi encrypt: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(outBlob.Data)))

	outBytes := unsafe.Slice(outBlob.Data, outBlob.Size)
	return base64.StdEncoding.EncodeToString(outBytes), nil
}

func decryptDPAPI(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("dpapi base64 decode: %w", err)
	}
	if len(raw) == 0 {
		return "", nil
	}
	inBlob := windows.DataBlob{
		Size: uint32(len(raw)),
		Data: &raw[0],
	}
	var outBlob windows.DataBlob
	err = windows.CryptUnprotectData(&inBlob, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &outBlob)
	if err != nil {
		return "", fmt.Errorf("dpapi decrypt: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(outBlob.Data)))

	outBytes := unsafe.Slice(outBlob.Data, outBlob.Size)
	return string(outBytes), nil
}
