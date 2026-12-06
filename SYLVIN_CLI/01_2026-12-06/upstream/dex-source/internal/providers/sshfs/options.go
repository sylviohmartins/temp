package sshfs

// Auth define somente o método de autenticação exigido pelo transporte SSH.
// Referências de credenciais, inventário e autorização da aplicação são
// resolvidos antes de chamar o provider.
type Auth struct {
	Method string
	User   string
	Key    string
}

// Options reúne os dados técnicos de conexão SFTP e as raízes autorizadas.
// Roots representa a capacidade concedida pela aplicação (leitura ou escrita);
// este provider nunca escolhe permissões nem interpreta um inventário.
type Options struct {
	Address string
	Port    int
	Roots   []string
	Auth    *Auth
}
