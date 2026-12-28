# NOC Connectivity Monitor — Docker

**v0.11.0-docker.1 | Linux amd64**

## v0.11.0 — Multi-group dan sound default enable

- Satu monitor dapat memilih 1–100 group. Parent group mencakup child langsung; hanya dua tingkat.
- Group dipilih lewat checkbox pada **Configuration → Monitors → Add/Edit**.
- Pada **Configuration → Groups → Add group**, pilih parent (opsional). Group existing dapat di-rename; parent assignment tidak dapat dipindah guna menjaga hierarki. Buat group baru dan pindahkan monitor bila perlu.
- Nama child boleh sama di parent berbeda; path lengkap tampil pada dashboard dan histori. Path maksimal 100 karakter, pemisah ` / ` dicadangkan.
- Parent/child count dan dashboard menghitung setiap monitor satu kali. Group yang masih dipakai (termasuk monitor archive) atau memiliki child tidak dapat dihapus.
- SQLite v7 → v8: membership lama dimigrasikan otomatis, ID, sound, account, config, dan riwayat native tetap utuh. Histori sebelum upgrade menampilkan group tunggal lama; kejadian baru mencatat seluruh membership saat event dibuat.
- Sound alert default ON, khusus DOWN dan belum di-ACK. Pilihan Disable/Enable disimpan pada browser; Mute tetap sementara. Jika browser menolak autoplay, klik dashboard saat ada alert yang menunggu untuk memberi izin; kontrol Test tersedia. Jika kebijakan browser tetap memblokir, izinkan audio pada pengaturan situs. Jangan mengandalkan sound sebagai satu-satunya mekanisme alert.
- Browser mendukung Web Locks: satu tab aktif untuk alert; jika tab tersebut ditutup, tab lain dapat memperoleh lock pada pemeriksaan berikutnya.
- Sebelum upgrade: stop service/container, backup lengkap konfigurasi dan database (termasuk sidecar jika ada), verifikasi backup. Schema v8 tidak kompatibel dengan binary v0.10.3; rollback memerlukan binary lama **dan** backup database pra-upgrade. Jangan downgrade database in-place.

## Docker upgrade — mempertahankan port, data dan konfigurasi

Dari folder Compose yang sedang digunakan (contoh `/opt/ncm-docker`), gunakan installer Docker baru yang telah diekstrak di tempat lain. Tidak perlu menjalankan prepare.sh kembali untuk instalasi existing.

```bash
cd /opt/ncm-docker
NEW=/path/ke/NCM_Docker_amd64
(cd "$NEW" && sha256sum -c SHA256SUMS.txt)
sudo docker compose stop ncm
sudo tar -czf "../ncm-backup-before-v011-$(date +%F-%H%M%S).tar.gz" config data .env compose.yaml
sudo cp "$NEW/ncm" "$NEW/SHA256SUMS.txt" .
sudo sed -i 's/ncm:0\.10\.3-docker\.1/ncm:0.11.0-docker.1/g' compose.yaml
sudo docker compose config
sudo docker compose build ncm
sudo docker compose up -d ncm
sudo docker compose ps
```

Jika `.env` tidak ada, keluarkan nama itu dari argumen tar. Jangan lanjut bila backup gagal, atau tag belum berubah. Docker tetap menyimpan profil, group, sound, akun, config, TLS secara persisten; runtime incident, history, audit, dan session tetap RAM-only. Login kembali dan periksa Dashboard, Manage Groups, Monitor, dan Sound. Jangan menimpa folder config/data.

## 1. Penyimpanan

Versi Docker ini berbeda dari instalasi biasa. Profil dan runtime dipisahkan secara fisik, bukan menyimpan seluruh history di database lalu menghapusnya ketika startup.

| Data | Lokasi / mechanism | Bertahan restart/recreate? |
|---|---|---|
| Profil monitor (target, jenis, interval, threshold, status enable/disable, sound assignment) | `./data/profiles.db` | Ya |
| Group monitor | `./data/profiles.db` | Ya |
| Sound dan file audio custom | `./data/profiles.db` | Ya |
| Akun, role, password hash | `./data/profiles.db` | Ya |
| Config JSON, TLS cert/key dan CA monitor | `./config/` | Ya |
| Incident aktif & history, notes, transient, flapping | SQLite attached database di RAM | Tidak |
| Audit log aplikasi | SQLite attached database di RAM | Tidak |
| Session login | SQLite attached database di RAM | Tidak |
| Docker stdout/stderr log | Logging driver `none` | Tidak |

