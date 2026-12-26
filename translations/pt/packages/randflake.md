---
id: c6fb06cc6cc2bcfd669fca4de7868882
author: Lemon Mint
title: 'Randflake ID: Geração Distribuída de IDs Únicos de 64 Bits com o Block Cipher Sparx64'
description: Gerador distribuído de IDs únicos de 64 bits que combina um timestamp de 30 bits, um node ID de 17 bits, um contador local de 17 bits e o block cipher ARX Sparx64 para IDs imprevisíveis.
language: pt
date: 2024-12-09T14:50:44.030047Z
path: /randflake
go_package: gosuda.org/randflake
go_repourl: https://github.com/gosuda/randflake.git
category: security
---

Considere uma situação em que seja necessário gerar números aleatórios únicos de 64 bits, sem que partes externas consigam prever o número seguinte ou o anterior.

Nesse caso, pode-se gerar um valor aleatório de 8 bytes, verificar se ele já existe no banco de dados e, então, armazená-lo caso seja único.

Contudo, esse método apresenta diversas desvantagens. É necessário armazenar cada número gerado em um banco de dados para assegurar a unicidade. A exigência de pelo menos um round trip ao banco de dados gera problemas de latência, particularmente em um ambiente distribuído no qual a escalabilidade é crucial.

Para solucionar esses problemas, apresentamos o Randflake ID: um gerador distribuído, uniforme, imprevisível e único de IDs aleatórios.

## Como Funciona o Randflake ID?

O Randflake ID é inspirado no Snowflake ID, o mecanismo de geração de IDs k-sorted amplamente utilizado e desenvolvido pela X (anteriormente Twitter).

O Snowflake ID utiliza o timestamp atual, um node ID e um contador local para gerar um identificador.

Expandimos ainda mais essa abordagem para a geração de IDs únicos aleatórios e adicionamos um novo elemento de chave secreta.

A ideia central consiste em adicionar uma camada de block cipher ao gerador de IDs únicos existente, de modo a tornar inviável a previsão da relação entre os números.

Um block cipher é uma função criptográfica fundamental que transforma um bloco de plaintext de comprimento fixo em um bloco de ciphertext de mesmo comprimento. Essa transformação é regida por uma chave criptográfica. A característica distintiva de um block cipher é a sua reversibilidade: trata-se necessariamente de uma função um-para-um (bijetiva), assegurando que cada entrada única corresponda a uma saída única, e vice-versa. Essa propriedade é crucial para a descriptografia, permitindo que o plaintext original seja recuperado a partir do ciphertext quando a chave correta é aplicada.

Ao empregar um block cipher como uma função um-para-um, podemos garantir que cada entrada única produza uma saída única correspondente dentro do intervalo definido.

## A estrutura e as considerações de design

Com base nesses conceitos fundamentais, examinemos como o Randflake ID implementa essas ideias na prática.

A estrutura do Randflake ID inclui um unix timestamp de 30 bits com precisão de segundos, um identificador de nó (node identifier) de 17 bits, um contador local de 17 bits e um block cipher de 64 bits baseado no algoritmo sparx64.

A seguir, apresentam-se algumas decisões de design:

- Algumas instâncias de VM no Google Cloud Platform conseguem sincronizar o relógio com precisão de 0.2ms, porém esse nível de exatidão não está disponível na internet pública ou em outros provedores de nuvem.

- Selecionamos a precisão de segundos porque só é possível sincronizar efetivamente o relógio entre nós com resolução de alguns milissegundos.

- O identificador de nó de 17 bits permite 131072 geradores individuais no mesmo instante, que podem ser atribuídos por processo, por núcleo (per-core) ou por thread.

- Em sistemas de alto throughput, um contador local de 17 bits pode ser insuficiente. Para atender ao throughput exigido, podemos atribuir múltiplos geradores, cada um com um node ID distinto, para operar em um único processo ou thread.

- Adotamos o sparx64 como block cipher de 64 bits, um block cipher moderno e leve baseado em ARX.

- Os Randflake IDs oferecem rastreabilidade interna, revelando seu node ID de origem e seu timestamp apenas àqueles que possuem a chave secreta.

- O throughput máximo teórico é de 17,179,869,184 ID/s, o que é suficiente para a maioria das aplicações em escala global.

## Pseudocódigo de geração do Randflake ID

Para ilustrar ainda mais o processo de geração do Randflake ID, o pseudocódigo em Python a seguir apresenta uma implementação simplificada:

