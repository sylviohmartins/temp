package service

// Stage representa uma ação real observável da coleta.
// Start inicia o spinner; conclusão só é emitida após sucesso da ação.
type Stage struct {
	Start bool
	Label string
}
