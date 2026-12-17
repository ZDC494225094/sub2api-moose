package imagecompress

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/imagemime"
	"github.com/tidwall/gjson"
)

// Eligible avoids a settings or history lookup on ordinary text requests.
func Eligible(body []byte, contentType string) bool {
	if len(body) == 0 || len(body) > maxBodyBytes {
		return false
	}
	return bytes.Contains(body, []byte("data:image")) ||
		bytes.Contains(body, []byte("\"inlineData\"")) || bytes.Contains(body, []byte("\"inline_data\"")) ||
		bytes.Contains(body, []byte("\"base64\"")) || strings.HasPrefix(strings.ToLower(contentType), "multipart/form-data")
}

// Rewrite returns the same slice if nothing changes. The caller retains the
// HTTP budget reservation for a replacement until the handler completes.
func Rewrite(ctx context.Context, body []byte, contentType string, minBytes int, prepared bool) ([]byte, []Result) {
	if ctx.Err() != nil || len(body) > maxBodyBytes {
		return body, nil
	}
	scope, release := httputil.WithRequestBodyMemoryScope(ctx)
	defer release()
	if httputil.ReserveRequestBodyMemory(scope, 4*int64(len(body))) != nil {
		return body, nil
	}
	b := batch{ctx: scope, minBytes: minBytes, prepared: prepared, deadline: time.Now().Add(2 * time.Second)}
	var next []byte
	if strings.HasPrefix(strings.ToLower(contentType), "multipart/form-data") {
		next = b.multipart(body, contentType)
	} else if json.Valid(body) {
		next = b.json(body)
	}
	if next == nil {
		return body, b.results
	}
	if len(next) >= len(body) || httputil.ReserveRequestBodyMemory(ctx, int64(len(next))) != nil {
		return body, nil
	}
	return next, b.results
}

type replacement struct {
	start, end int
	value      string
}

// Edit only typed input fields. Prompt strings, provider-specific parameters,
// unknown fields, exact numbers, signatures, and tool definitions stay intact.
func (b *batch) json(body []byte) []byte {
	root := gjson.ParseBytes(body)
	var edits []replacement
	replace := func(token gjson.Result, value string) {
		edits = append(edits, replacement{token.Index, token.Index + len(token.Raw), value})
	}
	imageValue := func(token, media gjson.Result) {
		if token.Type != gjson.String || len(b.results) >= maxImages {
			return
		}
		encoded := token.Str
		kind := media.Str
		if !media.Exists() {
			header, rest, ok := strings.Cut(encoded, ",")
			if !ok || !strings.HasPrefix(header, "data:image/") || !strings.HasSuffix(header, ";base64") {
				return
			}
			kind = strings.TrimSuffix(header[5:], ";base64")
			encoded = rest
		}
		kind = imagemime.Normalize(kind)
		if !strings.HasPrefix(kind, "image/") || len(encoded) > base64.StdEncoding.EncodedLen(maxFileBytes) {
			return
		}
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(data) == 0 {
			return
		}
		// Only recognized types can be stored in history.
		if kind != "image/jpeg" && kind != "image/png" && kind != "image/webp" && kind != "image/gif" {
			return
		}
		converted := b.convert(data, kind)
		if converted == nil {
			return
		}
		value := base64.StdEncoding.EncodeToString(converted)
		if media.Exists() {
			replace(media, `"image/webp"`)
		} else {
			value = "data:image/webp;base64," + value
		}
		replace(token, `"`+value+`"`)
	}
	url := func(item gjson.Result) {
		if item.IsObject() {
			if field := item.Get("image_url"); field.Exists() {
				item = field
			}
			if item.IsObject() {
				item = item.Get("url")
			}
		}
		imageValue(item, gjson.Result{})
	}
	var part func(gjson.Result, int)
	part = func(item gjson.Result, depth int) {
		if depth > 5 || !item.IsObject() || len(b.results) >= maxImages {
			return
		}
		switch item.Get("type").Str {
		case "image_url", "input_image":
			url(item.Get("image_url"))
		case "image":
			source := item.Get("source")
			if source.Get("type").Str == "base64" {
				imageValue(source.Get("data"), source.Get("media_type"))
			}
		}
		for _, key := range []string{"inlineData", "inline_data"} {
			if inline := item.Get(key); inline.IsObject() {
				media := inline.Get("mimeType")
				if !media.Exists() {
					media = inline.Get("mime_type")
				}
				imageValue(inline.Get("data"), media)
			}
		}
		for _, key := range []string{"content", "parts"} {
			if children := item.Get(key); children.IsArray() {
				children.ForEach(func(_, child gjson.Result) bool { part(child, depth+1); return len(b.results) < maxImages })
			}
		}
	}
	for _, key := range []string{"messages", "input", "contents", "response.input"} {
		if list := root.Get(key); list.IsArray() {
			list.ForEach(func(_, item gjson.Result) bool { part(item, 0); return len(b.results) < maxImages })
		}
	}
	for _, key := range []string{"image", "images", "image_url", "input_image", "reference_image", "reference_images"} {
		field := root.Get(key)
		if field.IsArray() {
			field.ForEach(func(_, item gjson.Result) bool { url(item); return len(b.results) < maxImages })
		} else {
			url(field)
		}
	}
	if len(edits) == 0 {
		return nil
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	out := make([]byte, 0, len(body))
	cursor := 0
	for _, edit := range edits {
		if edit.start < cursor || edit.end > len(body) || body[edit.start] != '"' || body[edit.end-1] != '"' {
			b.results = nil
			return nil
		}
		out = append(out, body[cursor:edit.start]...)
		out = append(out, edit.value...)
		cursor = edit.end
	}
	return append(out, body[cursor:]...)
}

func (b *batch) multipart(body []byte, contentType string) []byte {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil || params["boundary"] == "" {
		return nil
	}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if writer.SetBoundary(params["boundary"]) != nil {
		return nil
	}
	changed := false
	success := false
	defer func() {
		if !success {
			b.results = nil
		}
	}()
	for index := 0; index < 256; index++ {
		p, err := reader.NextRawPart()
		if err == io.EOF {
			if writer.Close() != nil {
				return nil
			}
			success = true
			if !changed {
				return nil
			}
			return buf.Bytes()
		}
		if err != nil {
			return nil
		}
		name := p.FormName()
		isImage := name == "image" || name == "images" || strings.HasPrefix(name, "image[") || name == "reference_image" || name == "input_image"
		var source io.Reader = p
		if isImage && p.FileName() != "" && len(b.results) < maxImages && p.Header.Get("Content-Transfer-Encoding") == "" {
			raw, err := io.ReadAll(p)
			if err != nil {
				return nil
			}
			source = bytes.NewReader(raw)
			if kind := imagemime.Sniff(raw); kind != "" {
				if encoded := b.convert(raw, kind); encoded != nil {
					filename := p.FileName()
					if dot := strings.LastIndexByte(filename, '.'); dot > 0 {
						filename = filename[:dot]
					}
					p.Header.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": name, "filename": filename + ".webp"}))
					p.Header.Set("Content-Type", "image/webp")
					p.Header.Del("Content-Length")
					source = bytes.NewReader(encoded)
					changed = true
				}
			}
		}
		dst, err := writer.CreatePart(p.Header)
		if err != nil {
			return nil
		}
		if _, err = io.Copy(dst, source); err != nil {
			return nil
		}
	}
	return nil
}
