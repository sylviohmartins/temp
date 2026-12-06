# Exemplos de experiências no terminal

Os exemplos são fictícios e demonstram padrões de comunicação. Adapte idioma, componentes, símbolos, recuos e contratos à CLI utilizada.

## Consulta

```text
● Consultando endpoint · portal / staging
    ✓ Parâmetros validados
    ✓ Resposta recebida · HTTP 200

    Endpoint    https://example.com/health
    HTTP        200

✓ Consulta concluída
```

Comunique apenas o resultado comprovado pela consulta.

## Alteração com confirmação

```text
● Atualizando projeto · portal
    ✓ Configuração validada

    Nome    Portal Web → Portal Corporativo

    Confirmar atualização?
    > Atualizar
      Cancelar

    ✓ Atualização confirmada
    ✓ Configuração persistida

✓ Projeto atualizado
```

A confirmação exibida pressupõe uma resposta humana efetiva.

## Prévia

```text
● Planejando implantação · staging
    ✓ Configuração validada
    ✓ Plano preparado

    Aplicação    portal
    Versão       v1.2.3

✓ Prévia concluída · nenhuma implantação realizada
```

Não apresente efeitos remotos como realizados.

## Falha

```text
● Consultando repositório · portal
    ✓ Parâmetros validados
    ✕ Consulta não concluída
      A credencial foi recusada.
      Confira a referência de autenticação.
```

Preserve o código de saída correspondente à falha.

## Falha parcial

```text
● Exportando arquivos
    ✓ Arquivo publicado
    ✕ Limpeza do temporário não concluída

    Arquivo       /tmp/export.zip
    Temporário    /tmp/export.part
```

Preserve o arquivo válido publicado e comunique a pendência de limpeza.

## Saída estruturada

```json
{"status":"success","environment":"staging","version":"v1.2.3"}
```

O formato é ilustrativo. Utilize somente os campos, registros e códigos previstos pelo contrato real.
