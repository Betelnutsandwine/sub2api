package finance

import (
	"encoding/binary"
	"mime/multipart"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInspectEvidenceValidatesExtensionAndFileSignature(t *testing.T) {
	isoImage := func(major string, compatible ...string) []byte {
		data := make([]byte, 16+4*len(compatible))
		binary.BigEndian.PutUint32(data[:4], uint32(len(data)))
		copy(data[4:8], "ftyp")
		copy(data[8:12], major)
		for index, brand := range compatible {
			copy(data[16+index*4:], brand)
		}
		return data
	}
	tests := []struct {
		name, filename, mediaType string
		data                      []byte
	}{
		{name: "jpeg with mismatched extension", filename: "proof.png", mediaType: "image/jpeg", data: append([]byte("\xff\xd8\xff"), make([]byte, 520)...)},
		{name: "png", filename: "proof.png", mediaType: "image/png", data: append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 520)...)},
		{name: "gif", filename: "proof.gif", mediaType: "image/gif", data: append([]byte("GIF89a"), make([]byte, 520)...)},
		{name: "webp", filename: "proof.webp", mediaType: "image/webp", data: append([]byte("RIFF\x00\x00\x00\x00WEBPVP"), make([]byte, 520)...)},
		{name: "bmp", filename: "proof.bmp", mediaType: "image/bmp", data: append([]byte("BM"), make([]byte, 520)...)},
		{name: "little endian tiff", filename: "proof.tif", mediaType: "image/tiff", data: []byte("II\x2a\x00payload")},
		{name: "big endian tiff", filename: "proof.tiff", mediaType: "image/tiff", data: []byte("MM\x00\x2apayload")},
		{name: "avif", filename: "proof.avif", mediaType: "image/avif", data: isoImage("mif1", "avif")},
		{name: "heic", filename: "proof.heic", mediaType: "image/heic", data: isoImage("heic", "mif1")},
		{name: "heif", filename: "proof.heif", mediaType: "image/heif", data: isoImage("mif1")},
		{name: "pdf", filename: "proof.pdf", mediaType: "application/pdf", data: append([]byte("%PDF-1.7\n"), make([]byte, 520)...)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mediaType, err := inspectEvidence(&multipart.FileHeader{Filename: test.filename}, test.data)
			require.NoError(t, err)
			require.Equal(t, test.mediaType, mediaType)
		})
	}

	_, err := inspectEvidence(&multipart.FileHeader{Filename: "proof.svg"}, []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`))
	require.ErrorIs(t, err, ErrEvidenceInvalid)
	_, err = inspectEvidence(&multipart.FileHeader{Filename: "proof.pdf"}, []byte("not a pdf"))
	require.ErrorIs(t, err, ErrEvidenceInvalid)
}

func TestNormalizedEvidenceNameMatchesDetectedMediaType(t *testing.T) {
	require.Equal(t, "【哲风壁纸】人像-光影-写真.jpg", normalizedEvidenceName("【哲风壁纸】人像-光影-写真.png", "image/jpeg"))
	require.Equal(t, "proof.tiff", normalizedEvidenceName("proof.tif", "image/tiff"))
	require.Equal(t, "evidence.webp", normalizedEvidenceName(".webp", "image/webp"))
}
