# Changelog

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

## v0.10.3 / v0.10.3-docker.1

- Admin sessions retain a 30-minute inactivity timeout and eight-hour maximum lifetime.
- New Operator sessions have no time-based timeout; logout, password and role changes, account disable/deletion still revoke sessions.
- Linux and Windows preserve existing session deadlines for pre-upgrade tokens. Sign out and sign in to receive the new Operator policy.
- Docker preserves profiles, groups, accounts, sounds, config and TLS but keeps runtime incidents, history, audit and sessions in memory and disables Docker container logging.
- SQLite schema remains 7.
- Installer/source separated by platform; Windows service and Linux DEB setup support explicit Yes/No service activation.
- GitHub source import: sanitize example addresses for repository sharing. No functional application redesign.

## v0.10.2

- Admin-only permanent monitor/user deletion; group safeguards.
- Separate incident and audit retention policies.
- Incident table and filtering/sorting refinements.
- Per-monitor DOWN-only sound selection; custom sound library.
