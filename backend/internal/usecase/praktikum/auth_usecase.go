package usecase

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Lab-Algoritma-dan-Pemrograman/algohub/backend/internal/config"
	dto "github.com/Lab-Algoritma-dan-Pemrograman/algohub/backend/internal/dto/praktikum"
	entity "github.com/Lab-Algoritma-dan-Pemrograman/algohub/backend/internal/entity/praktikum"
	repository "github.com/Lab-Algoritma-dan-Pemrograman/algohub/backend/internal/repository/praktikum"
	"github.com/Lab-Algoritma-dan-Pemrograman/algohub/backend/pkg/hash"
	"github.com/Lab-Algoritma-dan-Pemrograman/algohub/backend/pkg/jwt"
	"github.com/Lab-Algoritma-dan-Pemrograman/algohub/backend/pkg/supabase"

	"gorm.io/gorm"
)

type AuthUsecase struct {
	users    repository.UserRepository
	kelas    repository.KelasRepository
	jwt      *jwt.Manager
	cfg      *config.Config
	fbScrypt hash.FbScryptConfig
	block    repository.TokenBlocklist
}

func NewAuthUsecase(u repository.UserRepository, k repository.KelasRepository, j *jwt.Manager, cfg *config.Config, fb hash.FbScryptConfig) *AuthUsecase {
	return &AuthUsecase{users: u, kelas: k, jwt: j, cfg: cfg, fbScrypt: fb}
}

// punyaKredensial: baris benar-benar bisa login — ada hash lokal, password Firebase lama,
// atau akun Supabase yang sudah diklaim. Ini sumber kebenaran gate roster, BUKAN flag
// is_registered yang bisa drift: baris dengan is_registered=true tapi password_hash NULL
// bikin cek-nim bilang "belum terdaftar" sementara register ditolak "konflik data" —
// mahasiswa mentok di keduanya (login gagal, daftar ditolak).
func punyaKredensial(u *entity.User) bool {
	return u.PasswordHash != nil || u.FbPasswordHash != nil || u.SupabaseUserID != nil
}

func (uc *AuthUsecase) CekNIM(nim string) (*dto.CekNIMResponse, error) {
	u, err := uc.users.FindByNIM(nim)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &dto.CekNIMResponse{NIM: nim, Ditemukan: false, Pesan: "Akun tidak ada."}, nil
		}
		return nil, err
	}
	punya := punyaKredensial(u)
	resp := &dto.CekNIMResponse{
		NIM:          u.NIM,
		Ditemukan:    true,
		IsRegistered: punya,
		Nama:         u.Nama,
	}
	if punya {
		resp.Pesan = "Silakan masukkan password Anda."
		return resp, nil
	}
	// Belum register: roster-gated — NIM ada di roster = boleh buat password.
	resp.Pesan = "Akun belum terdaftar. Silakan buat password."
	return resp, nil
}

// Login via NIM atau Email (identifier). Mahasiswa belum daftar → "Akun tidak ada" (404).
func (uc *AuthUsecase) Login(req dto.LoginRequest) (*dto.AuthResponse, error) {
	ident := strings.TrimSpace(req.Identifier)
	var u *entity.User
	var err error
	if strings.Contains(ident, "@") {
		norm := strings.ToLower(ident)
		u, err = uc.users.FindByEmail(norm)
	} else {
		u, err = uc.users.FindByNIM(ident)
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	// Mahasiswa roster yang belum punya kredensial dianggap akun tidak ada (jangan bocorkan "belum aktivasi")
	if u.Role == entity.RoleMahasiswa && !punyaKredensial(u) {
		return nil, ErrNotFound
	}
	if u.PasswordHash != nil && hash.Verify(*u.PasswordHash, req.Password) {
		return uc.issue(u)
	}
	if u.PasswordHash == nil && uc.verifyAndMigrateFirebase(u, req.Password) {
		return uc.issue(u)
	}
	return nil, ErrUnauthorized
}

func (uc *AuthUsecase) verifyAndMigrateFirebase(u *entity.User, plain string) bool {
	if !uc.fbScrypt.Enabled() || u.FbPasswordHash == nil || u.FbPasswordSalt == nil {
		return false
	}
	ok, err := hash.VerifyFirebaseScrypt(plain, *u.FbPasswordSalt, *u.FbPasswordHash, uc.fbScrypt)
	if err != nil || !ok {
		return false
	}
	if bh, err := hash.Password(plain); err == nil {
		u.PasswordHash = &bh
		u.FbPasswordHash = nil
		u.FbPasswordSalt = nil
		_ = uc.users.Update(u)
	}
	return true
}

// validateEmailBaru: normalisasi + allowlist domain + anti-alias.
// Dipakai bersama oleh Register dan ganti-email dari halaman profil.
func validateEmailBaru(email string, cfg *config.Config) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(email))
	if err := validateEmailAllowlist(norm, cfg); err != nil {
		return "", err
	}
	// Reject '+' alias dan '.' trick gmail
	local, domain, _ := strings.Cut(norm, "@")
	if strings.Contains(local, "+") {
		return "", errors.Join(ErrBadRequest, errors.New("karakter '+' tidak diizinkan pada email"))
	}
	if domain == "gmail.com" && strings.Contains(local, ".") {
		return "", errors.Join(ErrBadRequest, errors.New("karakter '.' tidak diizinkan pada email Gmail"))
	}
	return norm, nil
}