Akun tetap disimpan sesuai persetujuan supaya tidak perlu membuat ulang user. Session direset; user harus login kembali setelah restart. Saat aplikasi hidup, incident aktif, recovery, sound alert DOWN dan halaman histori/audit tetap berfungsi. Semua data runtime tersebut hilang saat proses berhenti, restart atau container diganti. Bila monitor masih DOWN sesudah restart, incident **baru** dapat terbentuk setelah failure threshold tercapai.

Default retensi runtime di RAM adalah 1 hari dan cleanup setiap 1 jam untuk membatasi akumulasi record selama proses berjalan. Config dapat diubah, tetapi tidak menjadikan record tersebut persisten. Audit log aplikasi tidak disimpan di disk, dan Docker log driver tidak merekam output container. Event/diagnostik daemon Docker, log OS, firewall, reverse proxy, dan logging eksternal berada di luar kontrol NCM; konfigurasi terpisah jika diperlukan.

**Jangan menggunakan profil DB Docker sebagai database NCM versi DEB biasa.** Ini schema profil 8 dengan application ID khusus, bukan database NCM standar. File `profiles.db-wal`, `profiles.db-shm` (bila tersedia) dan `profiles.db.lock` adalah sidecar/koordinasi penyimpanan profil, bukan database histori.

## 2. Persyaratan

- Docker Engine untuk Linux amd64 dan Docker Compose plugin.
- Ubuntu 22.04/24.04 atau host Linux yang kompatibel dengan Docker.
- Akses ke base image Ubuntu 24.04 dan repositori APT pada tahap build.
- OpenSSL di host untuk pembuatan sertifikat awal.
- Disk lokal untuk `./data` (ext4/XFS atau filesystem lokal yang kompatibel SQLite).
- **Satu instance / satu replica** untuk satu direktori profil. Jangan mount SQLite aktif pada GlusterFS/NFS ke beberapa container atau node. Sediakan backup terpisah bila perlu DR.

Paket telah menyertakan binary Linux amd64 statis; Go compiler tidak diperlukan di server target. Dockerfile membangun image runtime dari binary ini, bukan mengompilasi source. Source code disediakan dalam ZIP terpisah.

## 3. Instalasi Docker Compose

Extract seluruh ZIP installer ke lokasi lokal yang terlindungi (contoh `/opt/ncm-docker` atau direktori proyek). Jalankan dari dalam folder `NCM_Docker_amd64` hasil extract.

```bash
docker version
docker compose version
uname -m
sha256sum -c SHA256SUMS.txt
```

Arsitektur host yang diharapkan: x86_64. Checksum memverifikasi binary yang disertakan.

### Langkah A — Siapkan config dan data (belum start)

```bash
sudo bash prepare.sh 192.0.2.10
```

Ganti `192.0.2.10` dengan IP **host Docker** yang sebenarnya. Jika hanya untuk pengujian lokal, jalankan `sudo bash prepare.sh 127.0.0.1`. Tambahkan hostname/SAN DNS opsional, contoh `sudo bash prepare.sh 192.0.2.10 ncm.example.internal`.

Fungsi script:
- Membuat `config/`, `config/tls/`, `config/ca/`, dan `data/`.
- Menyalin template JSON ke `config/config.json` hanya jika belum ada.
- Membuat TLS self-signed unik jika kedua file belum ada; menampilkan fingerprint SHA-256 untuk verifikasi.
- Menyiapkan ownership untuk service UID/GID 10001 dan membuat `.env` hanya jika belum ada.
- Tidak menghapus atau menimpa file yang sudah tersedia. Tidak menjalankan container.

Direktori state dimiliki UID 10001 (0700); config/key dibaca melalui group 10001. Ini dimaksudkan untuk Docker rootful standar. Rootless Docker atau user namespace remapping mungkin membutuhkan penyesuaian ownership. Jangan membuka izin private key atau database ke semua user.

