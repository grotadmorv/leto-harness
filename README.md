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
blood check && blood lint
blood test --skip-tag runc,http
go run ./eval
```

`--tag runc` tests the real sandbox. The evaluation is a separate Go program that asks a real model; set `LETO_BIN` to use a binary you already built.
