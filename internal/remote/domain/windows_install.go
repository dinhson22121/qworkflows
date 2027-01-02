package domain

import "strings"

const windowsDownloads = `$env:USERPROFILE\Downloads`

const ServerCAFileName = "qworkflows-server-ca.crt"

func WindowsPfxFileName(id string) string {
	return "qworkflows-" + id + ".pfx"
}

func WindowsInstallCommands(id string) []string {
	return []string{
		`Import-Certificate -FilePath "` + windowsDownloads + `\` + ServerCAFileName + `" -CertStoreLocation Cert:\CurrentUser\Root`,
		`$pfxPassword = Read-Host -AsSecureString "Password from the page"`,
		`Import-PfxCertificate -FilePath "` + windowsDownloads + `\` + WindowsPfxFileName(id) + `" -CertStoreLocation Cert:\CurrentUser\My -Password $pfxPassword`,
	}
}

func WindowsRemoveCommands() []string {
	return []string{
		`Get-ChildItem Cert:\CurrentUser\Root | Where-Object { $_.Subject -eq "CN=qworkflows remote server CA" } | Remove-Item`,
		`Get-ChildItem Cert:\CurrentUser\My | Where-Object { $_.Issuer -eq "CN=qworkflows remote device CA" } | Remove-Item`,
	}
}

func JoinCommands(commands []string) string {
	return strings.Join(commands, "\n")
}
