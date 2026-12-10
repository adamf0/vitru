# Vitru

**Composable architecture for Go, built on proportion.**

Diadaptasi dari **Marcus Vitruvius Pollio** (*De Architectura*: *Firmitas, Utilitas, Venustas*), Vitru adalah CLI scaffolding Go bergaya Laravel Artisan tanpa external dependencies yang memungkinkan kamu memilih arsitektur **tunggal (single)** maupun **kombinasi (multiple)** serta memigrasinya secara aman dengan preview tree `.md`.

## Instalasi Global

Pastikan `$(go env GOPATH)/bin` ada di `PATH`:

```bash
go install github.com/adamf0/vitru@latest
```

Atau dari source lokal:

```bash
git clone https://github.com/adamf0/vitru.git
cd vitru
go install .
```

Verifikasi instalasi:

```bash
vitru --help
```

## Arsitektur yang Didukung (`--arch=...`)

`--arch` mendukung **1 arsitektur saja (single)** maupun **kombinasi dengan koma (multiple)**:

| Dimensi | Pilihan | Alias | Deskripsi |
| --- | --- | --- | --- |
| **Topology** *(maks 1, opsional)* | `modular` | - | Modular Monolith (`modules/<mod>/...` + `common/`) |
| | `microservices` | `microservice` | Service terpisah (`services/<mod>/...` + `pkg/common/`) |
| | `microkernel` | `plugin`, `micro-kernel`, `micro_kernel` | Core `kernel/` + `plugins/<mod>/Plugin.go` + `common/` |
| | *(default: flat)* | - | Single app (`internal/...`, atau `features/...` untuk `vertical`) |
| **Layer Style** *(maks 1, opsional)* | `ddd` | - | `domain/`, `event/`, `application/`, `infrastructure/`, `presentation/` |
| | `hexagonal` | `haxagonal` | `core/domain/`, `core/ports/`, `core/services/`, `adapters/primary/`, `adapters/secondary/` |
| | `onion` | `union` | `core/domain/`, `application/`, `infrastructure/persistence/`, `presentation/` |
| | `clean` | `clean-architecture`, `clean_architecture` | `entity/`, `usecase/`, `repository/`, `delivery/` |
| | `vertical` | `vertical-slice`, `vertical_slice`, `vsa` | Vertical Slice (`features/...`: `model/`, `slices/`, `store/`, `http/`, `cmd/`) |
| | `n-tier` | `ntier`, `n_tier`, `layered` | Layered 3-Tier (`models/`, `bll/`, `dal/`, `presentation/`) |
| | `mvc` | - | Model-Service-Repo-Controller (`models/`, `services/`, `repositories/`, `controllers/`) |
| **Modifier** *(boleh 0 atau lebih)* | `cqrs` | - | Split Command/Query + Handler + Validation + `common/mediator` |
| | `ddd` | - | `common.Entity`, Domain Events (`Raise`), `ResultValue`, Domain Errors |
| | `event-driven` | `eventdriven`, `event_driven`, `eda` | `common/eventbus` Pub/Sub + Created/Updated/Deleted Events + Subscriber + auto-publish CRUD |

### Contoh Single Architecture (Tidak Multiple)

```bash
vitru init --arch=microservices
vitru init --arch=cqrs
vitru init --arch=ddd
vitru init --arch=union          # atau --arch=onion
vitru init --arch=hexagonal      # atau --arch=haxagonal
vitru init --arch=clean
vitru init --arch=modular
vitru init --arch=vertical
vitru init --arch=n-tier
vitru init --arch=mvc
vitru init --arch=event-driven
vitru init --arch=microkernel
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

*(Shorthand `vitru --arch=...` tanpa kata `init` juga tetap didukung.)*

> **Catatan aturan kombinasi:**
> - Hanya boleh memilih 1 Topology (`modular` / `microservices` / `microkernel`).
> - Hanya boleh memilih 1 Layer Style (`hexagonal` / `onion` / `clean` / `vertical` / `n-tier` / `mvc`, atau default `ddd`).
> - Modifier (`cqrs`, `ddd`, `event-driven`) bebas digabung dengan Topology & Layer Style mana pun, maupun dipakai sendirian.
> - Topology multi-unit (`modular`, `microservices`, `microkernel`) mewajibkan flag `--module=<nama>`. Topology flat membuat `--module` opsional (jika dipakai, memisahkan fitur per subfolder).

## Alur Pemakaian

### 1. Inisialisasi Project & Simpan Arsitektur (`.vitru.json`)

```bash
mkdir myapp && cd myapp
vitru init --arch=modular,cqrs,ddd --project=UnpakSiamida
```

Perintah `init` menyimpan arsitektur pilihan ke `.vitru.json` dan membuat file dasar (`go.mod`, `common/`, `app/bootstrap.go`, `main.go`).

### 2. Membuat Module (`--module=...`)

Setelah `init`, kamu bisa membuat **kerangka folder kosong** atau langsung **full CRUD module** dalam 1 perintah:

```bash
# Kerangka folder kosong sesuai arsitektur di .vitru.json
vitru --module=jenisfile