```python
import time
import struct
from .sparx64 import Sparx64

# Constantes
RANDFLAKE_EPOCH_OFFSET = 1730000000  # Domingo, 27 de outubro de 2024, 03:33:20 UTC

# Alocação de bits
RANDFLAKE_TIMESTAMP_BITS = 30  # 30 bits para timestamp (vida útil de 34 anos)
RANDFLAKE_NODE_BITS = 17  # 17 bits para node id (máximo de 131072 nós)
RANDFLAKE_SEQUENCE_BITS = 17  # 17 bits para sequence (máximo de 131072 sequências)

# Constantes derivadas
RANDFLAKE_MAX_TIMESTAMP = RANDFLAKE_EPOCH_OFFSET + (1 << RANDFLAKE_TIMESTAMP_BITS) - 1
RANDFLAKE_MAX_NODE = (1 << RANDFLAKE_NODE_BITS) - 1
RANDFLAKE_MAX_SEQUENCE = (1 << RANDFLAKE_SEQUENCE_BITS) - 1

class Randflake:
    def __init__(self, node_id: int, secret: bytes):
        self.node_id = int(node_id)
        self.sequence = int(0)
        self.rollover = int(time.time())
        self.sbox = Sparx64(secret)

    def _new_raw(self) -> int:
        while True:
            now = int(time.time())

            self.sequence += 1
            sequence = self.sequence

            if sequence > RANDFLAKE_MAX_SEQUENCE:
                if now > self.rollover:
                    self.sequence = 0
                    self.rollover = now
                    sequence = 0
                else:
                    continue

            timestamp = now - RANDFLAKE_EPOCH_OFFSET
            return (timestamp << 34) | (self.node_id << 17) | sequence

    def generate(self) -> int:
        id_raw = self._new_raw()
        src = struct.pack("<q", id_raw)
        dst = bytearray(8)
        self.sbox.encrypt(dst, src)
        return struct.unpack("<q", dst)[0]
```

Uma implementação pronta para produção do Randflake, com um mecanismo de lease de node ID, está disponível no [GitHub](https://github.com/gosuda/randflake).

## Outras considerações

Nesta seção, discutiremos algumas considerações adicionais para a implementação do Randflake ID.

### Coordenação de node ID

Sugerimos a coordenação de node ID baseada em lease.

Nessa abordagem, um serviço central de coordenação atribui um node ID único a cada gerador.

Esse node ID não é reatribuído durante o período de lease para assegurar a unicidade, reduzindo a necessidade de comunicação frequente com o serviço de coordenação.

O gerador que detém o lease pode solicitar a renovação do lease ao serviço de coordenação caso a condição de renovação seja atendida.

A condição de renovação refere-se a um conjunto de critérios que devem ser satisfeitos para que o lease seja renovado, como o gerador ainda estar ativo e necessitando do node ID.

O leaseholder é o detentor atual do intervalo de node IDs.

O lease é considerado ativo e não expirado caso esteja dentro do seu período de validade.

Dessa maneira, podemos reduzir os round trips para um por período de renovação de lease, minimizando a latência e aprimorando a eficiência em sistemas distribuídos.

### Mitigação contra relógio defeituoso

O serviço de lease deve verificar a consistência do timestamp ao alocar um lease. O tempo de início do lease atribuído deve ser maior ou igual ao tempo de início do último lease.

O gerador deve rejeitar a solicitação caso o timestamp atual seja menor que o tempo de início do lease ou maior que o tempo de término do lease.

Esse procedimento é importante para proteger a unicidade dos IDs gerados quando o relógio retrocede. Por exemplo, se um relógio retroceder, um novo lease poderia ser atribuído com um tempo de início anterior ao de um lease previamente atribuído, levando potencialmente à geração de IDs duplicados. Ao rejeitar solicitações com timestamps dentro de um período de lease existente, prevenimos esse cenário e mantemos a unicidade dos IDs.

### Uniformidade da distribuição de IDs

![Histograma da distribuição de IDs](/assets/images/randflake/histogram.png)

Com base no histograma acima, podemos observar que a distribuição dos Randflake IDs gerados é muito uniforme. Isso sugere que a distribuição de IDs pode ser utilizada diretamente como sharding key.

## Conclusão

Neste artigo, apresentamos o Randflake, um algoritmo inovador de geração de IDs que combina as vantagens do Snowflake e do Sparx64.

Esperamos que este artigo tenha proporcionado uma compreensão abrangente do Randflake e de sua implementação.

Você pode encontrar o código-fonte completo do Randflake no [GitHub](https://github.com/gosuda/randflake).

Caso tenha dúvidas ou sugestões, não hesite em entrar em contato. Também estamos em busca de colaboradores para ajudar a aprimorar o Randflake e implementá-lo em outras linguagens de programação.

Planejamos lançar um serviço de coordenação pronto para produção para o Randflake e o Snowflake, que será disponibilizado em código aberto no GitHub. Fique atento às atualizações!