### Langkah B — Build image

```bash
docker compose config
docker compose build
docker image ls ncm
```

`docker compose config` menampilkan konfigurasi efektif, sementara `docker compose build` membuat image lokal `ncm:0.11.0-docker.1`. Tidak memulai monitoring.

### Langkah C — Buat database dan admin pertama

**Fresh installation saja; lewati pembuatan admin jika mengimpor profil lama.**

```bash
docker compose run --rm --no-deps ncm -create-admin admin
```

Perintah membuat profile DB bila belum ada, lalu meminta password dan konfirmasi di terminal (minimal 12 karakter, maksimal 72 byte). Password tidak perlu disimpan dalam Compose, environment atau command line. Tidak ada default password.

Jika DB sudah memiliki user, gunakan user yang ada. Jangan mencoba membuat admin pertama ulang.

Validasi:

```bash
docker compose run --rm --no-deps ncm -check-ready
docker compose run --rm --no-deps --entrypoint /usr/bin/ping ncm -n -c1 -W2 127.0.0.1
```

Perintah pertama memeriksa config, sertifikat, enabled admin dan validitas monitor tanpa menjalankan engine; perintah kedua memeriksa ICMP sebagai UID service. Network namespace Compose memakai ping group range khusus GID 10001 agar tidak perlu container privileged. Jika gagal, periksa kemampuan kernel/Engine dan kebijakan network.

### Langkah D — Start (manual)

```bash
docker compose up -d
docker compose ps
```

Buka URL HTTPS sesuai IP host dan port pada .env, contoh: `https://192.0.2.10:8080`. Cek fingerprint/CA sebelum mempercayai sertifikat self-signed. Untuk produksi, gunakan sertifikat yang diterbitkan CA organisasi dengan SAN sesuai nama/IP akses.

Tidak ada instalasi yang otomatis menjalankan service sebelum operator memberi perintah `docker compose up -d`. Setelah start, Compose menggunakan restart policy unless-stopped.

## 4. Config

Config aplikasi berada di `./config/config.json`, host port/binding di `.env`.

```json
{
  "app_name": "NOC Connectivity Monitor",
  "listen_address": "0.0.0.0",
  "port": 8080,
  "database_path": "/var/lib/ncm/profiles.db",
  "max_concurrent_checks": 20,
  "tls_cert_file": "/etc/ncm/tls/ncm.crt",
  "tls_key_file": "/etc/ncm/tls/ncm.key",
  "retention": {
    "history_days": 1,
    "audit_days": 1,
    "cleanup_interval_hours": 1
  }
}
```

`listen_address: 0.0.0.0` adalah listener **di dalam container**. Pembatasan IP host di Compose:

```dotenv
NCM_BIND_IP=192.0.2.10
NCM_PORT=8080
```

Jangan mengganti database_path, internal port, atau path TLS tanpa menyesuaikan mount dan healthcheck. Mengubah port host cukup edit NCM_PORT di .env. Edit config menggunakan sudo, lalu restart. Jika mengubah .env (port/bind) jalankan `docker compose up -d` agar container dibuat ulang.

Batasi akses host port pada subnet NOC yang berwenang dengan firewall/kebijakan jaringan Docker. Pakai sertifikat yang dipercaya klien; pemeriksaan /livez internal menggunakan curl -k untuk endpoint lokal saja, bukan contoh menonaktifkan TLS verification pada client produksi. Healthcheck membuktikan aplikasi merespons, bukan seluruh monitor UP.

Custom CA untuk monitored HTTPS/TLS: simpan file di `config/ca/` dengan izin baca group service, gunakan path container `/etc/ncm/ca/nama.pem` di pengaturan monitor. MQTT password environment variable/secret diatur operator sesuai kebutuhan, jangan taruh plaintext password dalam image.

## 5. Migrasi profil dari NCM Linux/Windows v0.10.2

Import bersifat opsional dan hanya untuk DB standar **schema 7/8**. History, incident, notes, transient, audit dan session tidak dipindah. Import hanya diperbolehkan ke profile DB baru/kosong (default group/sounds bawaan saja).

