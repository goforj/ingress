# Forward TCP and UDP

Both Go builds forward raw IPv4 traffic. **The app handles encryption and authentication.** TCP ports 80, 443 and 18081 are reserved.

With the [GoForj CLI preview](../README.md#deploy-with-goforj), publish port 9000 for an app that listens on 7000.

```sh
forj deploy --publish 9000:7000/tcp --publish 9000:7000/udp
```

These ports bind to **all IPv4 interfaces** by default. Run `forj deploy --publish none` to close them and keep HTTPS. Use `forj deploy:unroute` to withdraw only HTTPS.

## Give an app its own ports

For standalone Docker, use a separate proxy to change ports independently of HTTPS. [Build](../README.md#start-ingress-once-per-host) or [load](docker.md#prebuilt-images) the image first. Start the game server on the `game` network with the alias `game-server`.

```sh
docker run -d --name game-ports --network game --read-only \
  --restart unless-stopped --stop-timeout 35 \
  -p 9000:9000/tcp -p 9000:9000/udp forj-ingress:v0.3.0 \
  serve --project game \
  --listeners '{"tcp:9000":"game-server:7000","udp:9000":"game-server:7000"}'
docker exec game-ports ingress health
```

This proxy needs no certificate or volume. It checks TCP connectivity and resolves the UDP address at startup. Test UDP with a real client. Recreate only this container to change its ports.

## Share listeners with HTTPS

Publish only the ports you need. Adding ports later requires recreating the proxy. After [building the image](../README.md#start-ingress-once-per-host), use this command in place of the original `docker run`.

```sh
docker run -d --name forj-ingress --restart unless-stopped --stop-timeout 35 \
  -v forj-ingress-data:/data -v /etc/forj:/etc/forj:ro \
  -p 80:80 -p 443:443 -p 9000:9000/tcp -p 9000:9000/udp \
  forj-ingress:v0.3.0
```

Connect the proxy to the `game` network where `game-server` listens on port 7000. Register each listener separately.

```sh
docker network connect game forj-ingress
docker exec forj-ingress ingress register --project game \
  --listen tcp:9000 --upstream game-server:7000
docker exec forj-ingress ingress register --project game \
  --listen udp:9000 --upstream game-server:7000
```

Register a different upstream to switch traffic. Established TCP streams stay on the old upstream. UDP drops old associations. Each UDP listener tracks up to 1,024 client addresses and expires idle associations after five seconds.

Remove one listener without changing the others.

```sh
docker exec forj-ingress ingress remove --project game --listen udp:9000
```

## Manage listeners from a deployment script

Supply the complete set of managed listeners for the project. Preview the route table with `check` before applying it.

```sh
listeners='{"tcp:9000":"game-server:7000","udp:9000":"game-server:7000"}'
docker exec forj-ingress ingress check --project game --listeners "$listeners" &&
  docker exec forj-ingress ingress register --project game --listeners "$listeners"
```

Each registration replaces the previous managed set. An empty object removes that set. A conflict with a manual listener fails the update. The project's HTTPS route stays in place.
