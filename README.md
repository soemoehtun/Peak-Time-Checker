# Peak Time Checker

Analyze telecom KPI workbooks, find winning peak rows, and export XLSX with **Peak Results** and **Raw Data**. Includes an English / Myanmar guide and a responsive mobile layout.

## Files to upload to GitHub

Upload this folder's contents to the repository root, including hidden `.gitignore` and `.dockerignore` files. Keep `server/`, `cloud/`, and `web/dist/` intact. Do not upload `node_modules`, `.env` files, local credentials, or old Windows `.exe` builds.

## Run locally

Install Go 1.26 or newer. The prebuilt frontend is included; Node.js is not required for the local Go app.

```sh
go build -trimpath -o peak-time-checker ./server
./peak-time-checker -addr 127.0.0.1:8080 -web web/dist
```

Open <http://127.0.0.1:8080>. Local uploads and jobs expire after two hours and are kept in one running process.

## Host on Vercel

The hosting adapter uses a container with the existing Go calculation engine, a Node.js server, and **private Vercel Blob** storage. `Dockerfile.vercel` builds the Go binary and browser upload client. Keep the project's Root Directory at this repository root; leave Framework Preset as **Other** and build/output overrides unset so Vercel can detect the container.

1. Import the GitHub repository into the intended Vercel team.
2. Create a **private** Vercel Blob store in the same region (`sin1`) and connect it to the project for Production and Preview. The upload-token handler needs the provisioned `BLOB_READ_WRITE_TOKEN` environment variable. Enter credentials only through Vercel; never commit them.
3. Deploy the repository. Vercel must support container-image Functions for the selected project/account.
4. Verify upload, worksheet mapping, peak calculation, results, and XLSX download on the deployed URL before sharing it.

The hosted adapter uploads files directly to private Blob, handles each analysis within its HTTP request lifetime, and persists completed results and metadata so another instance can serve them. The upload limit is 30 MiB; the uncompressed workbook limit is 128 MiB. Processing must finish within the project's function duration. File access expires after two hours; Blob objects are automatically removed after one day. Vercel compute/storage usage may incur charges under the account's plan.

The source is prepared for this deployment flow. A successful local build does not establish that a Vercel deployment is live; check the actual deployment status and URL.

## Export behavior

- **Peak Results** contains the winning source rows and selected export columns, without added analysis metadata columns.
- **Raw Data** contains every row and column from the selected worksheet. XLSX source values, cell types, styles, number formats, merged cells, row heights, and column widths are retained. CSV fields remain text; numeric-looking strings are not converted.
- Raw formulas are retained as source formulas. The export includes only the selected source sheet, so formulas referencing other worksheets still require those worksheets to evaluate correctly. The app does not repair formulas.
- `NULL`, `NIL`, `#DIV/0!`, `DIV/0`, `/0`, blanks, NaN, infinite values, and other nonnumeric selected KPI values are skipped during peak calculation and preserved in Raw Data. Numeric `0` remains valid. With multiple selected KPIs, every selected KPI must be valid and meet its threshold.

## Development checks

```sh
go test ./server
npm ci
npm run build:client
npm run test:cloud
```

`package-lock.json` pins the Node dependencies. A patched Zod version is pinned through the package override. Local hosting-adapter tests require permission to listen on localhost.
