package ftpfs

import "crypto/tls"

// secureTLSConfig mantém intencionalmente a verificação de certificados ativada.
func secureTLSConfig(serverName string) *tls.Config {
	return &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12}
}
