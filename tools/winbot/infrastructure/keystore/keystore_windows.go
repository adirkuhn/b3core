//go:build windows

package keystore

import (
	"bufio"
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	advapi32  = syscall.NewLazyDLL("advapi32.dll")
	credWrite = advapi32.NewProc("CredWriteW")
	credRead  = advapi32.NewProc("CredReadW")
	credFree  = advapi32.NewProc("CredFree")
)

const (
	credTypeGeneric      = 1
	credPersistLocalUser = 2
)

type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

// Load reads the key of a provider.
func Load(provider string) (string, error) {
	target, ok := Providers[provider]
	if !ok {
		return "", fmt.Errorf("provider %q: use claude or gemini", provider)
	}
	name, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return "", err
	}
	var found *credential
	if r, _, _ := credRead.Call(uintptr(unsafe.Pointer(name)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&found))); r == 0 {
		return "", fmt.Errorf("%s: %w", provider, ErrNoKey)
	}
	defer credFree.Call(uintptr(unsafe.Pointer(found)))
	return string(unsafe.Slice(found.CredentialBlob, found.CredentialBlobSize)), nil
}

// Save asks for the key of a provider without showing it and keeps it.
func Save(provider string) error {
	fmt.Printf("API key of %s (it is not shown): ", provider)
	key, err := readHidden()
	fmt.Println()
	if err != nil {
		return err
	}
	if err := Store(provider, key); err != nil {
		return err
	}
	fmt.Println("Saved in the Windows Credential Manager.")
	return nil
}

// Store checks and keeps the key of a provider.
func Store(provider, key string) error {
	key, err := Check(provider, key)
	if err != nil {
		return err
	}
	name, err := syscall.UTF16PtrFromString(Providers[provider])
	if err != nil {
		return err
	}
	blob := []byte(key)
	c := credential{Type: credTypeGeneric, TargetName: name, CredentialBlobSize: uint32(len(blob)), CredentialBlob: &blob[0], Persist: credPersistLocalUser}
	if r, _, callErr := credWrite.Call(uintptr(unsafe.Pointer(&c)), 0); r == 0 {
		return fmt.Errorf("save the key in the Credential Manager: %w", callErr)
	}
	return nil
}

func readHidden() (string, error) {
	in := windows.Handle(os.Stdin.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(in, &mode); err == nil {
		_ = windows.SetConsoleMode(in, mode&^windows.ENABLE_ECHO_INPUT)
		defer func() { _ = windows.SetConsoleMode(in, mode) }()
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return line, nil
}
