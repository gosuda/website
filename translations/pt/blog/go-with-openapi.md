---
id: e10df2108115b462a5ac2a289080a901
author: iwanhae
title: Go e o ecossistema OpenAPI
description: Apresenta bibliotecas e estratégias utilizáveis no desenvolvimento de APIs baseadas em OpenAPI com a linguagem Go.
language: pt
date: 2024-10-18T06:07:43.092628696Z
path: /blog/posts/go-and-the-openapi-ecosystem-zd5a8e472
category: api
---

### Introdução

Ao desenvolver um servidor de Production Backend na linguagem Go, um dos primeiros impasses encontrados pela quase totalidade dos desenvolvedores é o seguinte:

> Documentação de API, como realizá-la?

Ao investigar brevemente essa questão, constata-se que é vantajoso elaborar documentos em conformidade com a especificação OpenAPI, o que conduz naturalmente à busca por bibliotecas que se integrem ao OpenAPI. Contudo, mesmo após tomar essa decisão, surge o problema subsequente:

> Existem inúmeras bibliotecas relacionadas ao OpenAPI; qual devo utilizar?

Este documento constitui uma breve apresentação de bibliotecas elaborada para iniciantes em Go que enfrentam essa situação. Trata-se de um texto redigido com base no cenário do final de 2024; considerando que o ecossistema da linguagem está em constante transformação, recomenda-se utilizá-lo como referência enquanto se acompanha continuamente as atualizações mais recentes.

### Estratégias das bibliotecas em relação ao OpenAPI

Embora seja um ponto possivelmente já conhecido, o OpenAPI é uma especificação destinada a definir e documentar claramente uma REST API. Ao definir os endpoints da API, os formatos de requisição e de resposta em formato YAML ou JSON, ele oferece grande auxílio não apenas aos desenvolvedores, mas também à automação da geração de código no frontend e no backend, reduzindo repetições desnecessárias e minimizando pequenos erros humanos.

A fim de integrar o OpenAPI de maneira natural ao projeto, as bibliotecas do ecossistema Go adotam, em linhas gerais, as três estratégias a seguir.

#### 1. Combinação de comentários em Go em um documento de especificação OpenAPI

Um dos aspectos delicados ao desenvolver uma API em conformidade com o OpenAPI reside no fato de que a documentação real e o código que a implementa encontram-se em arquivos distintos e em locais completamente diferentes; consequentemente, ocorre com frequência maior do que se imagina que o código seja atualizado sem a devida atualização do documento, ou que o documento seja atualizado sem a atualização do código.

Para ilustrar com um exemplo simples:

1. A lógica referente a uma API foi modificada no arquivo `./internal/server/user.go`,
2. mas o documento real encontra-se em `./openapi3.yaml`, e a respectiva alteração pode ser acidentalmente esquecida.
3. Caso se abra um Pull Request sem perceber esse problema nas alterações e se solicite a revisão dos colegas,
4. os revisores também não visualizarão alterações em `./openapi3.yaml`,
   o que pode resultar na situação indesejável em que a especificação da API permanece inalterada enquanto a implementação real da API foi modificada.

Redigir a documentação da API na forma de comentários em Go permite mitigar esse problema em certa medida. Como o código e a documentação residem no mesmo local, é possível atualizar os comentários concomitantemente à modificação do código. Existem ferramentas que geram automaticamente documentos de especificação OpenAPI com base nesses comentários.