### A. Buat consistent backup pada server lama

Contoh DEB Linux, jalankan pada host lama dengan owner database yang sesuai. Pastikan backup destination dapat ditulis oleh user tersebut:

```bash
# Untuk portable dari direktori proyek:
sqlite3 data/ncm.db ".backup 'ncm-export.db'"
sqlite3 ncm-export.db "PRAGMA user_version; PRAGMA integrity_check; PRAGMA foreign_key_check;"
```

Untuk paket DEB gunakan path `/var/lib/ncm/ncm.db` dan SQLite backup dengan identitas service yang memiliki akses. Untuk Windows gunakan SQLite CLI terpisah atau metode backup konsisten saat NCM berhenti. Hasil ideal `7`, `ok`, tidak ada baris pelanggaran FK.

**Jangan mengimpor file ncm.db mentah dari proses aktif/WAL.** Hanya gunakan hasil SQLite .backup yang self-contained. Import membuka sumber immutable read-only. Simpan backup lama karena berisi histori penuh.

### B. Import sebelum startup produksi

Pada Docker host, siapkan config (prepare.sh), build image, lalu salin snapshot ke file `migration/ncm-export.db`. Jangan jalankan `-create-admin` dulu. Pastikan sumber bisa dibaca GID 10001:

```bash
sudo chgrp 10001 migration/ncm-export.db
sudo chmod 0640 migration/ncm-export.db
docker compose run --rm --no-deps \
  -v "$PWD/migration/ncm-export.db:/import/source.db:ro" \
  ncm -import-profiles /import/source.db
docker compose run --rm --no-deps ncm -check-ready
```

File backup hanya di-mount pada container import one-shot, bukan pada container normal. Pengaturan monitor, group, sound (termasuk custom audio), akun dan password hash dipertahankan. Gunakan akun existing. Import tidak mengubah file sumber.

Jika profile DB tidak kosong, import menolak. Jangan menghapus DB produksi: stop container, backup direktori data, gunakan direktori baru kosong jika memang ingin mengulang migrasi. File backup sumber berisi history lengkap; simpan terpisah dari direktori deployment setelah migrasi.

Review target localhost/127.0.0.1 karena kini menunjuk ke **container**; ubah target yang dimaksudkan sebagai host lama. NAT/bridge dapat mengubah IP sumber yang dilihat target. Pindahkan CA monitor dan konfigurasi MQTT dengan path yang sesuai container. Sebelum cutover, stop instance lama untuk mencegah duplicate probing/alert. Jalankan compose up -d setelah semuanya siap.

## 6. Pengelolaan service

```bash
docker compose ps
docker compose stop
docker compose start
docker compose restart
docker compose down
docker compose up -d
docker inspect --format '{{.HostConfig.LogConfig.Type}}' "$(docker compose ps -q ncm)"
```

Hasil inspect yang diharapkan: `none`. Stop/restart/down akan membuang history RAM dan session. Profil tetap berada pada bind-mount `./data`, config pada `./config`. Jangan hapus kedua direktori tersebut. Perintah down tidak menghapusnya.

Untuk troubleshooting, `docker compose logs` tidak tersedia karena driver none. Cek `docker compose ps` dan inspect health status. Bila perlu diagnosis startup melalui console langsung dalam maintenance window:
```bash
docker compose stop ncm
docker compose run --rm --no-deps ncm -check-ready
docker compose run --rm --no-deps --service-ports ncm
# Ctrl+C untuk shutdown; kemudian kembali ke Compose normal
docker compose up -d
```

Perintah run terakhir menampilkan output secara langsung, bukan history log persisten. Jangan jalankan instance diagnostic dan service production bersamaan.

Reset password admin (service harus berhenti):

```bash
docker compose stop ncm
docker compose run --rm --no-deps ncm -reset-admin-password admin
docker compose up -d
```

## 7. Backup / restore

Backup hanya profile dan konfigurasi. Lakukan saat service stop agar SQLite copy konsisten. Simpan seluruh direktori data (termasuk sidecar jika ada) dan config/TLS di lokasi terlindungi:

