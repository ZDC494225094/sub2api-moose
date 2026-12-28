package iqmonitor

import (
	"bytes"
	"errors"
	"image/png"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	resvg "github.com/boolean-maybe/go-resvg"
	"golang.org/x/net/html"
)

// The renderer only sees an inline SVG, with no browser, scripts, file system
// or network. Keep both raster dimensions bounded even for hostile viewBoxes.
const (
	maxDrawingBytes = 1 << 20
	maxSVGElements  = 10000
	maxDrawingSide  = 896
)

var pathNumber = regexp.MustCompile(`[-+]?(?:[0-9]*\.)?[0-9]+(?:[eE][-+]?[0-9]+)?`)

// JudgeDrawing is the local structural gate. A candidate still needs a
// positive visual verdict against the round topic before it can pass.
func JudgeDrawing(reply string, truncated bool) (bool, string) {
	_, check := inspectDrawing(reply, truncated)
	return check.Verdict == "", check.Reason
}

func inspectDrawing(reply string, truncated bool) (*html.Node, DrawingCheck) {
	if truncated {
		return nil, DrawingCheck{Verdict: StatusFail, Reason: "回复被截断，画作未完成"}
	}
	if strings.TrimSpace(reply) == "" {
		return nil, DrawingCheck{Verdict: StatusFail, Reason: "空回复"}
	}
	if len(reply) > maxDrawingBytes {
		return nil, DrawingCheck{Verdict: StatusUnverified, Reason: "画作超出本地渲染大小限制"}
	}
	doc := PreviewHTML(reply)
	if doc == "" {
		return nil, DrawingCheck{Verdict: StatusFail, Reason: "回复中没有 SVG（可能拒答）"}
	}
	tree, err := html.Parse(strings.NewReader(doc))
	if err != nil {
		return nil, DrawingCheck{Verdict: StatusUnverified, Reason: "画作解析失败"}
	}
	var root *html.Node
	var styles []*html.Node
	count := 0
	for n := range tree.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		count++
		if count > maxSVGElements {
			return nil, DrawingCheck{Verdict: StatusUnverified, Reason: "画作超出本地渲染元素限制"}
		}
		switch n.Data {
		case "svg":
			if n.Parent.Namespace == "svg" {
				continue
			}
			if root != nil {
				return nil, DrawingCheck{Verdict: StatusUnverified, Reason: "多个独立 SVG，无法确认主画面"}
			}
			root = n
		case "style":
			if n.Namespace != "svg" {
				styles = append(styles, n)
			}
		case "script", "foreignObject", "image", "feImage", "canvas", "iframe", "object":
			return nil, DrawingCheck{Verdict: StatusUnverified, Reason: "画作包含静态 SVG 无法核对的内容"}
		case "use":
			if !strings.HasPrefix(svgAttr(n, "href"), "#") {
				return nil, DrawingCheck{Verdict: StatusUnverified, Reason: "画作使用了无法核对的外部引用"}
			}
		}
	}
	if root == nil {
		return nil, DrawingCheck{Verdict: StatusFail, Reason: "回复中没有可用的内联 SVG"}
	}
	if !completeSVG(doc) {
		return nil, DrawingCheck{Verdict: VerdictDegraded, Reason: "画作结构残缺，SVG 标签未完整闭合"}
	}
	// Preserve styles emitted in the HTML head. Rendering the DOM also
	// normalizes inline SVG casing and HTML-style unquoted attributes.
	first := root.FirstChild
	for _, style := range styles {
		style.Parent.RemoveChild(style)
		style.Namespace = "svg"
		root.InsertBefore(style, first)
	}
	if !hasDrawingStructure(root) {
		return nil, DrawingCheck{Verdict: VerdictDegraded, Reason: "画面为空、仅有文字或单个简单图形，缺少完整主体结构"}
	}
	return root, DrawingCheck{}
}

// html.Parse repairs incomplete markup. Validate the SVG tokens first, so
// a closing tag inside a comment or a nested SVG cannot hide a partial reply.
func completeSVG(doc string) bool {
	z := html.NewTokenizer(strings.NewReader(doc))
	var stack []string
	found := false
	for {
		kind := z.Next()
		switch kind {
		case html.ErrorToken:
			return z.Err() == io.EOF && found && len(stack) == 0
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			raw, _ := z.TagName()
			name := string(raw)
			if len(stack) == 0 && name != "svg" {
				continue
			}
			found = true
			if kind == html.StartTagToken {
				stack = append(stack, name)
			} else if kind == html.EndTagToken {
				if len(stack) == 0 || stack[len(stack)-1] != name {
					return false
				}
				stack = stack[:len(stack)-1]
			}
		}
	}
}

