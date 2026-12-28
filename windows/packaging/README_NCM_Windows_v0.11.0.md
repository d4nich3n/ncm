# NCM v0.11.0 — Windows x64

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

Installer ZIP berisi `ncm.exe`, skrip CMD/PowerShell, template konfigurasi, checksum dan lisensi dependensi. Tidak memerlukan Go/SQLite DLL. Source code terpisah. Binary native x64 tidak ditandatangani secara digital; verifikasi checksum sebelum menjalankannya.

## 1. Perubahan session login

| Role | Idle timeout | Maksimum durasi |
|---|---|---|
| Admin | 30 menit tanpa request terautentikasi | 8 jam |
| Operator | Tidak ada | Tidak ada |

Polling dashboard dihitung sebagai aktivitas Admin. Operator dapat berpindah tab dan membiarkan layar NOC menyala 24/7. Cookie Operator tidak mempunyai tanggal kedaluwarsa tetap; penutupan browser dapat menghapusnya sesuai pengaturan browser. Logout, perubahan password/role, disable/delete user tetap mencabut sesi.

**Logout dan login ulang sebagai Operator setelah upgrade.** Session lama dari 0.10.2 tetap mengikuti batas waktu lama, agar token kedaluwarsa tidak berlaku kembali. Session native disimpan di SQLite dan tidak direset hanya karena restart service. Schema dimigrasikan otomatis ke 8; config, TLS, profil monitor, sound, akun dan history tetap mengikuti mekanisme native sebelumnya. Retensi tetap sesuai konfigurasi.

## 2. Upgrade Windows Service dari v0.10.2

1. Extract ZIP baru ke folder terpisah. Buka PowerShell di folder hasil extract:
   ```powershell
   Get-FileHash .\ncm.exe -Algorithm SHA256
   ```
   Bandingkan hasilnya dengan SHA256SUMS.txt. Jika berbeda, jangan lanjut.
2. Buka PowerShell sebagai Administrator:
   ```powershell
   Stop-Service NCM
   ```
3. Backup folder `C:\ProgramData\NCM` ke direktori backup yang terlindungi (pertahankan izin akses). Backup pula file database/TLS dengan path eksternal bila dikonfigurasi.
4. Klik kanan `Install-NCM.cmd` dari paket baru, Run as administrator. Setujui upgrade yang mempertahankan data. Installer menyimpan binary lama sebagai `ncm.exe.previous`.
5. Pilih startup Automatic atau Manual sesuai kebijakan sebelumnya. Pilih Yes jika ingin mulai service sekarang; No jika ingin review dahulu.
6. Jika memilih No, setelah siap gunakan:
   ```powershell
   Start-Service NCM
   Get-Service NCM
   ```
7. Buka URL HTTPS yang lama. Periksa versi pada tampilan NCM. Logout/login Operator sekali.

Tidak perlu membuat admin baru, mengganti port, mengubah config atau menyalin ulang database.

## 3. Upgrade versi portable

1. Extract installer terbaru ke folder sementara, lalu verifikasi checksum.
2. Hentikan NCM lama dengan Ctrl+C, backup seluruh folder proyek (juga path eksternal, bila ada).
3. Salin **hanya ncm.exe** versi baru ke folder portable yang lama; simpan executable lama sebagai backup.
4. Jalankan `Start-NCM.cmd` di folder portable lama (atau gunakan command sebelumnya).
5. Logout/login Operator sekali. Config, TLS dan database lama jangan ditimpa.

## 4. Fresh install

- Portable: extract seluruh ZIP, jalankan `Setup-NCM.cmd`, ikuti pembuatan sertifikat dan admin, lalu pilih Yes/No untuk start.
- Service (24/7): extract ZIP penuh, klik kanan `Install-NCM.cmd`, Run as administrator. Pilih Yes untuk register service; tentukan startup dan start sekarang secara terpisah.
- Default URL: https://127.0.0.1:8080. Untuk LAN, gunakan alamat IP server dan sertifikat TLS dengan SAN yang cocok, serta firewall yang hanya mengizinkan jaringan NOC. Jangan membuka port ke Internet publik.

Lokasi instalasi service:

| Komponen | Path |
|---|---|
| Binary | C:\Program Files\NCM\ncm.exe |
| Config | C:\ProgramData\NCM\config.json |
| Database | C:\ProgramData\NCM\data\ncm.db |
| TLS | C:\ProgramData\NCM\tls\ |
| Log | C:\ProgramData\NCM\logs\ncm.log |

```powershell
Get-Service NCM
Restart-Service NCM
Get-Content "$env:ProgramData\NCM\logs\ncm.log" -Tail 50
```

Catatan: panduan lengkap tersedia dalam `README-WINDOWS.txt`. Uji login, ICMP/TCP/DNS, sound DOWN, service start/stop dan session Operator pada Windows target. Binary Windows telah dikompilasi silang dan diuji untuk logika umum aplikasi/SQLite pada Linux; eksekusi service dan skrip installer di Windows aktual belum dilakukan.