# Langsung generate full CRUD (domain + repo + service/CQRS + http & cmd + test) dalam 1 perintah
vitru --module=account --init=crud
vitru --module=account --init=crud attribute=nama:string,email:string
```

> **Konsistensi arsitektur:** Satu project hanya menggunakan satu arsitektur di `.vitru.json`. Jika kamu mencoba menjalankan `--module=jenisfile --arch=modular` pada project yang di-init dengan `mvc`, `vitru` akan menolak dan menyarankan perintah migrasi arsitektur keseluruhan (`vitru migrate`).

### 3. Membuat Domain

Mendukung tipe atribut: `string` (default), `int`, `int64`, `uint`, `float64`, `bool`, `time` (`time.Time`).

```bash
vitru --module=jenisfile --create-domain JenisFile attribute=nama:string,ukuran:int
```

### 4. Membuat Repository (+ CRUD / CQRS / Event Publishing)

```bash
vitru --module=jenisfile --create-repo=JenisFile --domain=JenisFile --init=crud
```

Tanpa `--init=crud`, hanya membuat skeleton interface + struct repository.

### 5. Membuat Presentation (`http`, `cmd`, atau `http,cmd`)

```bash
vitru --module=jenisfile --create-presentation=http,cmd
```

Otomatis:
- `http`: membuat `Http.go` + `Http_test.go` dan mendaftarkannya ke `app/bootstrap.go` (atau `services/<mod>/cmd/http/main.go` untuk microservices, atau `plugins/<mod>/Plugin.go` untuk microkernel).
- `cmd`: membuat `Cmd.go` + entrypoint `cmd/<module>/main.go` (atau `services/<mod>/cmd/cli/main.go`).

### 6. Membuat Custom Event / Usecase & Cek Status

```bash
vitru --module=jenisfile --create-event=JenisFileArchived
vitru --module=jenisfile --create-usecase=ApproveJenisFile --type=command
vitru status
```

### 7. Migrasi Arsitektur Project Keseluruhan (`migrate`)

Jika ingin mengubah arsitektur seluruh project (misalnya dari `mvc` ke `modular` atau `modular,cqrs,ddd`):

```bash
# 1. Buat preview dulu (AMAN: tidak mengubah file project, menghasilkan file .md berisi tree sebelum & sesudah)
vitru migrate --arch=modular --preview
# atau custom nama file preview:
vitru migrate --arch=modular --preview --out=docs/migrasi.md

# 2. Setelah meninjau tree sebelum & sesudah di migration-preview.md, jalankan migrasi:
vitru migrate --arch=modular --apply
```

File `migration-preview.md` menampilkan:
- Ringkasan jumlah file **Added**, **Removed**, **Regenerated**, dan **Preserved**
- Output **tree project Sebelum** dan **Sesudah** secara lengkap
- Daftar detail tiap file yang berubah (file kustom seperti `go.mod`, `README.md`, `.env`, `.git/` tetap dipertahankan)

### 8. Menjalankan Project Hasil Generate

```bash
go test -v ./...
go run .                                          # Jalankan HTTP server (:8080)
go run ./cmd/jenisfile create --nama="PDF" --ukuran=10
```

---

## Contoh Output Struktur per Arsitektur

Contoh di bawah menggunakan domain `Product` (`attribute=nama:string,harga:int`), `--init=crud`, dan `--create-presentation=http,cmd` (kecuali `modular,cqrs,ddd` memakai contoh `jenisfile`/`JenisFile`).

### `modular,cqrs,ddd` *(mengikuti struktur `UnpakSiamidaV2/modules/jenisfile`)*

```text
.
├── .vitru.json
├── go.mod
├── main.go
├── app/bootstrap.go
├── cmd/jenisfile/main.go
├── common/
│   ├── domain/        (Entity, Error, IDomainEvent, Paged, Result, SearchFilter, UUID)
│   ├── mediator/      (Mediator)
│   └── presentation/  (HttpHelper)
└── modules/
    └── jenisfile/
        ├── application/
        │   ├── CreateJenisFile/  (Command, CommandHandler, CommandValidation)
        │   ├── UpdateJenisFile/  (Command, CommandHandler, CommandValidation)
        │   ├── DeleteJenisFile/  (Command, CommandHandler, CommandValidation)
        │   ├── GetJenisFile/     (GetJenisFileByUuidQuery, GetJenisFileByUuidQueryHandler)
        │   └── GetAllJenisFiles/ (GetAllJenisFilesQuery, GetAllJenisFilesQueryHandler)
        ├── applicationtest/JenisFileApplication_test.go
        ├── domain/        (JenisFile, JenisFileErrors, IJenisFileRepository)
        ├── domaintest/JenisFile_test.go
        ├── event/         (JenisFileCreatedEvent, JenisFileUpdatedEvent)
        ├── infrastructure/(JenisFileRepository, JenisFileMediator)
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

> Tambahkan `--module=<fitur>` untuk memisah fitur ke `features/<fitur>/...`, atau gabung `--arch=vertical,cqrs` untuk folder per-slice (`CreateProduct/`, `UpdateProduct/`, dst.).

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