func svgAttr(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return strings.TrimSpace(attr.Val)
		}
	}
	return ""
}

// Do not infer quality from bytes, paths or token counts. Only reject
// unmistakable placeholders here. A detailed silhouette can be one path,
// and a single <use> can instantiate an entire scene.
func hasDrawingStructure(root *html.Node) bool {
	shapes := 0
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type != html.ElementNode || shapes >= 2 {
			return
		}
		switch n.Data {
		case "defs", "symbol", "clipPath", "mask", "pattern", "marker", "filter", "metadata", "title", "desc":
			return
		case "use":
			shapes += 2
		case "path", "polygon", "polyline":
			data := svgAttr(n, "points")
			if n.Data == "path" {
				data = svgAttr(n, "d")
			}
			numbers := pathNumber.FindAllStringIndex(data, 16)
			if len(numbers) >= 16 {
				shapes += 2
			} else if len(numbers) >= 4 {
				shapes++
			}
		case "circle", "ellipse", "rect", "line":
			if zeroSize(n) {
				return
			}
			shapes++
		}
		// One shape can be painted with a complete scene via a pattern,
		// mask or clip path. Let the rendered image settle those cases.
		for _, a := range n.Attr {
			if strings.Contains(a.Val, "url(") {
				shapes += 2
				return
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(root)
	return shapes >= 2
}

func zeroSize(n *html.Node) bool {
	if n.FirstChild != nil || svgAttr(n, "style") != "" || svgAttr(n, "class") != "" {
		return false
	}
	for _, a := range n.Attr {
		if (n.Data == "rect" && (a.Key == "width" || a.Key == "height")) ||
			(n.Data == "circle" && a.Key == "r") || (n.Data == "ellipse" && (a.Key == "rx" || a.Key == "ry")) {
			if value, err := strconv.ParseFloat(strings.TrimRight(a.Val, "%px"), 64); err == nil && value <= 0 {
				return true
			}
		}
	}
	return false
}

func drawingSize(root *html.Node) (int, int) {
	parts := strings.Fields(strings.ReplaceAll(svgAttr(root, "viewBox"), ",", " "))
	w, h := svgAttr(root, "width"), svgAttr(root, "height")
	if len(parts) == 4 {
		w, h = parts[2], parts[3]
	}
	width, _ := strconv.ParseFloat(strings.TrimSuffix(w, "px"), 64)
	height, _ := strconv.ParseFloat(strings.TrimSuffix(h, "px"), 64)
	ratio := width / height
	if width <= 0 || height <= 0 || math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		ratio = 1.6
	}
	if ratio >= 1 {
		return maxDrawingSide, max(1, int(math.Round(maxDrawingSide/ratio)))
	}
	return max(1, int(math.Round(maxDrawingSide*ratio))), maxDrawingSide
}

func renderDrawing(root *html.Node) ([]byte, error) {
	if svgAttr(root, "xmlns") == "" {
		root.Attr = append(root.Attr, html.Attribute{Key: "xmlns", Val: "http://www.w3.org/2000/svg"})
	}
	// Inline HTML resolves xlink:href on its own. The standalone SVG sent
	// to the renderer needs an explicit namespace to paint those parts.
	if svgAttr(root, "xlink") == "" {
		root.Attr = append(root.Attr, html.Attribute{Namespace: "xmlns", Key: "xlink", Val: "http://www.w3.org/1999/xlink"})
	}
	var svg bytes.Buffer
	if err := html.Render(&svg, root); err != nil {
		return nil, err
	}
	// New reuses the compiled module. Closing each instance releases the
	// scratch memory of a complex drawing instead of retaining it between rounds.
	renderer, err := resvg.New()
	if err != nil {
		return nil, err
	}
	defer renderer.Close()
	w, h := drawingSize(root)
	if w < 32 || h < 32 {
		return nil, errors.New("画面尺寸不足以判定")
	}
	frame, err := renderer.Render(svg.Bytes(), resvg.RenderOptions{Width: w, Height: h})
	if err != nil {
		return nil, err
	}
	// A CSS/SMIL reveal can start on a blank frame. Don't penalize an
	// account when a static render gives the judge nothing to inspect.
	if frame.Bounds().Empty() {
		return nil, errors.New("画面尺寸不足以判定")
	}
	first := frame.At(0, 0)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if frame.At(x, y) != first {
				var data bytes.Buffer
				if err := png.Encode(&data, frame); err != nil {
					return nil, err
				}
				return data.Bytes(), nil
			}
		}
	}
	return nil, errors.New("静态画面为空或纯色")
}
