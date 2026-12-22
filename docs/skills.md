# Skills

O comportamento da IA vem dos arquivos `.md` em `skills/`. Ao iniciar, o bot lê todos eles (em ordem alfabética, sem subpastas) e junta o conteúdo no prompt de sistema do modelo. O log de inicialização mostra quais foram carregados.

- `personalidade.md`: quem é o Foxy e como ele fala.
- `tratamentoindividual.md`: regras para pessoas específicas do servidor, uma seção por pessoa.

Para criar uma skill, crie um `.md` com instruções diretas ("quando X, faça Y"; "nunca faça Z") e reinicie o bot. Todas as skills vão em todas as conversas, então mantenha-as curtas.

[← Voltar para o README](../README.md)