Um projeto representativo é o [Swag](https://github.com/swaggo/swag). O Swag realiza o parsing dos comentários do código Go para gerar um documento no formato OpenAPI 2. A utilização é simples: basta escrever comentários acima da função handler, seguindo o formato definido por cada biblioteca.

```go
// @Summary Criação de usuário
// @Description Cria um novo usuário.
// @Tags Users
// @Accept json
// @Produce json
// @Param user body models.User true "Informações do usuário"
// @Success 200 {object} models.User
// @Failure 400 {object} models.ErrorResponse
// @Router /users [post]
func CreateUser(c *gin.Context) {
    // ...
}
```

Ao redigir os comentários dessa maneira, a CLI denominada Swag efetua o parsing desses comentários e gera o documento OpenAPI 2. Geralmente, esse processo é executado no fluxo de CI, e o documento de especificação OpenAPI gerado é distribuído no Git Repository, no artefato final de build ou em um sistema externo dedicado ao gerenciamento de documentação de APIs, sendo utilizado na colaboração com outros projetos.

**Vantagens:**

- Como os comentários acompanham o código, **reduz-se a probabilidade de divergência entre o código real e a documentação.**
- Sem a necessidade de ferramentas adicionais ou configurações complexas, é possível realizar uma **documentação prática e flexível** apenas por meio de comentários.
- Como os comentários não afetam a lógica real da API, trata-se de uma abordagem conveniente para **adicionar funcionalidades temporárias cuja divulgação em documentação não seria desejável.**

**Desvantagens:**

- Com o aumento do número de linhas de comentários, **a legibilidade de um único arquivo de código pode ficar comprometida.**
- Pode ser **difícil expressar** integralmente toda a especificação da API **em formato de comentários.**
- Como a documentação não impõe restrições ao código, **não há garantia de que o documento OpenAPI corresponda à lógica real.**

## 2. Geração de código Go a partir de um documento de especificação OpenAPI

Existe também a abordagem que estabelece a Single source of Truth (SSOT) não no código Go, mas na própria documentação. Trata-se de definir primeiramente a especificação OpenAPI e, com base no conteúdo definido, gerar o código Go. Como a especificação da API gera diretamente o código, essa prática permite consolidar uma cultura de desenvolvimento em que o design da API precede a implementação; além disso, como a definição da especificação constitui o primeiro passo na ordem de desenvolvimento, apresenta a vantagem de prevenir precocemente o inconveniente de só identificar omissões após a conclusão da implementação, exigindo alterações simultâneas na especificação e em todo o código.

Os projetos representativos que adotam essa abordagem são o [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) e o [OpenAPI Generator](https://github.com/OpenAPITools/openapi-generator/tree/master/samples/server/petstore/go-echo-server). A utilização é simples:

1. Redige-se um documento YAML ou JSON em conformidade com a especificação OpenAPI;
2. Executa-se a CLI;
3. O código stub em Go correspondente é gerado;
4. Resta apenas implementar diretamente a lógica detalhada de cada API para que seja utilizada por esse stub.

A seguir apresenta-se um exemplo de código gerado pelo oapi-codegen.

```go
// StrictServerInterface representa todos os handlers do servidor.
type StrictServerInterface interface {
	// ...
	// Retorna todos os pets
	// (GET /pets)
	FindPets(ctx context.Context, request FindPetsRequestObject) (FindPetsResponseObject, error)
	// ...
}
```

Por intermédio da interface acima, o código gerado pelo oapi-codegen apresenta uma estrutura que executa o parsing e a Validation de query parameters, header e body, e invoca o method apropriado declarado na interface. Ao usuário cabe apenas implementar a concretização dessa interface para concluir o trabalho necessário à implementação da API.

**Vantagens:**

- Como **a especificação é elaborada antes do início do desenvolvimento**, a abordagem favorece o **andamento paralelo das atividades** em cenários de colaboração entre múltiplas equipes.
- Como o código referente às **tarefas repetitivas e mecânicas** é **gerado automaticamente**, observa-se um **aumento na eficiência do trabalho**, mantendo-se ainda **vantagens para o debugging**.
- É mais fácil garantir que **a documentação e o código permaneçam sempre consistentes entre si.**

**Desvantagens:**

- Caso não haja familiaridade com a própria especificação OpenAPI, **há uma certa curva de aprendizado inicial.**
- Como a estrutura do código responsável pelo tratamento das APIs é gerada automaticamente pelo projeto, **pode ser difícil atender a necessidades de personalização.**

> Comentário do autor.
> Em outubro de 2024, o código Go gerado pelo OpenAPI Generator impõe não apenas a lógica da API, mas toda a estrutura do projeto, resultando em uma arquitetura rígida e inadequada para adicionar as diversas funcionalidades exigidas em um ambiente real de Production. Recomenda-se enfaticamente que aqueles que optarem por essa abordagem utilizem o oapi-codegen. O autor utiliza oapi-codegen + echo + StrictServerInterface.

## 3. Geração de documento de especificação OpenAPI a partir de código Go

Quando dezenas ou centenas de pessoas desenvolvem simultaneamente sobre o mesmo servidor, um problema inevitável é a perda de uniformidade entre as APIs individuais. Como exemplo intuitivo, ao declarar a especificação de mais de 100 API Endpoints em um único arquivo YAML do OpenAPI, tal arquivo se tornará uma estrutura desproporcional com mais de 10.000 linhas; ao declarar novos API Endpoints, a uniformidade global da API começará inevitavelmente a se deteriorar, com duplicações de modelos idênticos, omissão de campos e surgimento de nomenclaturas de Path fora da convenção.

Para solucionar tais problemas, poder-se-ia designar um Owner específico para gerenciar o YAML do OpenAPI ou desenvolver um Linter capaz de detectar desvios automaticamente durante o processo de CI; contudo, também é possível definir uma Domain-specific language (DSL) na linguagem Go para assegurar de forma compulsória que todas as APIs mantenham uniformidade consistente.

O projeto representativo que utiliza essa técnica é o Kubernetes (construído internamente, sem biblioteca externa), podendo-se igualmente recorrer a projetos como [go-restful](https://github.com/emicklei/go-restful) e [goa](https://goa.design/). A seguir apresenta-se um exemplo de utilização do `goa`.

```go
var _ = Service("user", func() {
    Method("create", func() {
        Payload(UserPayload)
        Result(User)
        HTTP(func() {
            POST("/users")
            Response(StatusOK)
        })
    })
})
```

Ao escrever código Go passível de compilação conforme demonstrado acima, obtém-se a vantagem de concluir simultaneamente a implementação e a definição documental da API `POST /users`.

**Vantagens:**

- Como tudo deriva do código, **é mais fácil manter a consistência das APIs em todo o projeto**.
- Aproveitando o sistema de tipagem forte do Go, é possível obter uma **especificação mais precisa e inequívoca** do que ao utilizar todos os recursos do OpenAPI 3.

**Desvantagens:**

- É necessário **aprender a DSL definida por cada framework**, e **sua adoção em códigos preexistentes pode ser difícil.**
- Como é obrigatório seguir as regras propostas pelo framework, **a liberdade e a flexibilidade podem ficar reduzidas.**

**Considerações finais**

Cada abordagem possui vantagens e desvantagens, sendo fundamental selecionar aquela que melhor se adequa aos requisitos do projeto e às preferências da equipe. O aspecto mais relevante em todas as circunstâncias não consiste em determinar qual método é intrinsecamente superior, mas sim em realizar uma avaliação criteriosa sobre qual solução é mais apropriada à situação atual, elevando a produtividade de desenvolvimento para desfrutar de um **encerramento antecipado do expediente** e de um **equilíbrio satisfatório entre vida profissional e pessoal**.

Embora este texto tenha sido redigido com base em outubro de 2024, o ecossistema Go e OpenAPI encontra-se em evolução contínua; portanto, considerando o intervalo até o momento da leitura, recomenda-se acompanhar continuamente a situação atual de cada biblioteca e projeto, bem como as alterações em suas respectivas vantagens e desvantagens.

Desejo-lhe uma feliz jornada com Go! 😘
