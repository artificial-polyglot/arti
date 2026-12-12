package secret

import (
	"os"
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Credential Manager's CredReadW and CredFree, from advapi32.dll.  golang.org/x/sys/windows has no
// wrapper for them.  NewLazySystemDLL loads only from the System32 folder.
var (
	advapi32      = windows.NewLazySystemDLL("advapi32.dll")
	procCredReadW = advapi32.NewProc("CredReadW")
	procCredFree  = advapi32.NewProc("CredFree")
)

const credTypeGeneric = 1 // CRED_TYPE_GENERIC, what cmdkey /generic creates

// credential is Windows' CREDENTIALW, field for field; Go lays it out as C does on 386, amd64
// and arm64.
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

// fromStore reads the Credential Manager generic credential whose address (target name) is name.
// It returns "" when there is no such credential or it cannot be read.
func fromStore(name string) string {
	target, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return ""
	}
	if err := procCredReadW.Find(); err != nil {
		return ""
	}
	var cred *credential
	ok, _, _ := procCredReadW.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0,
		uintptr(unsafe.Pointer(&cred)))
	if ok == 0 || cred == nil {
		return ""
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred)))
	if cred.CredentialBlobSize == 0 || cred.CredentialBlob == nil {
		return ""
	}
	blob := unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)
	return decodeCredentialBlob(blob) // copies, so it outlives CredFree
}

// promptToStore asks on the terminal for the value of name, without echoing it, and saves it as
// the generic credential whose address is name.  cmdkey prompts itself, so the value never passes
// through this program.
func promptToStore(name string) error {
	cmd := exec.Command("cmdkey", "/generic:"+name, "/user:arti", "/pass")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
