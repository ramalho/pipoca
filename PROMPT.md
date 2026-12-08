I want to create a simple chat app for people in the same LAN party,
with a few dozen users.

Back-end in Go, front end in HTMX. No login needed.
On the first page the user types a username.

On the chat page, a div shows the most recent messages,
writing from the bottom and pushing older messages to the top.
Each message is shown as "[username]: text".

Below that div, a label showing the username,
a field to type the message, and a send button.
