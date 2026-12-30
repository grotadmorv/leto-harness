# leto-harness

Agent harness in [Blood](https://blood-lang.org), built from scratch.

Needs Blood 0.0.26, Clang 16 or later, `curl`, and `runc` for the shell tool.

```sh
blood build leto.main -o leto --release
scripts/rootfs.sh
./leto "your question"
```

`apps/leto` wires the program. Each folder in `pkg` is a package that declares its dependencies and the host access it may use.

```sh
git config core.hooksPath .githooks
scripts/check.sh
blood run eval.main
```

`scripts/check.sh` runs the lint and every test, including the real sandbox; the hook runs it before each push. The evaluation asks a real model and needs `OPENROUTER_API_KEY`.
