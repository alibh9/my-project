# car-scan

One-button car check for Windows. Plug an ELM327 adapter (Bluetooth or USB) into the
car's OBD2 socket, open `car-scan.exe`, press the button, and get an Arabic report on
fault codes and the sensors that affect fuel use.

- **Read-only.** `obd/elm.go` refuses every OBD2 service that can change something in the
  car, including clearing codes. There is no reprogramming.
- Works with adapters that speak the ELM327 command set. Adapters locked to their own
  app (ThinkDiag, for example) do not work.
- Every check saves a `.json` report and a `.log` of the raw exchange in `reports/`.
- The limits in `obd/judge.go` are rules of thumb. Only stored fault codes are reported as faults.

Status: tested against the simulated K-Line car in `obd/obd_test.go` and against
[ELM327-emulator](https://github.com/Ircama/ELM327-emulator) (CAN). Not yet tested on a
real car or a real adapter, and the Bluetooth LE path has not been run with a device.

```
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -s -w" -o car-scan.exe .
```

Useful flags: `-port COM5`, `-engine 3.5`, `-once` (no page, JSON output), `-list`.
