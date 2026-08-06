package finance

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

const maxEvidenceBytes int64 = 10 * 1024 * 1024

func inspectEvidence(header *multipart.FileHeader, data []byte) (string, error) {
	if header == nil || len(data) == 0 || int64(len(data)) > maxEvidenceBytes {
		return "", ErrEvidenceInvalid
	}
	detected := strings.TrimSpace(strings.Split(http.DetectContentType(data[:min(len(data), 512)]), ";")[0])
	switch detected {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp":
		return detected, nil
	case "application/pdf":
		if bytes.HasPrefix(data, []byte("%PDF-")) {
			return detected, nil
		}
	}
	if bytes.HasPrefix(data, []byte("II\x2a\x00")) || bytes.HasPrefix(data, []byte("MM\x00\x2a")) {
		return "image/tiff", nil
	}
	if detected = detectISOBMFFImage(data); detected != "" {
		return detected, nil
	}
	return "", ErrEvidenceInvalid
}

func detectISOBMFFImage(data []byte) string {
	if len(data) < 16 || string(data[4:8]) != "ftyp" {
		return ""
	}
	boxSize := int(binary.BigEndian.Uint32(data[:4]))
	if boxSize < 16 || boxSize > len(data) {
		return ""
	}
	brands := make([]string, 0, 1+(boxSize-16)/4)
	brands = append(brands, string(data[8:12]))
	for offset := 16; offset+4 <= boxSize; offset += 4 {
		brands = append(brands, string(data[offset:offset+4]))
	}
	for _, brand := range brands {
		if brand == "avif" || brand == "avis" {
			return "image/avif"
		}
	}
	for _, brand := range brands {
		switch brand {
		case "heic", "heix", "hevc", "hevx", "heim", "heis", "hevm", "hevs":
			return "image/heic"
		}
	}
	for _, brand := range brands {
		if brand == "mif1" || brand == "msf1" {
			return "image/heif"
		}
	}
	return ""
}

func normalizedEvidenceName(filename, mediaType string) string {
	extensions := map[string]string{
		"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp",
		"image/bmp": ".bmp", "image/tiff": ".tiff", "image/avif": ".avif", "image/heic": ".heic",
		"image/heif": ".heif", "application/pdf": ".pdf",
	}
	ext := extensions[mediaType]
	base := strings.TrimSpace(strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filepath.Base(filename))))
	if base == "" || base == "." {
		base = "evidence"
	}
	runes := []rune(base)
	limit := 255 - len([]rune(ext))
	if len(runes) > limit {
		base = string(runes[:limit])
	}
	return base + ext
}

func (s *Service) SaveEvidence(ctx context.Context, adminID, withdrawalID, attemptID int64, header *multipart.FileHeader, reader io.Reader) (Evidence, error) {
	if err := s.requireWithdrawalsReady(); err != nil {
		return Evidence{}, err
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxEvidenceBytes+1))
	if err != nil {
		return Evidence{}, err
	}
	mediaType, err := inspectEvidence(header, data)
	if err != nil {
		return Evidence{}, err
	}
	if err = os.MkdirAll(s.evidenceDir, 0700); err != nil {
		return Evidence{}, fmt.Errorf("create evidence directory: %w", err)
	}
	storageName := uuid.New()
	path := filepath.Join(s.evidenceDir, storageName.String())
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return Evidence{}, err
	}
	if _, err = file.Write(data); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return Evidence{}, err
	}
	if err = file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return Evidence{}, err
	}
	if err = file.Close(); err != nil {
		_ = os.Remove(path)
		return Evidence{}, err
	}
	digest := sha256.Sum256(data)
	sha := hex.EncodeToString(digest[:])
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		_ = os.Remove(path)
		return Evidence{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var status string
	if err = tx.QueryRowContext(ctx, `SELECT status FROM tokenhub_payout_attempts WHERE id=$1 AND withdrawal_id=$2 FOR UPDATE`, attemptID, withdrawalID).Scan(&status); errors.Is(err, sql.ErrNoRows) {
		_ = os.Remove(path)
		return Evidence{}, ErrWithdrawalNotFound
	} else if err != nil {
		_ = os.Remove(path)
		return Evidence{}, err
	}
	if status != withdrawalProcessing && status != withdrawalUncertain {
		_ = os.Remove(path)
		return Evidence{}, ErrWithdrawalState
	}
	var count int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM tokenhub_withdrawal_evidence WHERE payout_attempt_id=$1`, attemptID).Scan(&count); err != nil {
		_ = os.Remove(path)
		return Evidence{}, err
	}
	if count >= 5 {
		_ = os.Remove(path)
		return Evidence{}, ErrEvidenceLimit
	}
	var evidence Evidence
	originalName := normalizedEvidenceName(header.Filename, mediaType)
	err = tx.QueryRowContext(ctx, `
		INSERT INTO tokenhub_withdrawal_evidence
			(withdrawal_id,payout_attempt_id,storage_name,original_name,media_type,byte_size,sha256,uploaded_by)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id,withdrawal_id,payout_attempt_id,original_name,media_type,byte_size,sha256,created_at
	`, withdrawalID, attemptID, storageName, originalName, mediaType, len(data), sha, adminID).Scan(&evidence.ID, &evidence.WithdrawalID, &evidence.AttemptID, &evidence.OriginalName, &evidence.MediaType, &evidence.ByteSize, &evidence.SHA256, &evidence.CreatedAt)
	if err != nil {
		_ = os.Remove(path)
		return Evidence{}, err
	}
	if err = tx.Commit(); err != nil {
		_ = os.Remove(path)
		return Evidence{}, err
	}
	return evidence, nil
}

type evidenceDownload struct{ Path, Name, MediaType string }

func (s *Service) EvidenceDownload(ctx context.Context, id int64) (evidenceDownload, error) {
	var storage uuid.UUID
	var result evidenceDownload
	var expected string
	err := s.db.QueryRowContext(ctx, `SELECT storage_name,original_name,media_type,sha256 FROM tokenhub_withdrawal_evidence WHERE id=$1`, id).Scan(&storage, &result.Name, &result.MediaType, &expected)
	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrWithdrawalNotFound
	}
	if err != nil {
		return result, err
	}
	result.Path = filepath.Join(s.evidenceDir, storage.String())
	data, err := os.ReadFile(result.Path)
	if err != nil {
		return result, err
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), expected) {
		return result, fmt.Errorf("withdrawal evidence integrity check failed")
	}
	return result, nil
}

func (s *Service) ListEvidence(ctx context.Context, withdrawalID, attemptID int64) ([]Evidence, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,withdrawal_id,payout_attempt_id,original_name,media_type,byte_size,sha256,created_at FROM tokenhub_withdrawal_evidence WHERE withdrawal_id=$1 AND payout_attempt_id=$2 ORDER BY id`, withdrawalID, attemptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Evidence{}
	for rows.Next() {
		var item Evidence
		if err = rows.Scan(&item.ID, &item.WithdrawalID, &item.AttemptID, &item.OriginalName, &item.MediaType, &item.ByteSize, &item.SHA256, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
