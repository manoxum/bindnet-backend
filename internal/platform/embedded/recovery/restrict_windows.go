package recovery

import (
	"os"

	"golang.org/x/sys/windows"
)

// restrict troca a heranca por uma lista so com quem corre o programa, SYSTEM e
// Administradores: no Windows o chmod nao restringe a leitura.
func restrict(path string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	inherit := ""
	if info.IsDir() {
		inherit = "OICI"
	}
	sddl := "D:P"
	for _, who := range []string{user.User.Sid.String(), "SY", "BA"} {
		sddl += "(A;" + inherit + ";FA;;;" + who + ")"
	}
	descriptor, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	list, _, err := descriptor.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, list, nil)
}
