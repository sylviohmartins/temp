package stream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

type emptyReader struct{}

type readerErrorAfterBytes struct {
	data []byte
	err  error
}

type writerErrorAfterBytes struct {
	n   int
	err error
}

type cancelingReader struct{ cancel context.CancelFunc }

func TestCopyExactTransfersRequestedBytes(t *testing.T) {
	// Cenário: CORE-STREAM-001 — Copia somente a quantidade solicitada
	// Dada uma origem com bytes adicionais além do tamanho solicitado
	// Quando a cópia exata for executada
	// Então deve gravar apenas o número de bytes solicitado
	// E deve informar o total efetivamente transferido

	var output bytes.Buffer

	n, err := CopyExact(context.Background(), &output, strings.NewReader("conteúdo-extra"), int64(len("conteúdo")), nil)
	if err != nil {
		t.Fatal(err)
	}

	if n != int64(len("conteúdo")) || output.String() != "conteúdo" {
		t.Fatalf("transferência incorreta: %d, %q", n, output.String())
	}
}

func TestCopyExactDetectsTruncatedSource(t *testing.T) {
	// Cenário: CORE-STREAM-002 — Identifica origem menor que a transferência planejada
	// Dada uma origem com menos bytes do que a quantidade exigida
	// Quando a cópia exata tentar completar a transferência
	// Então deve retornar io.ErrUnexpectedEOF
	// E deve contabilizar somente os bytes realmente lidos

	var output bytes.Buffer

	n, err := CopyExact(context.Background(), &output, strings.NewReader("curto"), 8, nil)
	if !errors.Is(err, io.ErrUnexpectedEOF) || n != 5 {
		t.Fatalf("truncamento não detectado: %d, %v", n, err)
	}
}

func TestCopyExactHonorsCancellation(t *testing.T) {
	// Cenário: CORE-STREAM-005 — Não copia bytes após cancelamento ou validação negada
	// Dado um contexto cancelado ou uma guarda que rejeita a operação
	// Quando CopyExact iniciar
	// Então deve propagar a causa sem gravar conteúdo

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var output bytes.Buffer
	if _, err := CopyExact(ctx, &output, strings.NewReader("teste"), 5, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelamento ignorado: %v", err)
	}

	guard := errors.New("espaço insuficiente")
	if _, err := CopyExact(context.Background(), &output, strings.NewReader("teste"), 5, func(int64) error {
		return guard
	}); !errors.Is(err, guard) {
		t.Fatalf("verificação ignorada: %v", err)
	}

	if output.Len() != 0 {
		t.Fatal("escrita executada apesar da rejeição")
	}
}

func TestCopyExactRejectsNonProgressingReader(t *testing.T) {
	// Cenário: CORE-STREAM-006 — Recusa leitor que não avança na transferência
	// Dado uma origem que não entrega bytes nem EOF
	// Quando CopyExact tentar copiar quantidade exata
	// Então deve retornar io.ErrNoProgress

	var output bytes.Buffer
	if _, err := CopyExact(context.Background(), &output, emptyReader{}, 1, nil); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("ausência de progresso ignorada: %v", err)
	}
}

func TestCopyExactRejectsInvalidPreconditions(t *testing.T) {
	// Cenário: CORE-STREAM-007 — Valida transferência exata antes de escrever
	// Dado uma cópia com pré-condições ou parâmetros incompletos
	// Quando o stream preparar a transferência
	// Então deve rejeitar o pedido sem produzir bytes

	for _, tc := range []struct {
		name string
		ctx  context.Context
		dst  io.Writer
		src  io.Reader
		size int64
	}{
		// Cenário: Recusa cópia sem contexto
		{"contexto ausente", nil, &bytes.Buffer{}, strings.NewReader("abc"), 3},
		// Cenário: Recusa cópia sem escritor de destino
		{"destino ausente", context.Background(), nil, strings.NewReader("abc"), 3},
		// Cenário: Recusa cópia sem leitor de origem
		{"origem ausente", context.Background(), &bytes.Buffer{}, nil, 3},
		// Cenário: Recusa cópia com quantidade de bytes negativa
		{"quantidade negativa", context.Background(), &bytes.Buffer{}, strings.NewReader("abc"), -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, err := CopyExact(tc.ctx, tc.dst, tc.src, tc.size, nil)
			if err == nil || n != 0 {
				t.Fatalf("pré-condição inválida não pode iniciar transferência: %d / %v", n, err)
			}
		})
	}
}

func TestCopyExactRejectsShortWrite(t *testing.T) {
	// Cenário: CORE-STREAM-003 — Não aceita escrita parcial como transferência completa
	// Dado um destino que grava apenas parte dos bytes e retorna erro nulo
	// Quando a cópia exata for executada
	// Então deve retornar io.ErrShortWrite
	// E deve informar apenas os bytes aceitos pelo destino

	n, err := CopyExact(context.Background(), writerErrorAfterBytes{n: 2}, strings.NewReader("abcd"), 4, nil)
	if !errors.Is(err, io.ErrShortWrite) || n != 2 {
		t.Fatalf("escrita curta não pode ser considerada cópia completa: %d / %v", n, err)
	}
}

