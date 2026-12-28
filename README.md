# plugin-stop

The command `charly stop` stops a running deployment. Its disk is kept, and `charly start` runs it again.

```console
$ charly stop web
```

`web` is the name of a deployment in the project's `charly.yml`, such as a pod or a virtual machine. For a deployment that is
written inside another one, put the outer name first: `charly stop lab.db` stops `db` inside `lab`.

The command waits until the deployment has stopped, then ends with exit code 0 and prints nothing. If the deployment cannot be
stopped, the command says why and ends with exit code 1.

A deployment is first asked to end. If it still runs after 90 seconds, or after the longest `stop_timeout` that its services
state, it is ended by force (D-DEP-12 in [`DESIGN.md`](https://github.com/opencharly/opencharly/blob/main/DESIGN.md)).

If another charly command is changing the same deployment, `charly stop` changes nothing and ends with an error that names
the other command's process. Wait until that one has ended, and run `charly stop` again.

To remove the deployment, use `charly deploy del web` instead. The volumes written inside it are removed with it (D-VOL-5).

## Develop

This repository is a plugin: the program that charly runs for this one command.

```sh
go test ./params -update      # after a change in schema/: writes params/cue_types_gen.go, which is committed with it
go vet ./... && golangci-lint run ./... && go test -race -count=1 ./...
```

The tests start the plugin as a program of its own. Go does not notice when that program has changed, and would show the
result of an earlier run; `-count=1` makes it run them every time.
