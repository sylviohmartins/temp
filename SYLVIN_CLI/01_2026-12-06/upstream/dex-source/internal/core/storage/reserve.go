package storage

// HasReserve verifica se o espaço disponível comporta os próximos bytes sem
// consumir a reserva informada. Não consulta discos nem define uma reserva padrão.
// Subtrações protegidas evitam overflow e parâmetros desconhecidos são recusados.
func HasReserve(available, reserve, next int64) bool {
	return available >= 0 && reserve >= 0 && next >= 0 &&
		available >= reserve && next <= available-reserve
}
