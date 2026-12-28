//go:build windows

package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The b3core key lives in the Windows Credential Manager of the user, never
// in a file or on the command line.

const credentialName = "b3core profitcollector"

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

func storedKey() (string, error) {
	name, err := syscall.UTF16PtrFromString(credentialName)
	if err != nil {
		return "", err
	}
	var found *credential
	if r, _, _ := credRead.Call(uintptr(unsafe.Pointer(name)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&found))); r == 0 {
		return "", errors.New("no key: run profitcollector.exe save-key first")
	}
	defer credFree.Call(uintptr(unsafe.Pointer(found)))
	return string(unsafe.Slice(found.CredentialBlob, found.CredentialBlobSize)), nil
}

func saveKey() error {
	fmt.Print("Key of the realtime kind from b3core (it is not shown): ")
	key, err := readHidden()
	fmt.Println()
	if err != nil {
		return err
	}
	key = strings.TrimSpace(key)
	if !strings.HasPrefix(key, "b3k_") || len(key) > 200 {
		return errors.New("a key of b3core starts with b3k_")
	}
	name, err := syscall.UTF16PtrFromString(credentialName)
	if err != nil {
		return err
	}
	blob := []byte(key)
	c := credential{Type: credTypeGeneric, TargetName: name, CredentialBlobSize: uint32(len(blob)), CredentialBlob: &blob[0],
		Persist: credPersistLocalUser}
	if r, _, callErr := credWrite.Call(uintptr(unsafe.Pointer(&c)), 0); r == 0 {
		return fmt.Errorf("save the key in the Credential Manager: %w", callErr)
	}
	fmt.Println("Saved in the Windows Credential Manager.")
	return nil
}

// readHidden reads a line from the console without echo.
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
