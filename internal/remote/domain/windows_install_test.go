package domain

import (
	"strings"
	"testing"
)

func TestWindowsCommandsUseFixedFileNamesAndNoExportableKey(t *testing.T) {
	text := JoinCommands(WindowsInstallCommands("0123abcd"))

	for _, want := range []string{"qworkflows-server-ca.crt", "qworkflows-0123abcd.pfx", "Cert:\\CurrentUser\\Root", "Cert:\\CurrentUser\\My", "-AsSecureString"} {
		if !strings.Contains(text, want) {
			t.Fatalf("commands miss %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "-Exportable") {
		t.Fatal("commands import the key as exportable")
	}
}

func TestWindowsRemoveCommandsTargetOnlyQWorkflowsCertificates(t *testing.T) {
	text := JoinCommands(WindowsRemoveCommands())

	if !strings.Contains(text, "qworkflows remote server CA") || !strings.Contains(text, "qworkflows remote device CA") {
		t.Fatalf("remove commands = %s", text)
	}
}
