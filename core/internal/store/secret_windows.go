package store

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

// No Windows o token é cifrado com a DPAPI, presa à conta do usuário: o arquivo copiado
// para outra conta ou outra máquina não serve.

var (
	crypt32              = syscall.NewLazyDLL("crypt32.dll")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procProtect          = crypt32.NewProc("CryptProtectData")
	procUnprotect        = crypt32.NewProc("CryptUnprotectData")
	procLocalFree        = kernel32.NewProc("LocalFree")
	errEmpty             = errors.New("vazio")
	entropy              = []byte("nextrefuel-core/secret/v1")
	cryptprotectUIForbid = uintptr(0x1)
)

type blob struct {
	size uint32
	data *byte
}

func newBlob(b []byte) *blob {
	if len(b) == 0 {
		return &blob{}
	}
	return &blob{size: uint32(len(b)), data: &b[0]}
}

func (b *blob) bytes() []byte {
	out := make([]byte, b.size)
	copy(out, unsafe.Slice(b.data, b.size))
	return out
}

func dpapi(proc *syscall.LazyProc, in []byte) ([]byte, error) {
	if len(in) == 0 {
		return nil, errEmpty
	}
	var out blob
	r, _, err := proc.Call(uintptr(unsafe.Pointer(newBlob(in))), 0, uintptr(unsafe.Pointer(newBlob(entropy))), 0, 0, cryptprotectUIForbid, uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.data)))
	return out.bytes(), nil
}

func secretFile(name string) string { return path("secret", name+".dpapi") }

func SaveSecret(name, value string) error {
	enc, err := dpapi(procProtect, []byte(value))
	if err != nil {
		return err
	}
	return writePrivate(secretFile(name), enc)
}

func LoadSecret(name string) (string, error) {
	enc, err := os.ReadFile(secretFile(name))
	if err != nil {
		return "", err
	}
	plain, err := dpapi(procUnprotect, enc)
	return string(plain), err
}

func DeleteSecret(name string) error {
	err := os.Remove(secretFile(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
