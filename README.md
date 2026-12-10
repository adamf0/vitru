# Vitru

**Composable architecture for Go, built on proportion.**

Diadaptasi dari **Marcus Vitruvius Pollio** (arsitek Romawi kuno penulis *De Architectura* dan perumus tiga pilar arsitektur: *Firmitas* / kokoh, *Utilitas* / berguna, *Venustas* / rapi), **Vitru** adalah CLI scaffolding Go bergaya Laravel Artisan dengan **zero external dependencies** di sisi CLI.

Vitru memungkinkan kamu:
- Memilih **12 arsitektur** secara **tunggal (single)** maupun **kombinasi (multiple)** lewat tiga dimensi ortogonal (**Topology**, **Layer Style**, **Modifier**).
- Memilih **HTTP layer** saat `vitru init` secara interaktif maupun via flag: **Go stdlib `net/http`** (default, zero dependency), **Fiber v2**, **Gin**, atau **Echo v4**.
- Men-generate module dari kerangka kosong hingga **full CRUD + unit/HTTP test** dalam satu perintah (`vitru --module=account --init=crud`), menyinkronkan ulang CRUD dari domain yang diubah (`vitru --update-crud` dengan proteksi checksum SHA-256), serta langsung menjalankan server dengan `vitru serve`.
- Menghasilkan dokumentasi **OpenAPI 3.0 / Swagger** (`docs/swagger.json` + embedded Swagger UI di `/swagger` & `/swagger/doc.json`) tanpa dependensi eksternal lewat `vitru swagger`.
- Menyediakan **MCP Server bawaan (`vitru mcp`)** berbasis JSON-RPC 2.0 stdio agar AI coding agent (Antigravity, Claude Code, Cursor, Codex, dll.) bisa membaca arsitektur, peta file, route, status checksum CRUD, dan menjalankan scaffolding secara instan dari `.vitru.json` **tanpa perlu scan file penuh**.
- Menjaga **konsistensi satu arsitektur per project** lewat `.vitru.json` dan **memigrasi arsitektur keseluruhan** secara aman dengan preview ASCII tree sebelum/sesudah dalam file Markdown (`migration-preview.md`).

---

## Daftar Isi