// Register roster-gated: NIM harus ada di roster & belum diklaim, email allowlist, kelas harus dibuka.
func (uc *AuthUsecase) Register(req dto.RegisterRequest) (*dto.AuthResponse, error) {
	emailNorm, err := validateEmailBaru(req.Email, uc.cfg)
	if err != nil {
		return nil, err
	}

	u, err := uc.users.FindByNIM(req.NIM)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	// Klaim roster ditolak hanya kalau kredensial sudah ada — flag is_registered saja
	// tidak cukup (baris drift: flag true tapi password kosong = mahasiswa mentok).
	if punyaKredensial(u) {
		return nil, ErrConflict
	}
	if u.KelasID == nil {
		return nil, errors.Join(ErrBadRequest, errors.New("data kelas belum lengkap, hubungi asisten"))
	}
	// Cek email sudah dipakai (case-insensitive)
	if _, err := uc.users.FindByEmail(emailNorm); err == nil {
		return nil, ErrConflict
	}

	hashed, err := hash.Password(req.Password)
	if err != nil {
		return nil, err
	}

	// Supabase: buat akun auth (email_confirm=true, kita skip verifikasi email; email hanya untuk forgot)
	var supaUID string
	if uc.cfg.SupabaseURL != "" && uc.cfg.SupabaseServiceKey != "" {
		admin := supabase.NewAdmin(uc.cfg.SupabaseURL, uc.cfg.SupabaseServiceKey)
		uid, err := admin.CreateAuthUser(emailNorm, req.Password, true)
		if err != nil {
			if strings.Contains(err.Error(), "sudah terdaftar") {
				return nil, ErrConflict
			}
			// Supabase memakai 402 saat kuota/billing Auth habis. Login aplikasi ini
			// tetap memakai bcrypt lokal, jadi jangan mengunci seluruh mahasiswa:
			// klaim roster secara lokal dan biarkan kanal OTP disinkronkan kembali
			// setelah kapasitas Supabase tersedia.
			if supabase.IsAdminAPIStatus(err, http.StatusPaymentRequired) {
				log.Printf("WARN kuota Supabase Auth habis; register NIM %s memakai auth lokal", req.NIM)
			} else {
				return nil, err
			}
		} else {
			supaUID = uid
		}
	}

	if supaUID != "" {
		if err := uc.users.ClaimRoster(u.ID, supaUID, &emailNorm, hashed); err != nil {
			if errors.Is(err, repository.ErrRosterClaimed) {
				if supaUID != "" {
					_ = supabase.NewAdmin(uc.cfg.SupabaseURL, uc.cfg.SupabaseServiceKey).DeleteAuthUser(supaUID)
				}
				return nil, ErrConflict
			}
			if supaUID != "" {
				if derr := supabase.NewAdmin(uc.cfg.SupabaseURL, uc.cfg.SupabaseServiceKey).DeleteAuthUser(supaUID); derr != nil {
					log.Printf("WARN Register rollback DeleteAuthUser(%s) gagal: %v", supaUID, derr)
				}
			}
			return nil, err
		}
		if fresh, err := uc.users.FindByID(u.ID); err == nil {
			u = fresh
		}
	} else {
		u.PasswordHash = &hashed
		u.Email = &emailNorm
		u.IsRegistered = true
		if err := uc.users.Update(u); err != nil {
			return nil, err
		}
	}
	// Pastikan token issue pakai data terbaru
	return uc.issue(u)
}

// ForgotPassword tetap SELALU sukses dari sisi HTTP (anti-enumeration), tetapi
// melaporkan apakah OTP benar-benar terkirim. Balasan untuk email yang tidak
// terdaftar dan email yang gagal kirim sengaja dibedakan: yang pertama tetap
// terlihat "terkirim" (tidak membocorkan data akun), sedangkan pengguna yang
// memang login — tapi akunnya belum punya email/kanal OTP — diberi tahu apa
// yang harus dilakukan, bukan dibiarkan menunggu kode yang tak akan datang.
func (uc *AuthUsecase) ForgotPassword(email string) dto.ForgotPasswordResponse {
	norm := strings.ToLower(strings.TrimSpace(email))
	u, err := uc.users.FindByEmail(norm)
	if err != nil {
		// Alamat tidak terdaftar: tetap tampilkan seolah terkirim.
		return dto.ForgotPasswordResponse{Sent: true}
	}
	// Akun ada tapi belum punya kanal OTP (email belum diisi / belum terhubung
	// ke Supabase Auth). Ini yang sebelumnya diam-diam tidak mengirim apa pun.
	if u.SupabaseUserID == nil {
		return dto.ForgotPasswordResponse{Sent: false, Reason: "no_email_channel"}
	}
	if uc.cfg.SupabaseURL == "" || uc.cfg.SupabaseServiceKey == "" {
		return dto.ForgotPasswordResponse{Sent: false, Reason: "send_failed"}
	}
	if err := supabase.NewAdmin(uc.cfg.SupabaseURL, uc.cfg.SupabaseServiceKey).SendRecoveryOTP(norm); err != nil {
		log.Printf("WARN ForgotPassword kirim OTP ke %s gagal: %v", norm, err)
		return dto.ForgotPasswordResponse{Sent: false, Reason: "send_failed"}
	}
	return dto.ForgotPasswordResponse{Sent: true}
}

