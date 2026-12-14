package exam

import (
	"context"
	cryptorand "crypto/rand"
	"database/sql"
	"fmt"
	"math/big"
	"strings"
	"time"
)

func (s *Service) GetGlobalToken(ctx context.Context) (GlobalToken, error) {
	var item GlobalToken
	var updatedAt string
	err := s.db.QueryRowContext(ctx, "SELECT token,updated_at FROM exam_global_token WHERE singleton_id=1").Scan(&item.Token, &updatedAt)
	if err == sql.ErrNoRows {
		return item, nil
	}
	if err != nil {
		return GlobalToken{}, err
	}
	item.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return GlobalToken{}, fmt.Errorf("waktu token ujian tidak valid")
	}
	return item, nil
}

func (s *Service) SetGlobalToken(ctx context.Context, actor int64, value string) (GlobalToken, error) {
	value = strings.ToUpper(clean(value))
	if len(value) < 1 || len(value) > 32 {
		return GlobalToken{}, fmt.Errorf("token harus 1–32 karakter")
	}
	for _, char := range value {
		if (char < 'A' || char > 'Z') && (char < '0' || char > '9') {
			return GlobalToken{}, fmt.Errorf("token hanya boleh berisi huruf dan angka")
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return GlobalToken{}, err
	}
	defer tx.Rollback()
	if err = ensureActorRole(ctx, tx, actor, "admin", "admin"); err != nil {
		return GlobalToken{}, fmt.Errorf("hanya admin aktif yang dapat mengatur token ujian")
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO exam_global_token(singleton_id,token,updated_at) VALUES(1,?,?)
		ON CONFLICT(singleton_id) DO UPDATE SET token=excluded.token,updated_at=excluded.updated_at`, value, now); err != nil {
		return GlobalToken{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor_user_id,action,entity_type,entity_id,created_at) VALUES(?,?,?,?,?)`, actor, "exam.global_token.update", "exam-token", "1", now); err != nil {
		return GlobalToken{}, err
	}
	if err = tx.Commit(); err != nil {
		return GlobalToken{}, err
	}
	updatedAt, _ := time.Parse(time.RFC3339Nano, now)
	return GlobalToken{Token: value, UpdatedAt: updatedAt}, nil
}

func (s *Service) RotateGlobalToken(ctx context.Context, actor int64) (GlobalToken, error) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var value strings.Builder
	for i := 0; i < 6; i++ {
		index, err := cryptorand.Int(cryptorand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return GlobalToken{}, err
		}
		value.WriteByte(alphabet[index.Int64()])
	}
	return s.SetGlobalToken(ctx, actor, value.String())
}
