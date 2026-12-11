# Macchina Zero

[Macchina Zero](https://macchinazero.com) is a link and discussion site for
Italy’s hacker community. Readers can follow communities, catch up on new
replies in long threads and spend *streetcred* to post, vote or start a community.

Go renders the HTML on the server. One binary embeds the templates, static
assets and Lua scripts. Redis is the only database.

## Try it locally

Install Go 1.27.5 (the exact version in [go.mod](go.mod)) and Redis 6.2 or
newer. With `redis-server` on your PATH, run

```sh
make demo
```

Open [127.0.0.1:8080](http://127.0.0.1:8080) and sign in as `operator` with
the temporary access key printed in your terminal. Ctrl+C stops the demo
and discards its private Redis database.

Run `make test` to check the code or `make build` to build the server.
Node.js is optional and enables the avatar and proof-of-work JavaScript tests.

See the [guide](GUIDE.md) for persistent setup, moderation and implementation
details. Macchina Zero is released under the [MIT license](LICENSE).
