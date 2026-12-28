# NCM v0.11.0 — Linux (Ubuntu amd64)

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

Paket installer: `ncm_0.11.0-1_amd64.deb`. Binary Linux statis, tidak memerlukan Go compiler. Source disediakan terpisah.

## 1. Perubahan session login

| Role | Idle timeout | Maksimum durasi |
|---|---|---|
| Admin | 30 menit tanpa request terautentikasi | 8 jam |
| Operator | Tidak ada | Tidak ada |

Polling dashboard dihitung sebagai aktivitas Admin. Operator tidak logout karena idle atau tab berpindah. Cookie Operator tidak mempunyai tanggal kedaluwarsa tetap; penutupan browser dapat menghapus cookie, tergantung pengaturan browser. Logout, perubahan password/role, penonaktifan atau penghapusan user mencabut sesi yang bersangkutan. Gunakan akun Operator khusus layar NOC.

Sesi lama dari versi 0.10.2 tetap mengikuti timeout lama untuk mencegah token kedaluwarsa menjadi aktif kembali. **Logout dan login ulang sebagai Operator setelah upgrade.** Session native disimpan pada SQLite, tidak dihapus hanya karena service restart. Seluruh konfigurasi, akun, sound dan history dimigrasikan otomatis ke schema 8; retensi tetap sesuai config yang ada. Tidak ada konfigurasi baru.

## 2. Upgrade jika sudah memakai DEB

Jadwalkan maintenance singkat karena monitoring berhenti saat service dihentikan. Extract ZIP installer ke direktori baru dan masuk ke direktori berisi DEB. Jalankan:

```bash
sha256sum -c SHA256SUMS.txt
sudo systemctl stop ncm
BACKUP="/root/ncm-backup-$(date +%Y%m%d-%H%M%S)"
sudo mkdir -m 700 "$BACKUP"
sudo cp -a /etc/ncm "$BACKUP/config"
sudo cp -a /var/lib/ncm "$BACKUP/data"
sudo apt install ./ncm_0.11.0-1_amd64.deb
```

- Checksum harus OK. Jika gagal, hentikan proses.
- Perintah stop menghentikan service NCM sebelum backup. Salinan folder database ketika service berhenti mencakup SQLite beserta sidecar jika tersedia; folder config mencakup TLS. Backup juga path eksternal yang tercantum pada config.
- Saat installer menanyakan apakah service akan langsung dijalankan, pilih **No** (default) jika ingin validasi dahulu, atau **Yes** jika siap menjalankan.
- Jangan menjalankan import atau membuat admin baru ketika sudah memiliki database.

```bash
sudo -u ncm /opt/ncm/ncm -config /etc/ncm/config.json -check-ready
sudo -u ncm sqlite3 /var/lib/ncm/ncm.db "PRAGMA user_version; PRAGMA integrity_check; PRAGMA foreign_key_check;"
sudo systemctl start ncm
sudo systemctl status ncm --no-pager
```

Hasil database: `7`, `ok`, tanpa baris foreign-key violation. Contoh memakai path default paket. Jika check-ready gagal, perbaiki konfigurasi sebelum start. Service yang sebelumnya enabled tetap mempunyai kebijakan startup yang ada.

## 3. Instalasi baru atau migrasi dari versi manual

```bash
sha256sum -c SHA256SUMS.txt
sudo apt install ./ncm_0.11.0-1_amd64.deb
sudo ncm-setup
```

Wizard menawarkan import database schema 7 atau membuat database/admin baru, dan pilihan Yes/No untuk mengaktifkan serta menjalankan service. Jika migrasi dari versi foreground, hentikan proses lama dan buat backup proyek terlebih dahulu. Jangan menjalankan dua instance atas database yang sama. Jangan membuat DB tujuan sebelum import. Panduan lebih lengkap tersedia di `/usr/share/doc/ncm/INSTALL.md` setelah install.

## 4. Operasional dan validasi

- Aplikasi: `/opt/ncm/ncm` atau `/usr/bin/ncm`
- Konfigurasi: `/etc/ncm/config.json`
- Database: `/var/lib/ncm/ncm.db`
- TLS: `/etc/ncm/tls/`
- Log: `sudo journalctl -u ncm -n 50 --no-pager`

Buka alamat HTTPS yang sebelumnya digunakan; port dan IP tidak perlu diubah saat upgrade. Periksa versi 0.11.0, monitor, group, sound, history, role dan izin. Logout/login kembali sebagai Operator, pindah tab atau idle; Admin tetap maksimum 8 jam. Pastikan suara DOWN berfungsi dengan browser audio diaktifkan. Tidak ada source code di paket DEB.

Retensi data native tetap mengikuti konfigurasi sebelumnya. Untuk instalasi production gunakan TLS yang dipercaya, akun Operator pada layar NOC, dan jangan membuka port ke Internet publik. Pengujian aplikasi dan paket dilakukan pada lingkungan build; pemasangan systemd di host tujuan tetap perlu validasi.
