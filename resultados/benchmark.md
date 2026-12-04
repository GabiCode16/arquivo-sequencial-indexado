# Resultados do benchmark dos índices
## Criação dos índices em memória
| Índice | Tempo de criação |
| B+tree esparsa de produtos | 879.9µs |
| Hash de usuários dos acessos (3022290 chaves) | 2m4.8178363s |

### Produtos: índice parcial em arquivo versus B+tree em memória (média por consulta)
| ID do produto | Índice parcial | B+tree |
| 1000978 | 136545 ns | 3 ns |
| 10504274 | 126937 ns | 33 ns |
| 18001462 | 96852 ns | 94 ns |
| 26402272 | 103826 ns | 96 ns |
| 55400123 | 95174 ns | 121 ns |

### Acessos por usuário: busca sequencial versus hash em memória (média por consulta)
| ID do usuário | Busca sequencial | Hash |
| 541312140 | 18582464180 ns | 633 ns |
| 542663790 | 18949981760 ns | 182 ns |
| 536174999 | 19037421370 ns | 64 ns |
| 529673914 | 18919903540 ns | 47 ns |
| 544578298 | 18941977900 ns | 25 ns |

### Inclusão, remoção lógica e recriação dos índices
| Índice | Inclusão de registros | Remoção lógica de registros | Reconstrução completa |
| B+tree de produtos (10 registros) | 181.2588ms | 197.0298ms | 2.27698ms |
| Hash de acessos (10 registros) | 161.4999ms | 128.0923ms | 2m1.82706686s |

Os registros de teste foram gravados nos arquivos reais, removidos logicamente e os índices em memória foram atualizados. Os arquivos originais são restaurados ao fim do benchmark.
