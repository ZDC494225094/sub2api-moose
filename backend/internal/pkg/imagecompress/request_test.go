package imagecompress

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"golang.org/x/image/webp"
)

func samplePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 240, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 240; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(x), B: uint8(x), A: uint8(y + 96)})
		}
	}
	var data bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	require.NoError(t, enc.Encode(&data, img))
	return data.Bytes()
}

func TestGatewayImageFormats(t *testing.T) {
	original := samplePNG(t)
	encoded := base64.StdEncoding.EncodeToString(original)
	for _, tc := range []struct{ name, field, path, media string }{
		{"chat", `"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,@","detail":"high"}}]}]`, "messages.0.content.0.image_url.url", ""},
		{"responses", `"input":[{"role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,@"}]}]`, "input.0.content.0.image_url", ""},
		{"claude", `"messages":[{"content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"@"}}]}]`, "messages.0.content.0.source.data", "messages.0.content.0.source.media_type"},
		{"gemini", `"contents":[{"parts":[{"inlineData":{"data":"@","mimeType":"image/png"}}]}]`, "contents.0.parts.0.inlineData.data", "contents.0.parts.0.inlineData.mimeType"},
		{"image edit", `"images":[{"image_url":"data:image/png;base64,@"}]`, "images.0.image_url", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"seed":123456789123456789, "stream":true,` + strings.ReplaceAll(tc.field, "@", encoded) + `,"prompt":"original"}`)
			require.True(t, Eligible(body, "application/json"))
			out, records := Rewrite(context.Background(), body, "application/json", 64<<10, false)
			require.Len(t, records, 1)
			require.Equal(t, "compressed", records[0].Status)
			require.Less(t, len(out), len(body))
			require.True(t, gjson.ValidBytes(out))
			token := gjson.GetBytes(out, tc.path)
			if tc.media != "" {
				require.Equal(t, "image/webp", gjson.GetBytes(out, tc.media).Str)
			} else {
				require.True(t, strings.HasPrefix(token.Str, "data:image/webp;base64,"))
			}
			data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(token.Str, "data:image/webp;base64,"))
			require.NoError(t, err)
			decoded, err := webp.Decode(bytes.NewReader(data))
			require.NoError(t, err)
			require.Equal(t, image.Rect(0, 0, 240, 160), decoded.Bounds())
			_, _, _, a := decoded.At(100, 25).RGBA()
			require.EqualValues(t, 121*257, a)
			require.True(t, bytes.HasPrefix(out, []byte(`{"seed":123456789123456789, "stream":true,`)))
			require.Equal(t, "original", gjson.GetBytes(out, "prompt").Str)
		})
	}
}

func TestGatewayImageMultipart(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("model", "test"))
	data := samplePNG(t)
	for _, name := range []string{"image[]", "mask"} {
		p, err := writer.CreateFormFile(name, "test.png")
		require.NoError(t, err)
		_, err = p.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	output, records := Rewrite(context.Background(), body.Bytes(), writer.FormDataContentType(), 0, false)
	require.Len(t, records, 1)
	form, err := multipart.NewReader(bytes.NewReader(output), writer.Boundary()).ReadForm(1 << 20)
	require.NoError(t, err)
	defer form.RemoveAll()
	require.Equal(t, "test", form.Value["model"][0])
	require.Equal(t, "test.webp", form.File["image[]"][0].Filename)
	require.Equal(t, "image/webp", form.File["image[]"][0].Header.Get("Content-Type"))
	mask, err := form.File["mask"][0].Open()
	require.NoError(t, err)
	defer mask.Close()
	got, err := io.ReadAll(mask)
	require.NoError(t, err)
	require.Equal(t, data, got)
}

func TestGatewayImagePreservesOriginal(t *testing.T) {
	for _, body := range []string{
		`{"text":"data:image/jpeg;base64,abcd","input":[{"type":"input_image","image_url":"https://example.org/image.png"}]}`,
		`{"image":"data:image/jpeg;base64,abcd"}`,
		`{"input":[{"type":"input_image","image_url":"data:image/png;base64,??"}]}`,
	} {
		out, _ := Rewrite(context.Background(), []byte(body), "application/json", 0, false)
		require.Equal(t, body, string(out))
	}
}
