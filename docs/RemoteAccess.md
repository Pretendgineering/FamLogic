# Reaching FamLogic from outside the house

Read [`Install.md`](Install.md) first. This page is for when your family needs FamLogic away from home wifi. You do not need any of it to run FamLogic at home. If you skip it, everything still works on your home network.

FamLogic never opens a port on your router, never changes a firewall on its own, never turns off certificate checks, and never puts a password or key in a report. Every choice below is yours to make, and each one is done outside FamLogic.

## Choose a way in

| Way | Who can reach it | What you set up | What it costs you in privacy |
|---|---|---|---|
| Home network only | Phones and computers on your wifi | Nothing | Nothing leaves the house |
| Tailscale or another private network | Only devices you have added to it | An account with the service, its app on the server and on each phone | The service knows which of your devices talk to each other |
| WireGuard on your own router | Only devices with a key you gave them | A WireGuard server on your router or computer, one key per phone | Nothing beyond your own router |
| HTTPS reverse proxy on a public address | Anyone who knows the address | A domain name, a router port forward, a certificate (Caddy gets one by itself) | The address is public and will be scanned by strangers; the sign-in is the only door |
| Cloudflare Tunnel or similar | Anyone who knows the address | A domain and a tunnel account | The company in the middle can see all your traffic |

For a family, a private network (Tailscale or WireGuard) is the safest start: the server is never on the public internet. Choose a public address only if people outside the family need to open links, such as guests with an event invitation.

Android release builds need `https`. A private network works for this too, because the tools above can give each device an `https` name. Debug builds may use plain `http` on the home network.

## Keep the server itself closed

In every case below, make FamLogic listen only on the computer, so the proxy or private network is the one way in. In `deploy/docker-compose.yml` change the port line to:

```yaml
    ports:
      - "127.0.0.1:8090:8090"
```

Then restart with `docker compose -f deploy/docker-compose.yml up -d`. Do not forward port 8090 from your router.

## A public address with Caddy

This is one example of the proxy route. You need a domain name whose address points at your home (your router's public address), and your router forwarding ports 80 and 443 to the computer that runs Caddy.

A `Caddyfile` next to the compose file:

```
famlogic.example.test {
	reverse_proxy 127.0.0.1:8090
}
```

Run Caddy on the same computer (`docker run --network host -v $PWD/Caddyfile:/etc/caddy/Caddyfile caddy:2`, or install it from your system's packages). It gets and renews the certificate by itself. Set the public address in `deploy/docker-compose.yml` by removing the `#` from the `FAMLOGIC_PUBLIC_URL` line and putting your own address there, then restart.

`FAMLOGIC_PUBLIC_URL` is read and checked at start-up (it must be a full `http://` or `https://` address), but FamLogic does not yet use it to write links, so invitation links are made from the address the person's browser used.

## Tailscale (a private network)

1. Install Tailscale on the server computer and on each family phone, and sign in to the same network.
2. Keep the port line from the previous section.
3. On the server run `tailscale serve --bg 8090`. It gives the computer an `https` address that only your devices can reach, and gets the certificate by itself.
4. Open that address on each phone.

Check the current steps in Tailscale's own documentation, which may have changed.

## Something is wrong

Work down the list and stop at the first one that fits.

- **The page does not load at home.** Open `http://<the computer's address>:8090` from another device on the same wifi. If that fails, the container is not running: `docker compose -f deploy/docker-compose.yml ps`, then `logs server`. A healthy server answers `http://localhost:8090/healthz` on the computer.
- **It loads at home but not outside.** The way in is the problem, not FamLogic. Private network: is it switched on on the phone? Public address: does the name point at your home address (`nslookup famlogic.example.test`), and are ports 80 and 443 forwarded to the proxy computer? Some internet providers share one address between homes and block this, in which case use a private network instead.
- **The browser warns about the certificate.** Do not click through. A certificate warning means the name does not match, the certificate has expired, or something else is answering. With Caddy, `docker logs` on its container says why it could not get one, most often that port 80 is not reachable from outside. Fix the cause; FamLogic will not work around it, and the Android app will refuse the connection too.
- **The Android app says it needs https.** Release builds will not use plain `http`. Use one of the `https` routes above.
- **It worked and then stopped.** Your home address may have changed. A domain that points at your home needs updating when it does; a private network does not.

When you ask someone for help, share the text of the error and what you tried. Do not share the setup password, the recovery kit, a key file or a session token.

## Not built yet

A guide inside the app (in setup and the This server card), automatic checks of reachability, DNS and certificates, and a sanitized report button are still to come. This page is the written version of that guide.
