// Package snapshot implements strict, deterministic QueueFlight snapshot I/O.
package snapshot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	v1alpha1 "github.com/Rionlyu/queueflight/api/v1alpha1"
)

const (
	// MaxSize is the largest encoded snapshot accepted by the v0.1 decoder.
	MaxSize         = 64 << 20
	digestHexLength = sha256.Size * 2
)

var (
	// ErrDigestMismatch indicates snapshot content changed after sealing.
	ErrDigestMismatch = errors.New("snapshot digest mismatch")
	// ErrExists indicates atomic output would replace an existing file.
	ErrExists = errors.New("snapshot output already exists")
	// ErrTooLarge indicates input exceeded MaxSize.
	ErrTooLarge = errors.New("snapshot exceeds maximum size")
)

// Seal returns a normalized deep copy with a SHA-256 digest. It never mutates
// the input value.
func Seal(in v1alpha1.WorkloadSnapshot) (v1alpha1.WorkloadSnapshot, error) {
	out, err := clone(in)
	if err != nil {
		return v1alpha1.WorkloadSnapshot{}, fmt.Errorf("clone snapshot: %w", err)
	}
	Normalize(&out)
	out.DigestAlgorithm = v1alpha1.DigestAlgorithmSHA256
	out.Digest = ""
	if err := Validate(out, false); err != nil {
		return v1alpha1.WorkloadSnapshot{}, err
	}
	canonical, err := canonicalBytes(out)
	if err != nil {
		return v1alpha1.WorkloadSnapshot{}, err
	}
	sum := sha256.Sum256(canonical)
	out.Digest = hex.EncodeToString(sum[:])
	return out, nil
}

// Verify checks snapshot metadata, shape, and digest without mutating the
// supplied value.
func Verify(in v1alpha1.WorkloadSnapshot) error {
	if err := validateRequiredSlices(in); err != nil {
		return err
	}
	if err := Validate(in, true); err != nil {
		return err
	}
	expected := strings.ToLower(in.Digest)
	copySnapshot, err := clone(in)
	if err != nil {
		return fmt.Errorf("clone snapshot for verification: %w", err)
	}
	Normalize(&copySnapshot)
	copySnapshot.Digest = ""
	canonical, err := canonicalBytes(copySnapshot)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(canonical)
	actual := hex.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) != 1 {
		return fmt.Errorf("%w: expected %s, calculated %s", ErrDigestMismatch, expected, actual)
	}
	return nil
}

// Marshal returns deterministic indented JSON with a trailing newline.
func Marshal(in v1alpha1.WorkloadSnapshot) ([]byte, error) {
	if err := Verify(in); err != nil {
		return nil, err
	}
	out, err := clone(in)
	if err != nil {
		return nil, fmt.Errorf("clone snapshot for encoding: %w", err)
	}
	Normalize(&out)
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(out); err != nil {
		return nil, fmt.Errorf("encode snapshot: %w", err)
	}
	return buf.Bytes(), nil
}

// Decode strictly reads, validates, and digest-verifies one snapshot document.
func Decode(reader io.Reader) (v1alpha1.WorkloadSnapshot, error) {
	limited := &io.LimitedReader{R: reader, N: MaxSize + 1}
	data, err := io.ReadAll(limited)
	if err != nil {
		return v1alpha1.WorkloadSnapshot{}, fmt.Errorf("read snapshot: %w", err)
	}
	if int64(len(data)) > MaxSize {
		return v1alpha1.WorkloadSnapshot{}, ErrTooLarge
	}
	if err := rejectExplicitNull(data); err != nil {
		return v1alpha1.WorkloadSnapshot{}, err
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var out v1alpha1.WorkloadSnapshot
	if err := decoder.Decode(&out); err != nil {
		return v1alpha1.WorkloadSnapshot{}, fmt.Errorf("decode snapshot: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return v1alpha1.WorkloadSnapshot{}, errors.New("decode snapshot: trailing JSON document")
		}
		return v1alpha1.WorkloadSnapshot{}, fmt.Errorf("decode snapshot trailing data: %w", err)
	}
	if err := validateRequiredSlices(out); err != nil {
		return v1alpha1.WorkloadSnapshot{}, err
	}
	if err := Verify(out); err != nil {
		return v1alpha1.WorkloadSnapshot{}, err
	}
	Normalize(&out)
	return out, nil
}

func rejectExplicitNull(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return nil // The strict typed decoder reports malformed JSON with context.
		}
		if token == nil {
			return errors.New("decode snapshot: explicit null values are not allowed")
		}
	}
}

// ReadFile reads a snapshot with the same bounded strict behavior as Decode.
func ReadFile(ctx context.Context, path string) (v1alpha1.WorkloadSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return v1alpha1.WorkloadSnapshot{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return v1alpha1.WorkloadSnapshot{}, fmt.Errorf("open snapshot %q: %w", path, err)
	}
	defer file.Close()
	out, err := Decode(file)
	if err != nil {
		return v1alpha1.WorkloadSnapshot{}, fmt.Errorf("read snapshot %q: %w", path, err)
	}
	if err := ctx.Err(); err != nil {
		return v1alpha1.WorkloadSnapshot{}, err
	}
	return out, nil
}

// WriteFileAtomic writes a sealed snapshot with mode 0600. Without force it
// uses an atomic hard-link publish so an existing path is never overwritten.
func WriteFileAtomic(ctx context.Context, path string, in v1alpha1.WorkloadSnapshot, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if path == "" || path == "-" {
		return errors.New("snapshot file path must name a file")
	}
	data, err := Marshal(in)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	temp, err := os.CreateTemp(dir, "."+base+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary snapshot: %w", err)
	}
	tempName := temp.Name()
	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(tempName)
	}
	defer cleanup()

	if err := temp.Chmod(0o600); err != nil {
		return fmt.Errorf("secure temporary snapshot: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		return fmt.Errorf("write temporary snapshot: %w", err)
	}
	if err := temp.Sync(); err != nil {
		return fmt.Errorf("sync temporary snapshot: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary snapshot: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	if force {
		if err := os.Rename(tempName, path); err != nil {
			return fmt.Errorf("publish snapshot %q: %w", path, err)
		}
	} else {
		if err := os.Link(tempName, path); err != nil {
			if errors.Is(err, os.ErrExist) {
				return fmt.Errorf("%w: %s", ErrExists, path)
			}
			return fmt.Errorf("publish snapshot %q: %w", path, err)
		}
		if err := os.Remove(tempName); err != nil {
			return fmt.Errorf("remove temporary snapshot after publish: %w", err)
		}
	}

	if dirHandle, err := os.Open(dir); err == nil {
		_ = dirHandle.Sync()
		_ = dirHandle.Close()
	}
	return nil
}

func canonicalBytes(in v1alpha1.WorkloadSnapshot) ([]byte, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(in); err != nil {
		return nil, fmt.Errorf("encode canonical snapshot: %w", err)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), nil
}

func clone(in v1alpha1.WorkloadSnapshot) (v1alpha1.WorkloadSnapshot, error) {
	data, err := json.Marshal(in)
	if err != nil {
		return v1alpha1.WorkloadSnapshot{}, err
	}
	var out v1alpha1.WorkloadSnapshot
	if err := json.Unmarshal(data, &out); err != nil {
		return v1alpha1.WorkloadSnapshot{}, err
	}
	return out, nil
}
