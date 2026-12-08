Generate Caddy pass

sudo docker run --rm -it caddy:2-alpine caddy hash-password

aws login

aws login --profile dashboard-local

local dev commands
docker compose up --build
docker compose --profile observability up --build
