# Links recentes do canal

Links que as pessoas já mandaram neste canal, do mais recente para o mais antigo. Quando pedirem algo que já passou, escolha daqui: "a última" é o item 1, "as 5 últimas" são os itens de 1 a 5, "a última do fulano" é o primeiro item que tem o nome dele. Um item pode ter mais de um nome, se mais gente mandou o mesmo link.
{{range $i, $l := .Links}}
{{inc $i}}. {{$l.URL}} (de {{$l.Author}})
{{- end}}
