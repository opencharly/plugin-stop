# plugin-stop

The command `charly stop` stops a running deployment. Its disk is kept, and `charly start` runs it again.

```console
$ charly stop web
```

`web` is the name of a deployment, such as a pod or a virtual machine: one that you made on this machine with
`charly deploy add`, or one that is written in the project's `charly.yml`. For a deployment that is written inside another
one, put the outer name first: `charly stop lab.db` stops `db` inside `lab`.

A deployment is first asked to end, and has 90 seconds for it. Where its services state a `stop_timeout` in `charly.yml`, it has
the longest of those times in place of the 90 seconds. What still runs then is ended by force,
and one line says so: `web: stop: still ran after 1m30s, so it was ended by force`. A stop without force prints nothing.

The command waits until the deployment has stopped, by itself or by force, and ends with exit code 0. If the deployment cannot be
stopped, or has not stopped after 10 minutes, the command says why and ends with exit code 1.

If another charly command is changing the same deployment, `charly stop` changes nothing and ends with an error that names
the other command's process. Wait until that one has ended, and run `charly stop` again.

To remove the deployment, use `charly deploy del web` instead. That deletes data, so read first
[what it removes](https://github.com/opencharly/plugin-deploy#readme).

How a stop ends is the rule D-DEP-12 in [`DESIGN.md`](https://github.com/opencharly/opencharly/blob/main/DESIGN.md).

## Develop

This repository is a plugin: the program that charly runs for this one command.

```sh
go test ./params -update      # after a change in schema/: writes params/cue_types_gen.go, which is committed with it
go vet ./... && golangci-lint run ./... && go test -race -count=1 ./...
```

The tests start the plugin as a program of its own. Go does not notice when that program has changed, and would show the
result of an earlier run; `-count=1` makes it run them every time.