func TestCopyExactPreservesWriteErrorAndBytes(t *testing.T) {
	// Cenário: CORE-STREAM-008 — Preserva bytes confirmados após falha de gravação
	// Dado um destino que aceita parte da escrita e retorna erro
	// Quando a transferência exata copiar os bytes
	// Então deve preservar a causa e contabilizar somente os bytes aceitos

	failure := errors.New("disco local indisponível")

	n, err := CopyExact(context.Background(), writerErrorAfterBytes{n: 2, err: failure}, strings.NewReader("abcd"), 4, nil)
	if !errors.Is(err, failure) || n != 2 {
		t.Fatalf("falha de destino deve preservar erro e quantidade de bytes gravada: %d / %v", n, err)
	}
}

func TestCopyExactPreservesNetworkReadError(t *testing.T) {
	// Cenário: CORE-STREAM-009 — Propaga falha de rede depois dos bytes recebidos
	// Dado uma origem que entrega alguns bytes e depois falha
	// Quando a transferência exata continuar
	// Então deve preservar o erro e informar somente o tamanho realmente copiado

	failure := errors.New("sessão SFTP encerrada")

	var output bytes.Buffer

	n, err := CopyExact(context.Background(), &output, &readerErrorAfterBytes{data: []byte("abc"), err: failure}, 8, nil)
	if !errors.Is(err, failure) || n != 3 || output.String() != "abc" {
		t.Fatalf("falha durante leitura deve reportar transferência incompleta: %d / %q / %v", n, output.String(), err)
	}
}

func TestCopyExactCancellationSkipsWrite(t *testing.T) {
	// Cenário: CORE-STREAM-010 — Não escreve bytes após cancelamento durante leitura
	// Dado um contexto cancelado enquanto a origem entrega dados
	// Quando a cópia tentar gravar os bytes recebidos
	// Então deve retornar context.Canceled sem escrever no destino

	ctx, cancel := context.WithCancel(context.Background())

	var output bytes.Buffer

	n, err := CopyExact(ctx, &output, cancelingReader{cancel: cancel}, 100, nil)
	if !errors.Is(err, context.Canceled) || n != 0 || output.Len() != 0 {
		t.Fatalf("cancelamento após leitura deve impedir escrita: %d / %q / %v", n, output.String(), err)
	}
}

func TestLimitedWriteRejectsIncompleteConfiguration(t *testing.T) {
	// Cenário: CORE-STREAM-011 — Recusa escritor limitado sem dependências válidas
	// Dado um escritor sem pré-condições necessárias
	// Quando a escrita for solicitada
	// Então deve rejeitar o pedido sem aceitar bytes

	for _, tc := range []struct {
		name   string
		ctx    context.Context
		writer io.Writer
		limit  int64
	}{
		// Cenário: Recusa escrita limitada sem contexto
		{"contexto ausente", nil, &bytes.Buffer{}, 10},
		// Cenário: Recusa escrita limitada sem destino
		{"escritor ausente", context.Background(), nil, 10},
		// Cenário: Recusa escrita com limite de bytes nulo
		{"limite nulo", context.Background(), &bytes.Buffer{}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := NewLimitedWriter(tc.ctx, tc.writer, tc.limit, nil)

			n, err := w.Write([]byte("log"))
			if err == nil || n != 0 || w.Written() != 0 {
				t.Fatalf("escritor inválido não pode aceitar bytes: %d / %v", n, err)
			}
		})
	}
}

func TestLimitedWritePreservesErrorAndBytes(t *testing.T) {
	// Cenário: CORE-STREAM-012 — Registra somente bytes aceitos na escrita limitada
	// Dado um destino que aceita parte dos bytes e retorna erro
	// Quando LimitedWriter tentar escrever
	// Então deve preservar a falha e a quantidade efetivamente gravada

	failure := errors.New("sem espaço para gravação")
	w := NewLimitedWriter(context.Background(), writerErrorAfterBytes{n: 2, err: failure}, 10, nil)

	n, err := w.Write([]byte("abc"))
	if !errors.Is(err, failure) || n != 2 || w.Written() != 2 {
		t.Fatalf("erro de gravação deve manter contagem real: %d / %d / %v", n, w.Written(), err)
	}
}

func (emptyReader) Read([]byte) (int, error) { return 0, nil }

func (r *readerErrorAfterBytes) Read(dst []byte) (int, error) {
	n := copy(dst, r.data)
	r.data = r.data[n:]

	return n, r.err
}

func (w writerErrorAfterBytes) Write(data []byte) (int, error) {
	return min(w.n, len(data)), w.err
}

func (r cancelingReader) Read(data []byte) (int, error) {
	n := copy(data, []byte("segredo de log"))

	r.cancel()

	return n, nil
}