- [Prasyarat & Instalasi Global](#prasyarat--instalasi-global)
- [Quick Start](#quick-start)
- [Pilihan HTTP Framework (`--http`)](#pilihan-http-framework---http)
- [Matriks 12 Arsitektur & Aturan Kombinasi (`--arch`)](#matriks-12-arsitektur--aturan-kombinasi---arch)
- [Referensi Lengkap Perintah CLI](#referensi-lengkap-perintah-cli)
  - [1. `vitru init` — Inisialisasi Project](#1-vitru-init--inisialisasi-project)
  - [2. `vitru --module=<nama>` — Skeleton atau One-Shot CRUD](#2-vitru---modulenama--skeleton-atau-one-shot-crud)
  - [3. `--create-domain` — Entity, Errors, Events & Tipe Atribut](#3---create-domain--entity-errors-events--tipe-atribut)
  - [4. `--create-repo` — Repository & CRUD / CQRS Handlers](#4---create-repo--repository--crud--cqrs-handlers)
  - [5. `--create-presentation` — HTTP & CMD Entrypoints](#5---create-presentation--http--cmd-entrypoints)
  - [6. `--update-crud` / `vitru update-crud` — Sinkronisasi CRUD dari Domain](#6---update-crud--vitru-update-crud--sinkronisasi-crud-dari-domain)
  - [7. `--create-event` & `--create-usecase` — Custom Event & Use Case](#7---create-event----create-usecase--custom-event--use-case)
  - [8. `vitru migrate` — Migrasi Arsitektur & Preview Tree `.md`](#8-vitru-migrate--migrasi-arsitektur--preview-tree-md)
  - [9. `vitru swagger` — Generate OpenAPI 3.0 & Swagger UI](#9-vitru-swagger--generate-openapi-30--swagger-ui)
  - [10. `vitru sync` — Sinkronisasi `.vitru.json` dari Kode Manual](#10-vitru-sync--sinkronisasi-vitrujson-dari-kode-manual)
  - [11. `vitru serve` / `vitru start` — Jalankan HTTP Server (Ala `php artisan serve`)](#11-vitru-serve--vitru-start--jalankan-http-server-ala-php-artisan-serve)
  - [12. `vitru mcp` — Integrasi MCP Server untuk AI Agent](#12-vitru-mcp--integrasi-mcp-server-untuk-ai-agent)
  - [13. `vitru status` — Inspeksi State Project](#13-vitru-status--inspeksi-state-project)
- [Daftar Lengkap Flag & Alias](#daftar-lengkap-flag--alias)
- [Cara Menjalankan Project Hasil Generate](#cara-menjalankan-project-hasil-generate)
  - [Menjalankan HTTP Server](#menjalankan-http-server)
  - [Daftar Endpoint REST API & Query Filter](#daftar-endpoint-rest-api--query-filter)
  - [Menjalankan Presentation CLI (`cmd`)](#menjalankan-presentation-cli-cmd)
  - [Menjalankan Test](#menjalankan-test)
- [Struktur File `.vitru.json`](#struktur-file-vitrujson)
- [Contoh Struktur Output per Arsitektur](#contoh-struktur-output-per-arsitektur)
- [Catatan Produksi & Kustomisasi](#catatan-produksi--kustomisasi)
- [Credits & Inspirasi](#credits--inspirasi)

---

## Prasyarat & Instalasi Global

**Prasyarat:** Go **1.25+** dan pastikan `$(go env GOPATH)/bin` sudah masuk di `PATH`.

```bash
# Install langsung dari GitHub
go install github.com/adamf0/vitru@latest
```

Atau install dari source lokal:

```bash
git clone https://github.com/adamf0/vitru.git
cd vitru
go install .
```

### Update Vitru Global

Untuk memperbarui binary global `vitru` ke versi/commit terbaru dari GitHub tanpa menunggu cache Go proxy:

```bash
GOPROXY=direct go install github.com/adamf0/vitru@latest
```

Verifikasi instalasi / update:

```bash
which vitru
vitru --help
```

> Jika command `vitru` tidak ditemukan, tambahkan baris ini ke `~/.zshrc` atau `~/.bashrc`:
> ```bash
> export PATH="$PATH:$(go env GOPATH)/bin"
> ```

---

## Quick Start

### Cara 1: Mode Interaktif (Direkomendasikan)

```bash
mkdir myshop && cd myshop
vitru init
```

Vitru akan menanyakan 3 hal secara interaktif:

```text
Nama project / Go module [default: myshop]: example.com/myshop

Pilih arsitektur (boleh 1 saja atau gabung dengan koma):
  Topology : modular, microservices, microkernel (opsional, default: flat)
  Style    : ddd, hexagonal, onion (union), clean, vertical, n-tier, mvc
  Modifier : cqrs, ddd, event-driven
  Contoh   : mvc | hexagonal | modular,cqrs,ddd | microservices,event-driven
Arsitektur [default: modular,cqrs,ddd]: mvc

Perlu pakai HTTP framework?
  1. Tidak (Go stdlib net/http - default, zero dependency)
  2. Fiber (github.com/gofiber/fiber/v2)
  3. Gin   (github.com/gin-gonic/gin)
  4. Echo  (github.com/labstack/echo/v4)
Pilih [1-4 atau stdlib/fiber/gin/echo] (default: 1): 2
```

Lalu buat full CRUD module dalam 1 perintah dan jalankan:

```bash
# Versi singkat (hanya field bawaan ID & UUID):
vitru --module=account --init=crud

# Atau versi lengkap dengan atribut kustom:
vitru --module=account --init=crud attribute=nama:string,email:string

# (Opsional) Generate dokumentasi OpenAPI 3.0 & Swagger UI (/swagger):
vitru swagger

# Jalankan server (otomatis `go mod tidy` jika pilih fiber/gin/echo):
vitru serve --port=8080
```

Setelah berjalan, buka `http://localhost:8080/swagger` untuk Swagger UI (atau `http://localhost:8080/swagger/doc.json` untuk spec OpenAPI 3.0). Jalankan test bawaan dengan `go test -v ./...`.

### Cara 2: Mode Flag Langsung (Cocok untuk Script / CI)

```bash
mkdir myapp && cd myapp
vitru init --arch=modular,cqrs,ddd --http=stdlib --project=example.com/myapp
vitru --module=product --create-domain Product attribute=nama:string,ukuran:int
vitru --module=product --create-repo=Product --domain=Product --init=crud
vitru --module=product --create-presentation=http,cmd
go test -v ./...
go run .
```

---

## Pilihan HTTP Framework (`--http`)

Pilihan framework disimpan di `.vitru.json` (`"http"`) dan otomatis menentukan kode yang dihasilkan di `go.mod`, `main.go`, `app/bootstrap.go`, `common/presentation/HttpHelper.go`, `kernel/Kernel.go` & `plugins/<mod>/Plugin.go` (`microkernel`), `services/<mod>/cmd/http/main.go` (`microservices`), serta `Http.go` + `Http_test.go`.

| Pilihan (`--http=`) | Alias / Input Wizard | Package di `go.mod` | Router Type | `go mod tidy` |
| --- | --- | --- | --- | --- |
| `stdlib` *(default)* | `1`, `net/http`, `none`, `no`, `n`, `tidak` | *(tidak ada — stdlib)* | `*http.ServeMux` (Go 1.22+ method routing) | Tidak perlu |
| `fiber` | `2`, `gofiber` | `github.com/gofiber/fiber/v2 v2.52.16` | `*fiber.App` | Otomatis saat `vitru init` |
| `gin` | `3` | `github.com/gin-gonic/gin v1.12.0` | `*gin.Engine` | Otomatis saat `vitru init` |
| `echo` | `4` | `github.com/labstack/echo/v4 v4.16.6` | `*echo.Echo` | Otomatis saat `vitru init` |

> **Perilaku interaktif `vitru init --arch=...`:**
> - Jika dijalankan di **terminal interaktif (TTY)** tanpa `--http`, Vitru hanya menanyakan pilihan HTTP framework.
> - Jika dijalankan **non-interaktif** (pipe/script/CI) tanpa `--http`, Vitru otomatis menggunakan `stdlib` agar script tidak pernah hang.

---

## Matriks 12 Arsitektur & Aturan Kombinasi (`--arch`)

`--arch` mendukung **1 arsitektur saja (single)** maupun **kombinasi dengan koma (multiple)** lintas 3 dimensi:

| Dimensi | Pilihan | Alias | Struktur / Perilaku |
| --- | --- | --- | --- |
| **Topology** *(maks 1, opsional)* | `modular` | - | Modular Monolith (`modules/<mod>/...` + `common/`) |
| | `microservices` | `microservice` | Service terpisah (`services/<mod>/cmd/{http,cli}` + `services/<mod>/internal/...` + `pkg/common/`) |
| | `microkernel` | `plugin`, `micro-kernel`, `micro_kernel` | Core `kernel/Kernel.go` + `plugins/<mod>/Plugin.go` + `common/` |
| | *(default: flat)* | - | Single app (`internal/...`, atau `features/...` untuk `vertical`) + `common/` |
| **Layer Style** *(maks 1, opsional)* | `ddd` *(default)* | - | `domain/`, `event/`, `application/`, `infrastructure/`, `presentation/` |
| | `hexagonal` | `haxagonal` | `core/domain/`, `core/ports/`, `core/services/` (atau `core/application/` jika + `cqrs`), `adapters/primary/`, `adapters/secondary/repository/` |
| | `onion` | `union` | `core/domain/`, `application/`, `infrastructure/persistence/`, `presentation/` |
| | `clean` | `clean-architecture`, `clean_architecture`, `cleanarchitecture` | `entity/`, `usecase/`, `repository/`, `delivery/` |
| | `vertical` | `vertical-slice`, `vertical_slice`, `vsa` | Vertical Slice (`features/...`: `model/`, `slices/`, `store/`, `http/`, `cmd/`) |
| | `n-tier` | `ntier`, `n_tier`, `layered` | Layered 3-Tier (`models/`, `bll/`, `dal/`, `presentation/`) |
| | `mvc` | - | Model-Service-Repo-Controller (`models/`, `services/`, `repositories/`, `controllers/`) |
| **Modifier** *(boleh 0 atau lebih)* | `cqrs` | - | Split Command/Query per aksi + Handler + Validation + `common/mediator` + `<Domain>Mediator.go` |
| | `ddd` | - | Embed `common.Entity`, Domain Events (`Raise()`), `ResultValue`, Domain Errors |
| | `event-driven` | `eventdriven`, `event_driven`, `eda` | `common/eventbus` Pub/Sub + `Created/Updated/DeletedEvent` + `Subscriber.go` + auto-publish CRUD + assertion event di test |

### Contoh Single Architecture (Tidak Multiple)

```bash
vitru init --arch=microservices
vitru init --arch=cqrs
vitru init --arch=ddd
vitru init --arch=union          # alias untuk onion
vitru init --arch=hexagonal      # atau haxagonal
vitru init --arch=clean          # atau clean-architecture
vitru init --arch=modular
vitru init --arch=vertical       # atau vertical-slice / vsa
vitru init --arch=n-tier         # atau ntier / layered
vitru init --arch=mvc
vitru init --arch=event-driven   # atau eda
vitru init --arch=microkernel    # atau plugin
```

### Contoh Multiple Architecture (Kombinasi)

```bash
vitru init --arch=modular,cqrs,ddd
vitru init --arch=onion,cqrs
vitru init --arch=microservices,cqrs,ddd
vitru init --arch=microservices,event-driven
vitru init --arch=modular,hexagonal,cqrs
vitru init --arch=vertical,cqrs
vitru init --arch=microkernel,hexagonal,event-driven
```

### Aturan Validasi Arsitektur

1. **Maksimal 1 Topology** — menggabungkan `modular,microservices` atau `modular,microkernel` ditolak.
2. **Maksimal 1 Layer Style** — menggabungkan `hexagonal,clean` atau `mvc,n-tier` ditolak.
3. **Modifier bebas digabung** — `cqrs`, `ddd`, dan `event-driven` dapat digabung dengan Topology & Layer Style mana pun, maupun dipakai sendirian.
4. **Kewajiban `--module`** — Topology multi-unit (`modular`, `microservices`, `microkernel`) mewajibkan `--module=<nama>`. Pada Topology flat (`mvc`, `clean`, `hexagonal`, `onion`, `vertical`, `n-tier`), `--module` bersifat opsional (tanpa `--module` masuk ke `internal/` atau `features/`; dengan `--module=account` dipisah ke `internal/account/` atau `features/account/`).
5. **Satu arsitektur konsisten per project** — jika project di-init dengan `mvc` lalu kamu menjalankan `vitru --module=product --arch=modular`, Vitru akan menolak dan menyarankan perintah `vitru migrate --arch=modular --preview` / `--apply`.

---

## Referensi Lengkap Perintah CLI

### 1. `vitru init` — Inisialisasi Project

```bash
# Interaktif (tanya project, arsitektur, dan HTTP framework)
vitru init

# Non-interaktif
vitru init --arch=modular,cqrs,ddd --http=fiber --project=example.com/myapp [--dir=./myapp]

# Shorthand tanpa kata `init` (non-interaktif)
vitru --arch=modular,cqrs,ddd --project=example.com/myapp
```

Menghasilkan:
- `.vitru.json` (metadata project, arsitektur, framework HTTP, dan daftar module)
- `go.mod` (termasuk `require` framework jika memilih `fiber` / `gin` / `echo`)
- `common/` (atau `pkg/common/` untuk `microservices`):
  - `domain/`: `Entity.go`, `Error.go`, `IDomainEvent.go`, `Paged.go`, `Result.go`, `SearchFilter.go`, `UUID.go` (RFC 4122 v4 via `crypto/rand`)
  - `presentation/HttpHelper.go`
  - `mediator/Mediator.go` *(jika `cqrs` aktif)*
  - `eventbus/EventBus.go` *(jika `event-driven` aktif)*
- `kernel/Kernel.go` *(jika `microkernel`)*
- `app/bootstrap.go` & `main.go` *(kecuali `microservices`, yang memakai entrypoint per service)*

### 2. `vitru --module=<nama>` — Skeleton atau One-Shot CRUD

```bash
# 1. Buat kerangka folder kosong sesuai arsitektur di .vitru.json (berisi .gitkeep)
vitru --module=product

# 2. One-shot full CRUD dalam 1 perintah (domain + repo + service/CQRS + http & cmd + test + bootstrap)
vitru --module=account --init=crud
vitru --module=account --init=crud attribute=nama:string,email:string,aktif:bool

# 3. One-shot full CRUD dengan nama domain berbeda dari nama module
vitru --module=billing --domain=Invoice --init=crud attribute=code:string,total:int
```

> Saat file `.go` dibuat di dalam folder yang sebelumnya hanya berisi `.gitkeep`, Vitru otomatis menghapus `.gitkeep` tersebut agar folder tetap bersih.

### 3. `--create-domain` — Entity, Errors, Events & Tipe Atribut

```bash
# Format bare `attribute=...` maupun `--attribute=...` keduanya didukung
vitru --module=product --create-domain Product attribute=nama:string,ukuran:int
vitru --module=product --create-domain=Product --attribute=nama,deskripsi,created_at:time
```

Menghasilkan:
- `<domain>/<Domain>.go` — struct entity, `TableName()`, `New<Domain>(...)`, `Update<Domain>(...)`
- `<domain>/<Domain>Errors.go` — `EmptyData()`, `InvalidUuid()`, `InvalidData()`, `NotFound(id)`
- `<event>/<Domain>CreatedEvent.go`, `<Domain>UpdatedEvent.go` *(jika `ddd` atau `event-driven`)*
- `<event>/<Domain>DeletedEvent.go`, `<Domain>Subscriber.go` *(tambahan jika `event-driven`)*
- `<domaintest>/<Domain>_test.go` — unit test pembuatan, update, error handling, dan domain event

**Field bawaan setiap Domain (otomatis ada):**
- `ID uint` (`json:"id"`)
- `UUID string` (`json:"uuid"`)
- `common.Entity` *(embedded jika modifier `ddd` aktif)*

> Nama atribut `id`, `uuid`, dan `entity` bersifat **reserved** dan akan ditolak agar tidak bentrok dengan field bawaan. Jika `attribute=` tidak diisi, entity hanya memiliki field bawaan tersebut (tetap compile & berjalan penuh di semua layer).

**Tipe atribut yang didukung (`nama` tanpa `:tipe` default ke `string`):**

| Input Tipe | Tipe Go yang Dihasilkan | Contoh |
| --- | --- | --- |
| *(kosong)* / `string` / `str` | `string` | `nama` atau `nama:string` |
| `int` | `int` | `ukuran:int` |
| `int64` | `int64` | `total:int64` |
| `uint` | `uint` | `urutan:uint` |
| `float` / `float64` | `float64` | `harga:float64` |
| `bool` / `boolean` | `bool` | `aktif:bool` |
| `time` / `datetime` / `time.Time` | `time.Time` | `tanggal:time` |

### 4. `--create-repo` — Repository & CRUD / CQRS Handlers

```bash
# Full CRUD repository + application layer (CQRS Command/Query/Mediator atau Service) + test
vitru --module=product --create-repo=Product --domain=Product --init=crud

# Tanpa --init=crud: hanya skeleton interface I<Repo>Repository + struct <Repo>Repository
vitru --module=product --create-repo=Product --domain=Product
```

- `--create-repo` membaca atribut domain dari `.vitru.json` (domain harus dibuat dulu dengan `--create-domain`, atau gunakan one-shot `vitru --module=... --init=crud`).
- Suffix `Repository`/`Repo` dinormalisasi otomatis (`--create-repo=ProductRepository` tetap menghasilkan `IProductRepository` & `ProductRepository`, bukan dobel).
- Jika `cqrs` aktif + `--init=crud`: men-generate 5 folder aksi (`Create<Domain>/`, `Update<Domain>/`, `Delete<Domain>/`, `Get<Domain>/`, `GetAll<DomainPlural>/`), `<Domain>Mediator.go`, dan `<Domain>Application_test.go`.
- Jika `cqrs` tidak aktif + `--init=crud`: men-generate `<Domain>Service.go` dan `<Domain>Service_test.go`.
- Jika `event-driven` aktif + `--init=crud`: `Create`, `Update`, dan `Delete` otomatis mem-publish event ke `common/eventbus` dan diverifikasi di test.

### 5. `--create-presentation` — HTTP & CMD Entrypoints

```bash
vitru --module=product --create-presentation=http
vitru --module=product --create-presentation=cmd       # alias: cli
vitru --module=product --create-presentation=http,cmd
```

Menghasilkan:
- `http`:
  - `Http.go` & `Http_test.go` sesuai HTTP framework di `.vitru.json` (`stdlib` / `fiber` / `gin` / `echo`)
  - Auto-wiring di `app/bootstrap.go` (untuk flat/modular), `plugins/<mod>/Plugin.go` + `app/bootstrap.go` (untuk `microkernel`), atau `services/<mod>/cmd/http/main.go` (untuk `microservices`)
  - Jika dibuat tanpa repo CRUD, tetap valid dengan endpoint `GET /<route>/health`
- `cmd`:
  - `Cmd.go` (mendukung aksi `create`, `list`, `get`, `update`, `delete`)
  - Entrypoint `cmd/<module>/main.go` (atau `services/<mod>/cmd/cli/main.go` untuk `microservices`)

### 6. `--update-crud` / `vitru update-crud` — Sinkronisasi CRUD dari Domain

Jika project sudah di-init dan CRUD sudah di-generate, lalu kamu **mengubah struktur field pada domain** (baik mengedit langsung file `<Domain>.go` seperti `Account.go`/`Product.go`, maupun menjalankan ulang `--create-domain ... --force`), jalankan:

```bash
# Membaca field struct terbaru dari file domain via Go AST lalu menyinkronkan seluruh CRUD
vitru --module=account --update-crud
# atau bentuk subcommand:
vitru update-crud --module=account

# Atau sekalian ubah atribut domain + update CRUD dalam 1 perintah:
vitru --module=account --update-crud attribute=nama:string,email:string,age:int
```

**Aturan proteksi otomatis (SHA-256 Checksum Guard):**
- Setiap kali CRUD di-generate, Vitru mencatat checksum SHA-256 seluruh file CRUD (`Repository`, `Service`/`CQRS Handlers`, `Mediator`, `Http.go`, `Http_test.go`, `Cmd.go`, dan test aplikasi) ke field `crud_checksums` di `.vitru.json`.
- **Jika ada satu saja file CRUD yang sudah kamu ubah-ubah secara manual**, `vitru --update-crud` **otomatis ditolak** dan menampilkan daftar file yang telah dimodifikasi agar logika kustommu tidak pernah tertimpa.
- Jika kamu hanya mengubah field struct di `<Domain>.go` (tanpa mengubah constructor), Vitru ikut menyinkronkan `New<Domain>` & `Update<Domain>`; jika kamu sudah menulis aturan bisnis kustom di `New<Domain>`/`Update<Domain>` dengan signature yang cocok dengan struct, file `<Domain>.go` tetap dipertahankan.

### 7. `--create-event` & `--create-usecase` — Custom Event & Use Case

```bash
# Tambah custom domain event (otomatis berakhiran Event dan implement IDomainEvent + EventBus Event)
vitru --module=product --create-event=ProductArchived

# Tambah custom use case:
# - Pada mode CQRS: membuat folder <Name>/ berisi Command+Handler+Validation (atau Query+Handler)
# - Pada mode non-CQRS: membuat <Name>UseCase.go
vitru --module=product --create-usecase=ApproveProduct --type=command
vitru --module=product --create-usecase=CountProduct --type=query
```

### 8. `vitru migrate` — Migrasi Arsitektur & Preview Tree `.md`

Jika kamu ingin mengganti arsitektur keseluruhan project (misalnya dari `mvc` ke `modular,cqrs,ddd`, atau `modular` ke `hexagonal` / `microservices` / `microkernel`):

```bash
# Langkah 1: Preview aman (TIDAK mengubah file project, menghasilkan migration-preview.md)
vitru migrate --arch=modular,cqrs,ddd --preview
# Custom lokasi file markdown preview:
vitru migrate --arch=modular,cqrs,ddd --preview --out=docs/migrasi.md

# Langkah 2: Setelah meninjau tree Sebelum & Sesudah di file .md, eksekusi migrasi:
vitru migrate --arch=modular,cqrs,ddd --apply
```

Cara kerja `vitru migrate`:
1. Menyinkronkan kode manual terbaru di memori (tanpa mengubah file saat `--preview`) dan membandingkan file yang ada dengan *baseline* arsitektur lama untuk membedakan mana **kode buatan/editan manual kamu** dan mana **boilerplate bawaan Vitru yang belum tersentuh**.
2. Mensimulasikan project target di direktori staging temporer:
   - Seluruh **kode buatan/editan manual kamu** (domain dengan field/method kustom, file model/helper tambahan, custom repository/query DB, custom service, custom HTTP routes, custom `app/bootstrap.go`, hingga package non-Vitru seperti `internal/database/`) **tidak di-drop** — semuanya **dipindah dan diformat ulang via Go AST** (`package`, `import` path, *self-import collapse*, *split-package qualification*, dan selector simbol disesuaikan ke arsitektur target, termasuk komentar kode kamu).
   - File boilerplate bawaan yang belum pernah kamu ubah di-upgrade ke struktur arsitektur target.
3. Menulis file Markdown (`migration-preview.md`) berisi:
   - Ringkasan jumlah file **Migrated (Dipindah & Diformat Ulang)**, **Added**, **Removed**, **Regenerated**, dan **Preserved**
   - **ASCII tree lengkap Sebelum** dan **Sesudah**
   - Pemetaan eksplisit `asal -> tujuan` untuk setiap file kode kamu yang dimigrasikan
4. Saat `--apply`: menerapkan hasil migrasi dari staging ke project, menghapus boilerplate lama yang sudah usang, memperbarui `.vitru.json`, serta mempertahankan pilihan HTTP framework (`--http`), Swagger (`--swagger`), `go.mod`, `.git/`, `README.md`, dan `.env`.

### 9. `vitru swagger` — Generate OpenAPI 3.0 & Swagger UI

Vitru memiliki generator **OpenAPI 3.0.3 / Swagger** bawaan (zero external dependency, tanpa perlu install `swag` CLI terlebih dahulu) sekaligus menyertakan komentar godoc standar `swaggo` (`@Summary`, `@Tags`, `@Param`, `@Success`, `@Failure`, `@Router`) di setiap handler `Http.go`:

```bash
# Generate docs/swagger.json + docs/docs.go & pasang route /swagger
vitru swagger

# Alias:
vitru docs
vitru --swagger

# Atau langsung aktifkan sejak init:
vitru init --arch=mvc --http=fiber --swagger

# Khusus microservices (bisa 1 service tertentu atau semua service):
vitru swagger --module=order
```

Yang otomatis dilakukan `vitru swagger`:
- Membuat `docs/swagger.json` (atau `services/<mod>/docs/swagger.json` untuk `microservices`) berisi seluruh endpoint CRUD/health, query parameter (`page`, `limit`, `search`, `filters`), dan schema lengkap setiap domain & atribut bertipe.
- Membuat `docs/docs.go` yang meng-embed `swagger.json` lewat `//go:embed` dan menyediakan `docs.RegisterSwagger(router)` untuk `stdlib`, `fiber`, `gin`, maupun `echo`.
- Otomatis mendaftarkan 2 endpoint di server:
  - `GET /swagger` — Swagger UI interaktif di browser (`http://localhost:8080/swagger`)
  - `GET /swagger/doc.json` — file spesifikasi OpenAPI 3.0.3 mentah (`application/json`)
- Menyetel `"swagger": true` di `.vitru.json`, sehingga setiap kali kamu menambah module baru, menjalankan `vitru --update-crud`, atau `vitru migrate`, spesifikasi `swagger.json` ikut ter-update otomatis.

### 10. `vitru sync` — Sinkronisasi `.vitru.json` dari Kode Manual

Jika kamu membuat atau mengubah file domain, repository, atau presentation secara manual di editor, jalankan `vitru sync` (atau cukup jalankan `vitru start` / `vitru serve` karena sync otomatis dijalankan sebelum build):

```bash
vitru sync
```

Yang dilakukan `vitru sync`:
- Mem-parse folder layer sesuai `arch` menggunakan Go AST (`go/parser`) secara *read-only* (**tidak pernah mengubah file kode Go kamu**).
- Memperbarui daftar module, domain beserta field struct-nya, repository, dan presentation di `.vitru.json` agar `vitru status`, `vitru swagger`, dan **MCP** tetap sinkron.
- Menjaga `crud_checksums` tetap utuh agar proteksi `--update-crud` tidak rusak.
- Jika `"swagger": true`, otomatis me-refresh `docs/swagger.json` tanpa menyentuh `app/bootstrap.go`.

### 11. `vitru serve` / `vitru start` — Jalankan HTTP Server (Ala `php artisan serve`)

Kamu tidak perlu menghafal cara menjalankan server (`go mod tidy`, `ADDR=...`, `go run .` vs `go run ./services/<mod>/cmd/http`) baik saat memakai `stdlib`, `fiber`, `gin`, maupun `echo`. `vitru start` adalah alias dari `vitru serve`:

```bash
# Default (:8080)
vitru serve
vitru start

# Custom port & bind address
vitru start --port=3000
vitru serve --addr=127.0.0.1 --port=3000
vitru serve --addr=127.0.0.1:3000

# Untuk arsitektur microservices (otomatis pilih jika hanya ada 1 service):
vitru start --module=order --port=8081
```

Yang dilakukan `vitru serve` / `vitru start` secara otomatis:
- Menjalankan `vitru sync` terlebih dahulu sehingga perubahan kode manual langsung tercermin di `.vitru.json`, MCP, dan `docs/swagger.json` (jika Swagger aktif) sebelum build.
- Membaca `.vitru.json` untuk mendeteksi arsitektur, entrypoint (`main.go` atau `services/<mod>/cmd/http`), dan framework HTTP.
- Jika memakai `fiber` / `gin` / `echo` dan `go.sum` belum ada, otomatis menjalankan `go mod tidy` sekali terlebih dahulu.
- Meng-compile ke binary temporer lalu menjalankannya dengan `ADDR` sesuai `--addr`/`--port`, sehingga `Ctrl+C` mematikan server dengan bersih tanpa proses yatim (*orphan*).

### 12. `vitru mcp` — Integrasi MCP Server untuk AI Agent

Vitru menyediakan **Model Context Protocol (MCP) server** bawaan (JSON-RPC 2.0 lewat `stdio`, zero external dependency) sehingga AI coding agent (Antigravity, Claude Code, Cursor, Codex, Windsurf) bisa langsung memahami seluruh struktur project dalam hitungan milidetik dari `.vitru.json` **tanpa perlu melakukan scan seluruh direktori / membaca puluhan file**:

```bash
# Cetak snippet JSON siap tempel ke konfigurasi MCP client kamu:
vitru mcp --print-config

# Jalankan MCP stdio server (dipanggil otomatis oleh MCP client):
vitru mcp --dir=/path/to/your/project
```

Contoh konfigurasi `mcpServers`:

```json
{
  "mcpServers": {
    "vitru": {
      "command": "vitru",
      "args": ["mcp", "--dir", "/path/to/your/project"]
    }
  }
}
```

> Setiap MCP tool juga menerima parameter opsional `dir`, sehingga satu server global `vitru mcp` bisa melayani banyak project Vitru sekaligus.

**MCP Resources (read-only instan):**

| URI | Isi |
| --- | --- |
| `vitru://project` | Overview lengkap project (arsitektur, HTTP framework, module, domain, atribut, key files, routes) langsung dari `.vitru.json` |
| `vitru://swagger` | Spesifikasi OpenAPI 3.0.3 JSON (`docs/swagger.json` atau disintesis langsung dari `.vitru.json`) |

**MCP Tools yang Tersedia (12 tools):**

| Tool | Kategori | Fungsi |
| --- | --- | --- |
| `vitru_project_overview` | Read *(zero-scan)* | Ambil seluruh metadata arsitektur, module, domain, atribut, dan routes dari `.vitru.json` |
| `vitru_module_map` | Read *(zero-scan)* | Ambil peta path file eksak 1 module + status SHA-256 `crud_integrity` (`clean` / `modified_files`) |
| `vitru_list_routes` | Read *(zero-scan)* | Daftar seluruh endpoint HTTP + path file handler eksaknya |
| `vitru_sync` | Action | Sinkronisasi `.vitru.json` (+ refresh Swagger jika aktif) dari perubahan kode manual via Go AST |
| `vitru_init` | Action | Inisialisasi project baru (`arch`, `http`, `project`, `swagger`) |
| `vitru_create_module` | Action | Scaffold module kosong atau one-shot CRUD (`init: "crud"`) |
| `vitru_create_domain` | Action | Buat domain entity, errors, events, dan test |
| `vitru_create_repo` | Action | Buat repository (+ CRUD/CQRS jika `init: "crud"`) |
| `vitru_create_presentation` | Action | Buat presentation `http` / `cmd` |
| `vitru_update_crud` | Action | Sinkronisasi CRUD dari perubahan domain (tetap dilindungi SHA-256 tamper guard) |
| `vitru_generate_swagger` | Action | Generate/refresh OpenAPI 3.0 `docs/swagger.json` + embedded Swagger UI |
| `vitru_migrate` | Action | Preview (`apply: false`, tulis `.md` tree) atau eksekusi (`apply: true`) migrasi arsitektur |

### 13. `vitru status` — Inspeksi State Project

```bash
vitru status
```

Contoh output:

```text
Project   : example.com/myapp
Arch      : modular,cqrs,ddd (topology=modular, style=ddd, cqrs=true, ddd=true, event-driven=false)
HTTP      : fiber
Modules   :
  - product | domains=[Product] repos=[Product(crud)] presentations=[http,cmd]
```

---

## Daftar Lengkap Flag & Alias

| Flag | Alias | Fungsi |
| --- | --- | --- |
| `--arch=<list>` | - | Arsitektur tunggal atau kombinasi koma (mis. `mvc`, `modular,cqrs,ddd`) |
| `--http=<fw>` | `--framework` | Framework HTTP: `stdlib` (default), `fiber`, `gin`, `echo` |
| `--project=<mod>` | - | Nama Go module di `go.mod` (default: baca `go.mod` atau nama folder) |
| `--module=<name>` | `--mod` | Nama module / service / plugin / fitur |
| `--create-domain=<Name>` | - | Generate domain entity, errors, events, dan domain test |
| `--create-repo=<Name>` | - | Generate repository interface & implementasi (+ CRUD/CQRS jika `--init=crud`) |
| `--create-presentation=<list>` | `--presentation` | Generate `http`, `cmd` (alias `cli`), atau `http,cmd` |
| `--create-event=<Name>` | - | Generate custom domain event |
| `--create-usecase=<Name>` | `--create-application` | Generate custom CQRS command/query atau UseCase |
| `--domain=<Name>` | - | Nama domain target untuk repo, presentation, event, atau one-shot module |
| `--attribute=<list>` | `--attributes`, `--attr`, bare `attribute=...` | Daftar atribut domain (`nama:string,ukuran:int`) |
| `--init=crud` | - | Mengaktifkan scaffold CRUD lengkap pada `--module` atau `--create-repo` |
| `--update-crud` | subcommand `update-crud` | Sinkronisasi ulang CRUD setelah domain diubah (ditolak jika file CRUD sudah diubah manual) |
| `--swagger` | subcommand `swagger`, `docs` | Generate OpenAPI 3.0 `docs/swagger.json` + Swagger UI (`GET /swagger`, `/swagger/doc.json`) |
| `--print-config` | - | Cetak konfigurasi JSON `mcpServers` siap tempel untuk `vitru mcp` |
| `--type=command\|query` | - | Tipe custom usecase pada mode CQRS (default: `command`) |
| `--preview` | - | Mode preview migrasi (tulis file `.md` tanpa ubah file project) |
| `--apply` | - | Eksekusi migrasi arsitektur setelah meninjau preview |
| `--out=<file.md>` | `--output` | Lokasi file Markdown preview migrasi (default: `migration-preview.md`) |
| `--port=<num>` | `-p` | Port HTTP server untuk `vitru serve` (default: `8080`) |
| `--addr=<host>` | `--host` | Alamat bind/host untuk `vitru serve` (mis. `127.0.0.1` atau `127.0.0.1:3000`) |
| `--dir=<path>` | - | Direktori target project (default: `.`) |
| `--force` | `-f` | Izinkan menimpa file yang sudah ada (default: tolak demi keamanan data) |
| `--help` | `-h`, `help` | Tampilkan bantuan penggunaan |
| `--status` | `status` | Tampilkan konfigurasi & daftar module project |

---

## Cara Menjalankan Project Hasil Generate

### Menjalankan HTTP Server

Cara paling praktis (berlaku untuk `stdlib`, `fiber`, `gin`, `echo`, maupun `microservices`):

```bash
vitru serve
vitru serve --addr=127.0.0.1 --port=3000
vitru serve --module=product --port=8081   # khusus microservices
```

Atau secara manual dengan Go CLI:

```bash
# Jika memilih fiber / gin / echo, unduh dependensi dulu sekali:
go mod tidy

# 1. Flat / Modular / Microkernel (default :8080):
go run .
ADDR=:3000 go run .

# 2. Microservices (jalankan per service):
go run ./services/product/cmd/http
ADDR=:8081 go run ./services/product/cmd/http
```

### Daftar Endpoint REST API & Query Filter

Untuk domain `Account` (route singular: `account`, plural: `accounts`):

| Method | Path | Fungsi |
| --- | --- | --- |
| `POST` | `/account` | Membuat data baru (JSON atau form-urlencoded) → `{"uuid": "..."}` |
| `GET` | `/account/{uuid}` | Ambil 1 data berdasarkan UUID (`404` jika tidak ditemukan) |
| `GET` | `/accounts` | List data dengan pagination, search & filter (`?page=1&limit=10&search=budi&filters=nama:like:budi;aktif:eq:true`) |
| `PUT` | `/account/{uuid}` | Update data berdasarkan UUID → `{"uuid": "..."}` |
| `DELETE` | `/account/{uuid}` | Hapus data berdasarkan UUID → `{"uuid": "..."}` |

Format parameter `filters`: `field:operator:value` dipisahkan `;` (operator didukung: `eq`, `neq`, `like`).

Mapping error domain ke HTTP status (`common/presentation/HttpHelper.go`):
- `Validation` / `Problem` / `ErrorFailure` → `400 Bad Request`
- `NotFound` → `404 Not Found`
- `Conflict` → `409 Conflict`
- Error tak terduga lain → `500 Internal Server Error`

Contoh cepat dengan `curl`:

```bash
curl -X POST http://localhost:8080/account \
  -H "Content-Type: application/json" \
  -d '{"nama":"Budi","email":"budi@mail.com"}'

curl "http://localhost:8080/accounts?page=1&limit=10&search=budi"
curl http://localhost:8080/account/<uuid>
```

### Menjalankan Presentation CLI (`cmd`)

```bash
# Flat / Modular / Microkernel:
go run ./cmd/account create --nama="Budi" --email="budi@mail.com"
go run ./cmd/account list --page=1 --limit=10 --search="budi"
go run ./cmd/account get --uuid="<uuid>"
go run ./cmd/account update --uuid="<uuid>" --nama="Budi Baru" --email="budi@mail.com"
go run ./cmd/account delete --uuid="<uuid>"

# Microservices:
go run ./services/account/cmd/cli list
```

### Menjalankan Test

```bash
go test -v ./...
```

Setiap module CRUD otomatis memiliki 3 lapis test yang langsung jalan:
1. **Domain test** (`domaintest` / `modelstest` / `entitytest`) — menguji `New`, `Update`, validasi nil, dan raised domain events.
2. **Application/Service test** (`applicationtest` / `servicetest` / `usecasetest` / `blltest` / `slicetest`) — menguji alur penuh Create → Get → Update → GetAll → Delete (+ verifikasi 3 event terkirim jika `event-driven`).
3. **HTTP test** (`Http_test.go`) — menguji langsung seluruh route `POST`, `GET`, `PUT`, `GET list`, `DELETE`, dan `404` menggunakan test runner framework terkait (`httptest` / `fiber.App.Test`).

---

## Struktur File `.vitru.json`

File `.vitru.json` di root project menjadi *single source of truth* untuk semua perintah `vitru` berikutnya (termasuk `vitru migrate`):

```json
{
  "project": "example.com/myapp",
  "arch": [
    "modular",
    "cqrs",
    "ddd"
  ],
  "http": "fiber",
  "swagger": true,
  "modules": [
    {
      "name": "product",
      "domains": [
        {
          "name": "Product",
          "attributes": [
            { "name": "Nama", "type": "string" },
            { "name": "Ukuran", "type": "int" }
          ]
        }
      ],
      "repos": [
        {
          "name": "Product",
          "domain": "Product",
          "init": "crud"
        }
      ],
      "presentations": ["http", "cmd"],
      "crud_checksums": {
        "modules/product/infrastructure/ProductRepository.go": "<sha256>",
        "modules/product/presentation/Http.go": "<sha256>"
      }
    }
  ]
}
```

---

## Contoh Struktur Output per Arsitektur

Contoh di bawah menggunakan domain `Product` (`attribute=nama:string,harga:int`), `--init=crud`, dan `--create-presentation=http,cmd`.

### `modular,cqrs,ddd` *(Modular Monolith + CQRS + DDD)*

```text
.
├── .vitru.json
├── go.mod
├── main.go
├── app/bootstrap.go
├── cmd/product/main.go
├── common/
│   ├── domain/        (Entity, Error, IDomainEvent, Paged, Result, SearchFilter, UUID)
│   ├── mediator/      (Mediator)
│   └── presentation/  (HttpHelper)
└── modules/
    └── product/
        ├── application/
        │   ├── CreateProduct/  (Command, CommandHandler, CommandValidation)
        │   ├── UpdateProduct/  (Command, CommandHandler, CommandValidation)
        │   ├── DeleteProduct/  (Command, CommandHandler, CommandValidation)
        │   ├── GetProduct/     (GetProductByUuidQuery, GetProductByUuidQueryHandler)
        │   └── GetAllProducts/ (GetAllProductsQuery, GetAllProductsQueryHandler)
        ├── applicationtest/ProductApplication_test.go
        ├── domain/        (Product, ProductErrors, IProductRepository)
        ├── domaintest/Product_test.go
        ├── event/         (ProductCreatedEvent, ProductUpdatedEvent)
        ├── infrastructure/(ProductRepository, ProductMediator)
        └── presentation/  (Http, Http_test, Cmd)
```

### `hexagonal` *(alias: `haxagonal`)*

```text
.
├── .vitru.json
├── go.mod
├── main.go
├── app/bootstrap.go
├── cmd/app/main.go
├── common/
│   ├── domain/
│   └── presentation/
└── internal/
    ├── core/
    │   ├── domain/      (Product, ProductErrors)
    │   ├── domaintest/  (Product_test)
    │   ├── ports/       (IProductRepository)
    │   ├── services/    (ProductService)
    │   └── servicetest/ (ProductService_test)
    └── adapters/
        ├── primary/
        │   ├── http/    (Http, Http_test)
        │   └── cmd/     (Cmd)
        └── secondary/
            └── repository/ (ProductRepository)
```

### `onion,cqrs` *(alias: `union,cqrs`)*

```text
.
├── .vitru.json
├── go.mod
├── main.go
├── app/bootstrap.go
├── cmd/app/main.go
├── common/
│   ├── domain/
│   ├── mediator/
│   └── presentation/
└── internal/
    ├── core/
    │   ├── domain/      (IProductRepository, Product, ProductErrors)
    │   └── domaintest/  (Product_test)
    ├── application/
    │   ├── CreateProduct/  (Command, CommandHandler, CommandValidation)
    │   ├── UpdateProduct/  (Command, CommandHandler, CommandValidation)
    │   ├── DeleteProduct/  (Command, CommandHandler, CommandValidation)
    │   ├── GetProduct/     (GetProductByUuidQuery, GetProductByUuidQueryHandler)
    │   └── GetAllProducts/ (GetAllProductsQuery, GetAllProductsQueryHandler)
    ├── applicationtest/ (ProductApplication_test)
    ├── infrastructure/persistence/ (ProductRepository, ProductMediator)
    └── presentation/
        ├── http/        (Http, Http_test)
        └── cmd/         (Cmd)
```

### `clean` *(alias: `clean-architecture`)*

```text
.
├── .vitru.json
├── go.mod
├── main.go
├── app/bootstrap.go
├── cmd/app/main.go
├── common/
│   ├── domain/
│   └── presentation/
└── internal/
    ├── entity/          (Product, ProductErrors)
    ├── entitytest/      (Product_test)
    ├── usecase/         (IProductRepository, ProductService)
    ├── usecasetest/     (ProductService_test)
    ├── repository/      (ProductRepository)
    └── delivery/
        ├── http/        (Http, Http_test)
        └── cmd/         (Cmd)
```

### `microservices,cqrs,ddd` *(dengan `--module=product`)*

```text
.
├── .vitru.json
├── go.mod
├── pkg/
│   └── common/
│       ├── domain/
│       ├── mediator/
│       └── presentation/
└── services/
    └── product/
        ├── cmd/
        │   ├── http/main.go
        │   └── cli/main.go
        └── internal/
            ├── domain/          (IProductRepository, Product, ProductErrors)
            ├── domaintest/      (Product_test)
            ├── event/           (ProductCreatedEvent, ProductUpdatedEvent)
            ├── application/     (Create/Update/Delete/Get/GetAll CQRS folders)
            ├── applicationtest/ (ProductApplication_test)
            ├── infrastructure/  (ProductRepository, ProductMediator)
            └── presentation/    (Http, Http_test, Cmd)
```

### `modular,hexagonal,cqrs` *(dengan `--module=product`)*

```text
.
├── .vitru.json
├── go.mod
├── main.go
├── app/bootstrap.go
├── cmd/product/main.go
├── common/
│   ├── domain/
│   ├── mediator/
│   └── presentation/
└── modules/
    └── product/
        ├── core/
        │   ├── domain/      (Product, ProductErrors)
        │   ├── domaintest/  (Product_test)
        │   ├── ports/       (IProductRepository)
        │   ├── application/ (Create/Update/Delete/Get/GetAll CQRS folders)
        │   └── servicetest/ (ProductApplication_test)
        └── adapters/
            ├── primary/     (http/, cmd/)
            └── secondary/repository/ (ProductRepository, ProductMediator)
```

### `vertical` *(alias: `vertical-slice`, `vsa`)*

```text
.
├── .vitru.json
├── go.mod
├── main.go
├── app/bootstrap.go
├── cmd/app/main.go
├── common/
│   ├── domain/
│   └── presentation/
└── features/
    ├── model/      (IProductRepository, Product, ProductErrors)
    ├── modeltest/  (Product_test)
    ├── slices/     (ProductService — atau folder per-slice jika ditambah ,cqrs)
    ├── slicetest/  (ProductService_test)
    ├── store/      (ProductRepository)
    ├── http/       (Http, Http_test)
    └── cmd/        (Cmd)
```

### `n-tier` *(alias: `ntier`, `layered`)*

```text
.
├── .vitru.json
├── go.mod
├── main.go
├── app/bootstrap.go
├── cmd/app/main.go
├── common/
│   ├── domain/
│   └── presentation/
└── internal/
    ├── models/       (Product, ProductErrors)
    ├── modelstest/   (Product_test)
    ├── bll/          (IProductRepository, ProductService)
    ├── blltest/      (ProductService_test)
    ├── dal/          (ProductRepository)
    └── presentation/
        ├── http/     (Http, Http_test)
        └── cmd/      (Cmd)
```

### `mvc`

```text
.
├── .vitru.json
├── go.mod
├── main.go
├── app/bootstrap.go
├── cmd/app/main.go
├── common/
│   ├── domain/
│   └── presentation/
└── internal/
    ├── models/       (Product, ProductErrors)
    ├── modelstest/   (Product_test)
    ├── services/     (IProductRepository, ProductService)
    ├── servicetest/  (ProductService_test)
    ├── repositories/ (ProductRepository)
    └── controllers/
        ├── http/     (Http, Http_test)
        └── cmd/      (Cmd)
```

### `event-driven` *(alias: `eda`)*

```text
.
├── .vitru.json
├── go.mod
├── main.go
├── app/bootstrap.go
├── cmd/app/main.go
├── common/
│   ├── domain/
│   ├── eventbus/   (EventBus: Publish / Subscribe)
│   └── presentation/
└── internal/
    ├── domain/          (IProductRepository, Product, ProductErrors)
    ├── domaintest/      (Product_test)
    ├── event/           (ProductCreatedEvent, ProductUpdatedEvent, ProductDeletedEvent, ProductSubscriber)
    ├── application/     (ProductService — auto-publish ke eventbus)
    ├── applicationtest/ (ProductService_test — memverifikasi 3 event terkirim)
    ├── infrastructure/  (ProductRepository)
    └── presentation/    (Http, Http_test, Cmd)
```

### `microkernel` *(alias: `plugin`, dengan `--module=product`)*

```text
.
├── .vitru.json
├── go.mod
├── main.go
├── app/bootstrap.go     (boot kernel.New() + k.Use(product.NewPlugin()))
├── cmd/product/main.go
├── common/
│   ├── domain/
│   └── presentation/
├── kernel/
│   └── Kernel.go        (Plugin interface + Kernel registry/boot)
└── plugins/
    └── product/
        ├── Plugin.go    (implementasi kernel.Plugin)
        ├── domain/          (IProductRepository, Product, ProductErrors)
        ├── domaintest/      (Product_test)
        ├── application/     (ProductService)
        ├── applicationtest/ (ProductService_test)
        ├── infrastructure/  (ProductRepository)
        └── presentation/    (Http, Http_test, Cmd)
```

---

## Catatan Produksi & Kustomisasi

- **Database / Persistence:** Implementasi repository bawaan menggunakan *thread-safe in-memory store* agar project langsung bisa compile dan lulus test tanpa setup database. Karena seluruh layer bergantung pada kontrak `I<Domain>Repository`, kamu cukup mengganti implementasi di `<Domain>Repository.go` dengan GORM, `sqlx`, `pgx`, atau `database/sql` tanpa mengubah domain maupun usecase/controller.
- **Message Broker (`event-driven`):** `common/eventbus` berjalan *in-process* secara default. Untuk kebutuhan distributed messaging, ganti fungsi `Publish`/`Subscribe` di `common/eventbus/EventBus.go` dengan adapter Kafka, NATS, atau RabbitMQ.
- **Keamanan File & Migrasi:** Secara default Vitru menolak menimpa file yang sudah ada (kecuali memakai `--force` atau file auto-generated `app/bootstrap.go` / `Plugin.go`). Sebelum menjalankan `vitru migrate --arch=... --apply` pada project yang sudah dimodifikasi manual, selalu commit perubahan ke Git dan tinjau `migration-preview.md` terlebih dahulu.

---

## Credits & Inspirasi

Vitru dibangun dengan mengambil inspirasi dari beberapa project dan referensi berikut:

- **Riset & Sintesis Pola Arsitektur Go (Modular Monolith, CQRS, DDD)** — Struktur arsitektur `modular,cqrs,ddd` (pemisahan `domain/`, `event/`, `application/<Action>/` berisi `Command`/`Query` + `Handler` + `Validation`, `infrastructure/` berisi `Repository` + `Mediator`, `presentation/`, `domaintest/`, `applicationtest/`, serta *shared kernel* `common/domain`: `Entity`, `Result`/`ResultValue`, `Error`, `Paged`, `SearchFilter`, `IDomainEvent`) dirumuskan dari hasil riset penerapan *Clean / DDD / CQRS Modular Monolith* di ekosistem Go
- **[Laravel / Artisan](https://github.com/laravel/laravel)** *(Taylor Otwell)* — Inspirasi utama untuk *developer experience* CLI: scaffolding satu perintah (`--init=crud`), `vitru serve --port=... --addr=...` ala `php artisan serve`, serta filosofi penamaan produk (*Cair Paravel → Laravel*, *Vitruvius → Vitru*).
- **[mehdihadeli/go-mediatr](https://github.com/mehdihadeli/go-mediatr)** — Inspirasi pola generic `RegisterRequestHandler[TReq, TRes]` dan `Send[TReq, TRes]` pada `common/mediator` zero-dependency bawaan Vitru.
- **Ekosistem HTTP Framework Go yang Didukung:**
  - [Go Standard Library `net/http`](https://pkg.go.dev/net/http) (default, zero dependency)
  - [gofiber/fiber](https://github.com/gofiber/fiber)
  - [gin-gonic/gin](https://github.com/gin-gonic/gin)
  - [labstack/echo](https://github.com/labstack/echo)
- **Marcus Vitruvius Pollio (*De Architectura*)** — Inspirasi nama **Vitru** dan tiga pilar perancangan (*Firmitas*, *Utilitas*, *Venustas*) yang dicerminkan melalui tiga dimensi komposisi arsitektur (**Topology**, **Layer Style**, **Modifier**).
