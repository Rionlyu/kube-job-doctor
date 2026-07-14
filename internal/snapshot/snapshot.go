// Package snapshot implements strict, deterministic Job Doctor snapshot I/O.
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
	"reflect"
	"strings"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	kubejson "sigs.k8s.io/json"
)

const (
	// MaxSize is the largest encoded snapshot produced or accepted by v0.1.
	MaxSize         = 64 << 20
	digestHexLength = sha256.Size * 2
)

var (
	// ErrDigestMismatch indicates snapshot content changed after sealing.
	ErrDigestMismatch = errors.New("snapshot digest mismatch")
	// ErrExists indicates atomic output would replace an existing file.
	ErrExists = errors.New("snapshot output already exists")
	// ErrTooLarge indicates encoded input or output exceeded MaxSize.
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
	canonical, err := canonicalBytesWithoutDigest(out)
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
	canonical, err := canonicalBytesWithoutDigest(copySnapshot)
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
	return marshalWithLimit(in, MaxSize)
}

func marshalWithLimit(in v1alpha1.WorkloadSnapshot, limit int) ([]byte, error) {
	if err := Verify(in); err != nil {
		return nil, err
	}
	out, err := clone(in)
	if err != nil {
		return nil, fmt.Errorf("clone snapshot for encoding: %w", err)
	}
	Normalize(&out)
	data, err := encodeJSON(out, "  ", limit)
	if err != nil {
		return nil, fmt.Errorf("encode snapshot: %w", err)
	}
	return data, nil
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

	var out v1alpha1.WorkloadSnapshot
	strictErrors, err := kubejson.UnmarshalStrict(
		data,
		&out,
		kubejson.DisallowDuplicateFields,
		kubejson.DisallowUnknownFields,
	)
	if err != nil {
		return v1alpha1.WorkloadSnapshot{}, fmt.Errorf("decode snapshot: %w", err)
	}
	if len(strictErrors) != 0 {
		return v1alpha1.WorkloadSnapshot{}, fmt.Errorf(
			"decode snapshot strictly: %w",
			errors.Join(strictErrors...),
		)
	}
	if err := validateRequiredJSONMembers(data, reflect.TypeOf(out)); err != nil {
		return v1alpha1.WorkloadSnapshot{}, err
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

type requiredJSONField struct {
	name     string
	typ      reflect.Type
	required bool
}

func validateRequiredJSONMembers(data []byte, rootType reflect.Type) error {
	if rootType == nil {
		return errors.New("decode snapshot: required-property validation has no root type")
	}

	var document any
	if err := json.Unmarshal(data, &document); err != nil {
		return fmt.Errorf("decode snapshot required properties: %w", err)
	}
	missing := []string{}
	fieldsByType := make(map[reflect.Type][]requiredJSONField)
	if err := collectMissingRequiredJSONMembers(document, rootType, "$", &missing, fieldsByType); err != nil {
		return fmt.Errorf("decode snapshot required properties: %w", err)
	}
	if len(missing) != 0 {
		return fmt.Errorf(
			"decode snapshot: missing required JSON properties: %s",
			strings.Join(missing, ", "),
		)
	}
	return nil
}

func collectMissingRequiredJSONMembers(
	value any,
	typ reflect.Type,
	path string,
	missing *[]string,
	fieldsByType map[reflect.Type][]requiredJSONField,
) error {
	if typ == nil {
		return fmt.Errorf("%s has no Go type", path)
	}
	if fieldsByType == nil {
		fieldsByType = make(map[reflect.Type][]requiredJSONField)
	}
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if value == nil {
		return fmt.Errorf("%s must not be null", path)
	}

	switch typ.Kind() {
	case reflect.Struct:
		object, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("%s must be a JSON object", path)
		}
		for _, field := range requiredJSONFields(typ, fieldsByType) {
			fieldPath := path + "." + field.name
			child, present := object[field.name]
			if !present {
				if field.required {
					*missing = append(*missing, fieldPath)
				}
				continue
			}
			if err := collectMissingRequiredJSONMembers(child, field.typ, fieldPath, missing, fieldsByType); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		array, ok := value.([]any)
		if !ok {
			return fmt.Errorf("%s must be a JSON array", path)
		}
		for index, child := range array {
			childPath := fmt.Sprintf("%s[%d]", path, index)
			if err := collectMissingRequiredJSONMembers(child, typ.Elem(), childPath, missing, fieldsByType); err != nil {
				return err
			}
		}
	}
	return nil
}

func requiredJSONFields(
	typ reflect.Type,
	fieldsByType map[reflect.Type][]requiredJSONField,
) []requiredJSONField {
	if fields, ok := fieldsByType[typ]; ok {
		return fields
	}
	fields := make([]requiredJSONField, 0, typ.NumField())
	for index := 0; index < typ.NumField(); index++ {
		field := typ.Field(index)
		if !field.IsExported() {
			continue
		}
		name, required, included := requiredJSONFieldTag(field)
		if !included {
			continue
		}
		fields = append(fields, requiredJSONField{name: name, typ: field.Type, required: required})
	}
	fieldsByType[typ] = fields
	return fields
}

func requiredJSONFieldTag(field reflect.StructField) (name string, required bool, included bool) {
	tag, tagged := field.Tag.Lookup("json")
	if !tagged {
		return field.Name, true, true
	}
	parts := strings.Split(tag, ",")
	if parts[0] == "-" {
		return "", false, false
	}
	name = parts[0]
	if name == "" {
		name = field.Name
	}
	required = true
	for _, option := range parts[1:] {
		if option == "omitempty" {
			required = false
			break
		}
	}
	return name, required, true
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

type snapshotWithoutDigest v1alpha1.WorkloadSnapshot

type digestlessSnapshot struct {
	snapshotWithoutDigest
	Digest string `json:"digest,omitempty"`
}

func canonicalBytesWithoutDigest(in v1alpha1.WorkloadSnapshot) ([]byte, error) {
	payload := digestlessSnapshot{snapshotWithoutDigest: snapshotWithoutDigest(in)}
	data, err := encodeJSON(payload, "", MaxSize+1)
	if err != nil {
		return nil, fmt.Errorf("encode canonical snapshot: %w", err)
	}
	data = bytes.TrimSuffix(data, []byte{'\n'})
	if len(data) > MaxSize {
		return nil, ErrTooLarge
	}
	return data, nil
}

type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (buffer *limitedBuffer) Write(data []byte) (int, error) {
	if len(data) > buffer.limit-buffer.Len() {
		return 0, ErrTooLarge
	}
	return buffer.Buffer.Write(data)
}

func encodeJSON(value any, indent string, limit int) ([]byte, error) {
	if limit < 0 {
		return nil, ErrTooLarge
	}
	buffer := &limitedBuffer{limit: limit}
	encoder := json.NewEncoder(buffer)
	encoder.SetEscapeHTML(false)
	if indent != "" {
		encoder.SetIndent("", indent)
	}
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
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