func (uc *AuthUsecase) ResetPassword(req dto.ResetPasswordViaOTPRequest) error {
	norm := strings.ToLower(strings.TrimSpace(req.Email))
	if uc.cfg.SupabaseURL == "" || uc.cfg.SupabaseServiceKey == "" {
		return ErrBadRequest
	}
	admin := supabase.NewAdmin(uc.cfg.SupabaseURL, uc.cfg.SupabaseServiceKey)
	if err := admin.VerifyRecoveryOTP(norm, req.Token, req.Password); err != nil {
		return errors.Join(ErrBadRequest, err)
	}
	hashed, err := hash.Password(req.Password)
	if err != nil {
		return err
	}
	if _, err := uc.users.UpdatePasswordByEmail(norm, hashed); err != nil {
		return err
	}
	return nil
}

func validateEmailAllowlist(email string, cfg *config.Config) error {
	_, domain, ok := strings.Cut(email, "@")
	if !ok || domain == "" {
		return errors.Join(ErrBadRequest, errors.New("format email tidak valid"))
	}
	if cfg != nil && cfg.EmailAllowItpln && domain == "itpln.ac.id" {
		return nil
	}
	if entity.AllowedEmailDomains[domain] {
		return nil
	}
	return errors.Join(ErrBadRequest, errors.New("domain email tidak diizinkan (hanya gmail.com, yahoo.com, outlook.com, hotmail.com)"))
}

// Logout mencabut token spesifik lewat jti-nya (K-1/K-3). userID tetap diterima
// hanya untuk audit. jti kosong = token legacy sebelum fitur jti: tak ada yang
// bisa dicabut, cookie di klien sudah dihapus (jendela maksimal 12 jam berlalu).
func (uc *AuthUsecase) Logout(userID int, jti string, exp time.Time) {
	if uc.block == nil || strings.TrimSpace(jti) == "" {
		return
	}
	if exp.IsZero() {
		// Tanpa exp, beri umur maksimal token (config) supaya tidak tersimpan permanen.
		exp = time.Now().Add(time.Duration(uc.cfg.JWTExpireHours) * time.Hour)
	}
	if exp.Before(time.Now()) {
		exp = time.Now().Add(time.Minute) // kedaluwarsa hampir seketika; dibersihkan kru pembersih
	}
	_ = uc.block.RevokeToken(context.Background(), jti, userID, exp)
}

// Verify memvalidasi token praktikum + cek blocklist jti (K-1). Mengembalikan
// klaim + flag revoked. Error lookup blocklist dianggap belum dicabut (fail-open),
// sama seperti keputusan siakad — token tetap sah, tidak mengunci seluruh user saat DB bergolak.
func (uc *AuthUsecase) Verify(tokenStr string) (*jwt.Claims, bool, error) {
	claims, err := uc.jwt.Verify(tokenStr)
	if err != nil || uc.block == nil || strings.TrimSpace(claims.ID) == "" {
		return claims, false, err
	}
	revoked, err := uc.block.IsTokenRevoked(context.Background(), claims.ID)
	if err != nil {
		return claims, false, nil
	}
	return claims, revoked, nil
}

// WithBlocklist menyuntik blocklist jti. Dep opsional supaya pemanggil lama
// (CLI mktoken, login elearning) dan test berjalan tanpa DB blocklist.
func (uc *AuthUsecase) WithBlocklist(b repository.TokenBlocklist) *AuthUsecase {
	uc.block = b
	return uc
}

func (uc *AuthUsecase) issue(u *entity.User) (*dto.AuthResponse, error) {
	token, err := uc.jwt.Generate(u.ID, u.NIM, string(u.Role))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	u.LastLoginAt = &now
	_ = uc.users.Update(u)
	if u.KelasID != nil && u.Kelas == nil {
		if full, err := uc.users.FindByID(u.ID); err == nil {
			u = full
		}
	}
	return &dto.AuthResponse{Token: token, User: toUserResponse(u)}, nil
}
