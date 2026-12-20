# Alur login lintas-tenant: email yang sama, akun yang berbeda

## Jawaban singkat

Email **tidak** menentukan tenant. Kunci identitas akun saat login adalah
pasangan **(slug tenant dari konteks masuk, identifier)**:

- `guru@sample.com` bisa ada di **dua tenant sekaligus** sebagai dua akun
  yang berbeda — `user_id` dan `org_id`-nya berbeda, password-nya bisa berbeda,
  tokennya berbeda.
- Yang memilih tenant adalah **slug dari host tempat proses login dimulai**
  (`yadika.localhost` → `yadika`), yang dibawa sebagai parameter `tenant`
  pada authorize URL, tersimpan di balik `login_challenge`, dan dibaca
  halaman login dari login request Hydra.
- Backend lalu memakai slug itu untuk memilih database lewat katalog
  `tenants`, dan pencarian user di dalam database tersebut dibatasi ke
  organisasi tenant itu (`o.subdomain = :sd` pada `_find_user_row`,
  `backend/app/domains/tenant/services/auth.py`).
- Setelah token terbit, email tidak dipakai lagi untuk routing: backend
  memilih database dari klaim `org_id` pada token (introspeksi Hydra),
  dicocokkan ke katalog, dan diikat RLS per-request.

Jadi pertanyaan “`guru@sample.com` itu user tenant mana?” tidak bisa
dijawab dari emailnya saja — harus tahu dari konteks masuknya (host/slug),
atau dari `org_id` di tokennya. Di UI ia terlihat sebagai judul halaman
login (“Masuk ke Yayasan …”).

## Diagram

```mermaid
flowchart TD
    subgraph KONTEKS["Konteks masuk — menentukan tenant"]
        E1["App guru di yadika.localhost:4323<br/>slug = yadika"]
        E2["App guru di demo.localhost:4323<br/>slug = demo"]
    end

    HYDRA["Hydra authorize<br/>parameter tenant = slug dari app asal<br/>tersimpan di request_url balik login_challenge<br/>Hydra tidak memaknainya — tenant-agnostik"]

    LOGIN["login.localhost — halaman login sentral<br/>tenant dibaca dari login request Hydra<br/>judul tampil: Masuk ke Yayasan …"]

    subgraph BE["Backend EduLink — menentukan database"]
        AUTH["authLogin subdomain = slug + identifier guru@sample.com"]
        CAT["Katalog tenants (edulink_platform)<br/>get_by_subdomain(slug) → db_name"]
        DEC{"db_name hasil katalog?"}
    end

    DBA["Database Yadika<br/>users: guru@sample.com<br/>org_id = A · user_id = U1"]
    DBB["Database Demo<br/>users: guru@sample.com<br/>org_id = B · user_id = U2"]

    TOK1["Token 1<br/>tenant=yadika · org_id=A · sub=U1"]
    TOK2["Token 2<br/>tenant=demo · org_id=B · sub=U2"]

    REQ["Request GraphQL berikutnya<br/>introspeksi token → org_id<br/>katalog get_by_id(org_id) → db_name sama + RLS org"]

    WRONG["Slug tidak cocok dengan pemilik email di DB tujuan:<br/>user tidak ditemukan pada scope tenant itu<br/>→ BAD_CREDENTIALS"]

    E1 -->|"tenant=yadika"| HYDRA
    E2 -->|"tenant=demo"| HYDRA
    HYDRA -->|"login_challenge"| LOGIN
    LOGIN --> AUTH
    AUTH --> CAT --> DEC
    DEC -->|"yadika"| DBA --> TOK1 --> REQ
    DEC -->|"demo"| DBB --> TOK2 --> REQ
    AUTH -.->|"email ada di tenant lain<br/>tidak berpengaruh"| WRONG
```

## Contoh konkret: satu email, dua tenant

| Dimensi | `guru@sample.com` di Yadika | `guru@sample.com` di Demo |
|---|---|---|
| Email / identifier login | sama: `guru@sample.com` | sama: `guru@sample.com` |
| Konteks masuk (slug) | `yadika` (dari `yadika.localhost`) | `demo` (dari `demo.localhost`) |
| Baris katalog | `subdomain=yadika` | `subdomain=demo` |
| `db_name` saat ini (pooled) | `edulink_tenant` | `edulink_tenant` |
| `db_name` dedicated nanti | `edulink_org_yadika_…` | `edulink_org_demo_…` |
| `organization_id` | A | B (berbeda) |
| `user_id` | U1 | U2 (berbeda) |
| Password | diverifikasi di DB/scope Yadika | diverifikasi di DB/scope Demo |
| Token | `tenant=yadika, org_id=A, sub=U1` | `tenant=demo, org_id=B, sub=U2` |

Catatan pooled: dua akun di atas bisa tinggal di **database fisik yang sama**
(`edulink_tenant`) tetapi tetap dua akun berbeda karena baris `users`-nya
terikat `organization_id` yang berbeda dan pencarian login dibatasi
`o.subdomain = :sd`. Saat dedicated, keduanya pindah ke database fisik yang
berbeda dan alurnya tidak berubah — katalog yang mengarahkan.

## Kenapa Hydra tidak ikut menentukan apa pun

Hydra hanya menyimpan request authorize (termasuk parameter `tenant` sebagai
data buram di `request_url`), meneruskan challenge ke halaman login, dan
menuliskan klaim `tenant`/`org_id`/`sub` yang dititipkan login app kita ke
token. Pemilihan database terjadi dua kali, keduanya di backend EduLink:
saat verifikasi kredensial (slug → katalog → `db_name`) dan pada setiap
request terotentikasi (`org_id` → katalog → `db_name` + RLS).
