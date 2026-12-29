# Tally 🫛

**A simple app for counting things**

- 🧮 Counters: increment, decrement, or set a specific value
- 🪵 Counter history to track your progress
- 🌱 Super lightweight: one binary, single user, SQLite storage

## Usage

🔗 <https://tally.a13i.dev>

## Development

Tools: [Go](https://go.dev) ∙ [pnpm](https://pnpm.io/) ∙ [mise](https://mise.jdx.dev)

```sh
mise run dev    # start the web server with hot reload
mise run fmt    # format Go code and templates
mise run test   # run tests
```

See [`mise.toml`](./mise.toml) for required environment variables, including the username and password. To generate a password hash:

```bash
htpasswd -nBC 12 "" | tr -d ':\n'
```

During development, use username `tally` and password `tally`.

## Credits

- Open source packages listed in [go.mod](./go.mod) and [package.json](./package.json)
- Icons by [Lucide](https://lucide.dev)

Thanks 🙏
