package server

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type decodeTarget struct {
	Foo string `json:"foo"`
}

// helper: build a request with a body string.
func newJSONReq(body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}

// TestDecodeJSONLimited_AcceptsValidJSON — happy path.
func TestDecodeJSONLimited_AcceptsValidJSON(t *testing.T) {
	t.Parallel()
	var got decodeTarget
	require.NoError(t, decodeJSONLimited(newJSONReq(`{"foo":"bar"}`), &got, 1024))
	require.Equal(t, "bar", got.Foo)
}

// TestDecodeJSONLimited_RejectsBodyOverCap is the P2 regression. The
// previous io.LimitReader pattern silently accepted a small valid
// JSON followed by many bytes of trailing whitespace because the
// decoder stopped at the close brace and the trailing data was
// drained by net/http. http.MaxBytesReader rejects the read past the
// cap and we surface ErrBodyTooLarge.
func TestDecodeJSONLimited_RejectsBodyOverCap(t *testing.T) {
	t.Parallel()

	// 64-byte cap. Body is `{"foo":"bar"}` (13 bytes) + 200 bytes
	// of trailing whitespace = well over the cap.
	body := `{"foo":"bar"}` + strings.Repeat(" ", 200)
	require.Greater(t, len(body), 64, "test fixture must exceed the cap")

	var got decodeTarget
	err := decodeJSONLimited(newJSONReq(body), &got, 64)
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrBodyTooLarge),
		"trailing whitespace past the cap must surface as ErrBodyTooLarge, got: %v", err)
}

// TestDecodeJSONLimited_RejectsHugePayload — the obvious case.
func TestDecodeJSONLimited_RejectsHugePayload(t *testing.T) {
	t.Parallel()

	// One huge field value, way past 1KB.
	body := `{"foo":"` + strings.Repeat("a", 8000) + `"}`
	var got decodeTarget
	err := decodeJSONLimited(newJSONReq(body), &got, 1024)
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrBodyTooLarge))
}

// TestDecodeJSONLimited_RejectsTrailingJSONValue — second JSON value
// past the first must be rejected (not as too-large, just as malformed).
func TestDecodeJSONLimited_RejectsTrailingJSONValue(t *testing.T) {
	t.Parallel()
	var got decodeTarget
	err := decodeJSONLimited(newJSONReq(`{"foo":"bar"}{}`), &got, 1024)
	require.Error(t, err)
	require.False(t, errors.Is(err, ErrBodyTooLarge),
		"trailing JSON value isn't a size issue; should be a plain decode error")
}

// TestDecodeJSONLimited_AllowsTrailingWhitespaceWithinCap — a small
// amount of trailing whitespace is harmless and shouldn't trip the
// cap.
func TestDecodeJSONLimited_AllowsTrailingWhitespaceWithinCap(t *testing.T) {
	t.Parallel()
	var got decodeTarget
	err := decodeJSONLimited(newJSONReq(`{"foo":"bar"}   `+"\n"), &got, 1024)
	require.NoError(t, err)
	require.Equal(t, "bar", got.Foo)
}

// TestWriteDecodeError_MapsToCorrectStatus locks the 413 vs 400 split.
func TestWriteDecodeError_MapsToCorrectStatus(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	writeDecodeError(rec, ErrBodyTooLarge)
	require.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	require.Contains(t, rec.Body.String(), `"code":"body_too_large"`)

	rec = httptest.NewRecorder()
	writeDecodeError(rec, errors.New("some other parse error"))
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), `"code":"invalid_input"`)
}

// Ensure bytes.Reader is imported in case future tests use it.
var _ = bytes.NewReader
