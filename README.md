# Host Peak Time Checker

This folder contains the Go server and a prebuilt web frontend. Install Go 1.26 or later on the build machine. You can build it without Node.js.

From this folder:

```sh
go build -trimpath -o peak-time-checker ./server
./peak-time-checker -addr "0.0.0.0:${PORT:-8080}" -web web/dist
```

For a local test, run `./peak-time-checker` and open <http://127.0.0.1:8080>. For a hosted web service, use the build command above and let your host direct HTTP traffic to the configured process port. Leave `web/dist` next to `server` and run from this folder.

The Go server serves the UI and handles file uploads, processing, and exports on the same address. The running process needs writable temporary storage. Use one instance because the job registry is in memory. Run `./peak-time-checker -help` to see the file size, expiry, and worker limits.
