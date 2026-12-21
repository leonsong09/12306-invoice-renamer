package pdftext

import (
	"bytes"
	"encoding/hex"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ExtractLines 从 PDF 中抽取文本行（按页面、按 Y 坐标聚行、行内按 X 排序）。
// 返回的每种错误都对应明确的失败原因，调用方不得用空结果拼文件名。
func ExtractLines(pdfBytes []byte) ([]string, error) {
	store, err := ParseStore(pdfBytes)
	if err != nil {
		return nil, err
	}
	pages := store.orderedPages()
	var allLines []string
	sawUnmapped := false
	for _, page := range pages {
		res := store.pageResources(page)
		fonts := store.loadFonts(res)
		xobjs := store.loadXObjects(res)
		content := store.pageContent(page)
		if len(content) == 0 {
			continue
		}
		ip := &interp{
			store:    store,
			fonts:    fonts,
			xobjects: xobjs,
		}
		ip.run(content, 0)
		if ip.unmapped {
			sawUnmapped = true
		}
		allLines = append(allLines, clusterLines(ip.spans, 2.5)...)
	}
	if len(allLines) == 0 {
		if sawUnmapped {
			return nil, ErrUnsupportedFontEncode
		}
		return nil, ErrNoExtractableText
	}
	return allLines, nil
}

func (s *Store) orderedPages() []*Obj {
	var out []*Obj
	var catalog *Obj
	for _, o := range s.All() {
		if strings.EqualFold(keyName(o.Dict, "/Type"), "Catalog") {
			catalog = o
			break
		}
	}
	if catalog != nil {
		if root, ok := keyRef(catalog.Dict, "/Pages"); ok {
			seen := make(map[int]bool)
			s.walkPages(root, 0, &out, seen)
		}
	}
	if len(out) > 0 {
		return out
	}
	// 回退：按对象号收集 /Type /Page
	for _, o := range s.All() {
		if strings.EqualFold(keyName(o.Dict, "/Type"), "Page") {
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Num < out[j].Num })
	return out
}

func (s *Store) walkPages(num, depth int, out *[]*Obj, seen map[int]bool) {
	if depth > 32 || seen[num] {
		return
	}
	seen[num] = true
	o := s.Get(num)
	if o == nil {
		return
	}
	typ := strings.ToLower(keyName(o.Dict, "/Type"))
	if typ == "page" {
		*out = append(*out, o)
		return
	}
	for _, k := range keyRefs(o.Dict, "/Kids") {
		s.walkPages(k, depth+1, out, seen)
	}
}

func (s *Store) pageResources(page *Obj) []byte {
	d := page.Dict
	for i := 0; i < 32; i++ {
		if r := s.keyDict(d, "/Resources"); r != nil {
			return r
		}
		pn, ok := keyRef(d, "/Parent")
		if !ok {
			break
		}
		parent := s.Get(pn)
		if parent == nil {
			break
		}
		d = parent.Dict
	}
	return nil
}

func (s *Store) pageContent(page *Obj) []byte {
	refs := keyRefs(page.Dict, "/Contents")
	if len(refs) == 0 {
		return nil
	}
	var buf bytes.Buffer
	for _, r := range refs {
		o := s.Get(r)
		if o == nil || !o.HasStream {
			continue
		}
		b, err := s.StreamBytes(o)
		if err != nil {
			continue
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	return buf.Bytes()
}

func dictEntries(d []byte) [][2][]byte {
	if len(d) >= 2 && d[0] == '<' && d[1] == '<' {
		if len(d) >= 4 && d[len(d)-2] == '>' && d[len(d)-1] == '>' {
			d = d[2 : len(d)-2]
		} else {
			d = d[2:]
		}
	}
	toks := splitTopLevel(d)
	var out [][2][]byte
	for i := 0; i+1 < len(toks); i += 2 {
		if len(toks[i]) > 0 && toks[i][0] == '/' {
			out = append(out, [2][]byte{toks[i], toks[i+1]})
		} else {
			i--
		}
	}
	return out
}

func (s *Store) loadFonts(res []byte) map[string]*fontDec {
	out := make(map[string]*fontDec)
	if res == nil {
		return out
	}
	fd := s.keyDict(res, "/Font")
	if fd == nil {
		return out
	}
	for _, kv := range dictEntries(fd) {
		name := strings.TrimPrefix(string(kv[0]), "/")
		fontObj := s.resolveObj(kv[1])
		if fontObj == nil {
			continue
		}
		out[name] = buildFontDec(s, fontObj)
	}
	return out
}

func (s *Store) loadXObjects(res []byte) map[string]*Obj {
	out := make(map[string]*Obj)
	if res == nil {
		return out
	}
	xd := s.keyDict(res, "/XObject")
	if xd == nil {
		return out
	}
	for _, kv := range dictEntries(xd) {
		name := strings.TrimPrefix(string(kv[0]), "/")
		if o := s.resolveObj(kv[1]); o != nil {
			out[name] = o
		}
	}
	return out
}

func (s *Store) resolveObj(v []byte) *Obj {
	if len(v) == 0 {
		return nil
	}
	if v[0] == '<' && len(v) >= 2 && v[1] == '<' {
		return &Obj{Dict: v}
	}
	if n, ok := parseRef(v); ok {
		return s.Get(n)
	}
	return nil
}

type fontDec struct {
	cm          *cmap
	codeLen     int
	directUTF16 bool
	latin1      bool
	unknown     bool
}

func (fd *fontDec) decode(b []byte) (string, bool) {
	if fd.cm != nil {
		return fd.cm.decode(b)
	}
	if fd.directUTF16 {
		return decodeBytes16BE(b), false
	}
	if fd.latin1 {
		var sb strings.Builder
		for _, c := range b {
			sb.WriteRune(rune(c))
		}
		return sb.String(), false
	}
	return "", true
}

func buildFontDec(store *Store, obj *Obj) *fontDec {
	fd := &fontDec{}
	d := obj.Dict
	if n, ok := keyRef(d, "/ToUnicode"); ok {
		if o := store.Get(n); o != nil && o.HasStream {
			if data, err := store.StreamBytes(o); err == nil {
				fd.cm = parseCMap(data)
				fd.codeLen = fd.cm.codeLen
			}
		}
	}
	subtype := keyName(d, "/Subtype")
	enc := keyName(d, "/Encoding")
	encUpper := strings.ToUpper(enc)
	if fd.cm != nil {
		return fd
	}
	if strings.Contains(encUpper, "UCS2") || strings.Contains(encUpper, "UTF16") {
		fd.directUTF16 = true
		return fd
	}
	if strings.EqualFold(subtype, "Type0") {
		fd.unknown = true
		return fd
	}
	fd.latin1 = true
	return fd
}

// ---- 内容流词法 ----

type tkKind int

const (
	tkNum tkKind = iota
	tkStr
	tkName
	tkOp
	tkArrStart
	tkArrEnd
	tkDictStart
	tkDictEnd
)

type token struct {
	kind tkKind
	num  float64
	raw  []byte
}

func lexContent(b []byte) []token {
	var out []token
	i := 0
	for i < len(b) {
		c := b[i]
		if isPDFSpace(c) {
			i++
			continue
		}
		if c == '%' {
			for i < len(b) && b[i] != '\n' && b[i] != '\r' {
				i++
			}
			continue
		}
		switch c {
		case '(':
			end := matchLiteral(b, i)
			if end < 0 {
				return out
			}
			out = append(out, token{kind: tkStr, raw: decodeLiteral(b[i+1 : end-1])})
			i = end
		case '<':
			if i+1 < len(b) && b[i+1] == '<' {
				out = append(out, token{kind: tkDictStart})
				i += 2
				continue
			}
			end := matchHex(b, i)
			if end < 0 {
				return out
			}
			out = append(out, token{kind: tkStr, raw: decodeHexString(b[i+1 : end-1])})
			i = end
		case '>':
			if i+1 < len(b) && b[i+1] == '>' {
				out = append(out, token{kind: tkDictEnd})
				i += 2
				continue
			}
			i++
		case '[':
			out = append(out, token{kind: tkArrStart})
			i++
		case ']':
			out = append(out, token{kind: tkArrEnd})
			i++
		case '/':
			j := i + 1
			for j < len(b) && !isPDFDelim(b[j]) {
				j++
			}
			out = append(out, token{kind: tkName, raw: b[i+1 : j]})
			i = j
		case '{', '}':
			i++
		default:
			j := i
			for j < len(b) && !isPDFDelim(b[j]) {
				j++
			}
			word := string(b[i:j])
			if f, err := strconv.ParseFloat(word, 64); err == nil {
				out = append(out, token{kind: tkNum, num: f})
			} else {
				out = append(out, token{kind: tkOp, raw: b[i:j]})
			}
			i = j
		}
	}
	return out
}

func decodeLiteral(b []byte) []byte {
	var out []byte
	for i := 0; i < len(b); i++ {
		c := b[i]
		if c != '\\' {
			out = append(out, c)
			continue
		}
		i++
		if i >= len(b) {
			break
		}
		switch b[i] {
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case '(', ')', '\\':
			out = append(out, b[i])
		case '\r':
			if i+1 < len(b) && b[i+1] == '\n' {
				i++
			}
		case '\n':
			// 行续接
		default:
			if b[i] >= '0' && b[i] <= '7' {
				v := int(b[i] - '0')
				for k := 0; k < 2 && i+1 < len(b) && b[i+1] >= '0' && b[i+1] <= '7'; k++ {
					i++
					v = v*8 + int(b[i]-'0')
				}
				out = append(out, byte(v))
			} else {
				out = append(out, b[i])
			}
		}
	}
	return out
}

func decodeHexString(b []byte) []byte {
	var clean []byte
	for _, c := range b {
		if isPDFSpace(c) {
			continue
		}
		clean = append(clean, c)
	}
	if len(clean)%2 == 1 {
		clean = append(clean, '0')
	}
	out, err := hex.DecodeString(string(clean))
	if err != nil {
		return nil
	}
	return out
}

type span struct {
	x, y float64
	text string
}

type gstate struct {
	font     *fontDec
	fontSize float64
}

type interp struct {
	store    *Store
	fonts    map[string]*fontDec
	xobjects map[string]*Obj
	spans    []span
	unmapped bool

	gs   gstate
	gss  []gstate
	lmx  float64
	lmy  float64
	x    float64
	y    float64
	lead float64
}

func (ip *interp) run(content []byte, depth int) {
	toks := lexContent(content)
	var ops []token
	stack := make([]token, 0, 16)

	for _, t := range toks {
		switch t.kind {
		case tkNum, tkStr, tkName, tkArrStart, tkArrEnd, tkDictStart, tkDictEnd:
			stack = append(stack, t)
		case tkOp:
			op := string(t.raw)
			if op == "BI" {
				continue
			}
			ip.exec(op, stack, depth)
			stack = stack[:0]
			_ = ops
		}
	}
}

func numOf(t token) float64 {
	if t.kind == tkNum {
		return t.num
	}
	return 0
}

func (ip *interp) exec(op string, args []token, depth int) {
	switch op {
	case "q":
		ip.gss = append(ip.gss, ip.gs)
	case "Q":
		if n := len(ip.gss); n > 0 {
			ip.gs = ip.gss[n-1]
			ip.gss = ip.gss[:n-1]
		}
	case "BT":
		ip.lmx, ip.lmy, ip.x, ip.y = 0, 0, 0, 0
	case "Tf":
		if len(args) >= 2 {
			name := ""
			if args[0].kind == tkName {
				name = string(args[0].raw)
			}
			ip.gs.font = ip.fonts[name]
			ip.gs.fontSize = numOf(args[1])
		}
	case "Tm":
		if len(args) >= 6 {
			ip.lmx = numOf(args[4])
			ip.lmy = numOf(args[5])
			ip.x, ip.y = ip.lmx, ip.lmy
		}
	case "Td":
		if len(args) >= 2 {
			ip.lmx += numOf(args[0])
			ip.lmy += numOf(args[1])
			ip.x, ip.y = ip.lmx, ip.lmy
		}
	case "TD":
		if len(args) >= 2 {
			ip.lead = -numOf(args[1])
			ip.lmx += numOf(args[0])
			ip.lmy += numOf(args[1])
			ip.x, ip.y = ip.lmx, ip.lmy
		}
	case "TL":
		if len(args) >= 1 {
			ip.lead = numOf(args[0])
		}
	case "T*":
		ip.lmy -= ip.lead
		ip.x, ip.y = ip.lmx, ip.lmy
	case "Tj":
		if len(args) >= 1 && args[len(args)-1].kind == tkStr {
			ip.emit(args[len(args)-1].raw)
		}
	case "TJ":
		ip.emitArray(args)
	case "'":
		ip.lmy -= ip.lead
		ip.x, ip.y = ip.lmx, ip.lmy
		if len(args) >= 1 && args[len(args)-1].kind == tkStr {
			ip.emit(args[len(args)-1].raw)
		}
	case "\"":
		ip.lmy -= ip.lead
		ip.x, ip.y = ip.lmx, ip.lmy
		if len(args) >= 1 && args[len(args)-1].kind == tkStr {
			ip.emit(args[len(args)-1].raw)
		}
	case "Do":
		if depth >= 4 || len(args) == 0 || args[len(args)-1].kind != tkName {
			return
		}
		name := string(args[len(args)-1].raw)
		xo := ip.xobjects[name]
		if xo == nil || !xo.HasStream {
			return
		}
		if !strings.EqualFold(keyName(xo.Dict, "/Subtype"), "Form") {
			return
		}
		data, err := ip.store.StreamBytes(xo)
		if err != nil {
			return
		}
		sub := ip.store.keyDict(xo.Dict, "/Resources")
		child := &interp{
			store:    ip.store,
			fonts:    ip.store.loadFonts(sub),
			xobjects: ip.store.loadXObjects(sub),
		}
		if len(child.fonts) == 0 {
			child.fonts = ip.fonts
		}
		child.run(data, depth+1)
		if child.unmapped {
			ip.unmapped = true
		}
		ip.spans = append(ip.spans, child.spans...)
	}
}

func (ip *interp) emitArray(args []token) {
	var buf bytes.Buffer
	inArr := false
	for _, t := range args {
		switch t.kind {
		case tkArrStart:
			inArr = true
		case tkArrEnd:
			inArr = false
		case tkStr:
			if inArr {
				buf.Write(t.raw)
			}
		}
	}
	if buf.Len() > 0 {
		ip.emit(buf.Bytes())
	}
}

func (ip *interp) emit(raw []byte) {
	if len(raw) == 0 {
		return
	}
	var text string
	var unmapped bool
	if ip.gs.font != nil {
		text, unmapped = ip.gs.font.decode(raw)
	} else {
		var sb strings.Builder
		for _, c := range raw {
			sb.WriteRune(rune(c))
		}
		text = sb.String()
	}
	if unmapped && text == "" {
		ip.unmapped = true
	}
	if text == "" {
		return
	}
	ip.spans = append(ip.spans, span{x: ip.x, y: ip.y, text: text})
	fs := ip.gs.fontSize
	if fs <= 0 {
		fs = 10
	}
	ip.x += float64(utf8.RuneCountInString(text)) * fs * 0.55
}

func clusterLines(spans []span, tol float64) []string {
	if len(spans) == 0 {
		return nil
	}
	sort.SliceStable(spans, func(i, j int) bool {
		if spans[i].y != spans[j].y {
			return spans[i].y > spans[j].y
		}
		return spans[i].x < spans[j].x
	})
	var lines []string
	var cur []span
	var curY float64

	flush := func() {
		if len(cur) == 0 {
			return
		}
		sort.SliceStable(cur, func(i, j int) bool { return cur[i].x < cur[j].x })
		var sb strings.Builder
		for _, s := range cur {
			sb.WriteString(s.text)
		}
		line := strings.TrimSpace(sb.String())
		if line != "" {
			lines = append(lines, line)
		}
		cur = cur[:0]
	}

	for _, s := range spans {
		if len(cur) == 0 || math.Abs(s.y-curY) <= tol {
			if len(cur) == 0 {
				curY = s.y
			}
			cur = append(cur, s)
		} else {
			flush()
			curY = s.y
			cur = append(cur, s)
		}
	}
	flush()
	return lines
}