```bash
docker compose stop ncm
BACKUP="/root/ncm-docker-backup-$(date +%Y%m%d-%H%M%S)"
sudo mkdir -m 700 "$BACKUP"
sudo cp -a ./config "$BACKUP/config"
sudo cp -a ./data "$BACKUP/data"
sudo cp -a .env "$BACKUP/"
docker compose up -d
```

Anda dapat menyimpan salinan backup offline pada storage GlusterFS sesuai kebijakan DC. Jangan menjalankan SQLite WAL aktif langsung pada volume GlusterFS/NFS. Restore dengan semua writer berhenti ke folder state kosong, pertahankan owner/permission, review config dan jalankan check-ready sebelum start. Tidak ada incident history yang perlu dipulihkan dari backup Docker ini.

## 8. Opsional — Docker Swarm

File `stack.example.yaml` merupakan **contoh** deployment Swarm, belum divalidasi pada cluster aktual. Default: satu replica, node pinning, port published host mode, log driver none, local disk bind mounts (bukan HA failover otomatis). Satu node amd64 saja diberi label ncm=true. Jangan memasang label yang sama pada banyak node dengan profile DB berbeda.

1. Persiapkan config/data di node tujuan dengan prepare.sh; lakukan create-admin atau import memakai Compose one-shot di node tersebut. Jangan start Compose service.
2. Build image, tag ke registry privat DC dan push:

   ```bash
   docker compose build
   docker tag ncm:0.11.0-docker.1 registry.example.internal/ncm:0.11.0-docker.1
   docker push registry.example.internal/ncm:0.11.0-docker.1
   ```

3. Pada manager, pilih satu node amd64 (contoh worker01):

   ```bash
   docker node update --label-add ncm=true worker01
   export NCM_IMAGE=registry.example.internal/ncm:0.11.0-docker.1
   export NCM_DATA_ROOT=/opt/ncm-docker/NCM_Docker_amd64
   export NCM_PORT=8080
   docker stack config -c stack.example.yaml
   docker stack deploy --with-registry-auth -c stack.example.yaml ncm
   docker service ps ncm_ncm
   ```

   Ganti registry, nama node dan path dengan nilai aktual. Path absolut harus tersedia pada **node tujuan** dengan permission yang benar. Image harus dapat di-pull dari seluruh node yang diizinkan. Stack deploy tidak membangun image dari Dockerfile; gunakan image yang sudah ada. Periksa dukungan sysctl/capability dan config hasil render pada versi Engine aktual; jangan abaikan warning tentang field penting.
4. Karena host-mode published port dapat terbuka pada interface node, batasi akses pada firewall yang sesuai. Akses melalui IP worker yang menjalankan service dan TLS SAN yang cocok.
5. Lakukan rolling update stop-first, jangan scale di atas satu. Jika node mati, pulihkan profil/config dari backup ke node pengganti, pindahkan label, dan redeploy sesuai maintenance window. Desain ini bukan database shared-storage HA. History RAM tidak ditransfer.

## 9. Verification checklist

- Login HTTPS, versi `0.11.0-docker.1`.
- Buat satu monitor dan custom sound; pastikan profil dan akun masih ada setelah `docker compose down` lalu `up -d`.
- Uji ICMP/DNS/TCP/HTTP dari container; konfirmasi UP -> DOWN -> recovery dan suara browser hanya saat DOWN terkonfirmasi.
- Verifikasi setelah restart harus login ulang, history/audit sebelumnya kosong (login baru dan monitoring baru dapat langsung membuat record baru).
- Pastikan Docker log driver none, akses TLS, permission state, dan tidak ada duplicate instance.
- Restart health status: `docker compose ps` menampilkan healthy jika endpoint /livez merespons.

**Status validasi:** aplikasi Go dan test schema lulus, termasuk profil/sound/account persistent, runtime kosong saat reopen, guard satu instance, import-only profile, serta smoke test HTTPS/login/monitor DOWN/kill/restart pada Linux. ZIP memuat binary amd64, Dockerfile dan manifest Compose, bukan image OCI siap docker load. Docker Engine tidak tersedia di lingkungan build ini, sehingga build image, daemon healthcheck, ICMP Docker dan deployment Swarm harus diuji pada host target.
