package ftpfs

// Options descreve exclusivamente os parâmetros técnicos do transporte FTP.
// As permissões de acesso, a escolha do protocolo e a resolução de segredos
// permanecem sob responsabilidade do consumidor.
type Options struct {
	Host          string
	Port          int
	User          string
	Password      string
	TLSServerName string
	TLSRequired   bool
}
