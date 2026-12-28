# NCM v0.11.0 / v0.11.0-docker.1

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

## Linux DEB

Stop NCM dan backup direktori `/etc/ncm` serta `/var/lib/ncm`. Verifikasi checksum installer, instal DEB dengan `sudo apt install ./ncm_0.11.0-1_amd64.deb`, lalu aktifkan service bila siap dengan `sudo ncm-setup`. Cek `sudo systemctl status ncm`. Jika memakai konfigurasi custom di lokasi berbeda, backup lokasi sebenarnya.

## Windows

Stop service NCM, backup `C:\ProgramData\NCM` (atau lokasi sebenarnya). Verifikasi SHA256, jalankan Install-NCM.cmd sebagai Administrator dan pilih update. Installer mempertahankan config/database/TLS. Start service dan periksa versi dashboard. Untuk portable deployment, stop executable terlebih dahulu, backup data, ganti executable saja.
