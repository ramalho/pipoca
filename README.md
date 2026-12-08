# pipoca
Chat simples, bem simples

Um chat minúsculo para pessoas na mesma rede local
(por exemplo, uma LAN party).
Back end em Go, front end em HTMX, sem login:
um único binário com tudo embutido,
funciona offline.

## Como rodar

    go build && ./pipoca          # escuta na porta :8080
    ./pipoca -addr :9000          # outra porta

Ao iniciar, o programa mostra os endereços
que as outras máquinas da rede devem abrir.
As mensagens ficam na memória (as últimas 200)
e se perdem quando o servidor é reiniciado.

## Páginas

- `/` — escolha um nome de usuário (guardado num cookie)
  e entre no chat.
- `/chat` — o chat:
  o fluxo de mensagens e um campo para enviar mensagens.
- `/screen` — só o fluxo de mensagens, com letras maiores,
  para um projetor ou uma TV compartilhada.
  Não precisa de nome de usuário.
  Um QR code com o endereço para entrar no chat
  aparece acima das mensagens;
  tecle **C** para esconder ou mostrar o QR code.

O QR code usa o endereço com que a página `/screen` foi aberta.
Se `/screen` for aberta na própria máquina do servidor como `localhost`,
o QR code usa o primeiro endereço da rede local dessa máquina;
se ela tiver várias interfaces de rede,
abra `/screen` usando o endereço IP que os convidados devem usar.
